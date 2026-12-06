package single

import (
	"context"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"worker/internal/executor/load"
	"worker/internal/job"
	"worker/internal/neterror"
)

type recordingPublisher struct {
	snapshots []load.Snapshot
}

func (p *recordingPublisher) Publish(ctx context.Context, destination string, body []byte) error {
	var snapshot load.Snapshot
	if err := json.Unmarshal(body, &snapshot); err != nil {
		return err
	}
	p.snapshots = append(p.snapshots, snapshot)
	return nil
}

func newServer(t *testing.T, delay time.Duration) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
	}))
	t.Cleanup(server.Close)
	return server
}

func runSingle(t *testing.T, ctx context.Context, cfg Config) (load.RouteResult, *recordingPublisher) {
	t.Helper()
	publisher := &recordingPublisher{}

	got, err := New("test-1", cfg, publisher).Run(ctx)
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	result, ok := got.(load.Result)
	if !ok {
		t.Fatalf("Run() returned %T, want load.Result", got)
	}
	if len(result.Routes) != 1 {
		t.Fatalf("got %d routes, want 1", len(result.Routes))
	}
	return result.Routes[0], publisher
}

func TestRunSendsPlannedNumberOfRequests(t *testing.T) {
	server := newServer(t, 0)
	cfg := Config{
		Target:          job.Target{Method: http.MethodGet, URL: server.URL},
		TargetRPS:       50,
		DurationSeconds: 2,
	}

	route, publisher := runSingle(t, context.Background(), cfg)

	if route.TotalRequests != 100 {
		t.Errorf("TotalRequests = %d, want 100", route.TotalRequests)
	}
	if route.ErrorCount != 0 {
		t.Errorf("ErrorCount = %d, want 0", route.ErrorCount)
	}
	if len(publisher.snapshots) < 2 {
		t.Errorf("got %d snapshots, want at least 2", len(publisher.snapshots))
	}
}

func TestRunWaitsForInFlightRequests(t *testing.T) {
	server := newServer(t, 500*time.Millisecond)
	cfg := Config{
		Target:          job.Target{Method: http.MethodGet, URL: server.URL},
		TargetRPS:       20,
		DurationSeconds: 2,
	}

	route, _ := runSingle(t, context.Background(), cfg)

	if route.TotalRequests != 40 {
		t.Errorf("TotalRequests = %d, want 40 (requests in flight at the end must be counted)", route.TotalRequests)
	}
	if route.ServiceTime == nil || route.ServiceTime.P50Ms < 500 {
		t.Errorf("ServiceTime = %+v, want p50 >= 500ms", route.ServiceTime)
	}
	if route.ResponseTime == nil || route.ResponseTime.P50Ms < route.ServiceTime.P50Ms {
		t.Errorf("ResponseTime = %+v, want p50 >= ServiceTime p50 %v", route.ResponseTime, route.ServiceTime.P50Ms)
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	server := newServer(t, time.Second)
	cfg := Config{
		Target:          job.Target{Method: http.MethodGet, URL: server.URL},
		TargetRPS:       20,
		DurationSeconds: 10,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	start := time.Now()
	runSingle(t, ctx, cfg)

	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Run() took %v after cancel, want it to stop right away", elapsed)
	}
}

func TestRunCountsStatusCodes(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1)%2 == 0 {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)

	cfg := Config{
		Target:          job.Target{Method: http.MethodGet, URL: server.URL},
		TargetRPS:       10,
		DurationSeconds: 2,
	}

	route, _ := runSingle(t, context.Background(), cfg)

	want := map[int]int{200: 10, 500: 10}
	if !maps.Equal(route.StatusCodes, want) {
		t.Errorf("StatusCodes = %v, want %v", route.StatusCodes, want)
	}
	if route.SuccessCount != 10 || route.ErrorCount != 10 {
		t.Errorf("SuccessCount = %d, ErrorCount = %d, want 10 and 10", route.SuccessCount, route.ErrorCount)
	}
	if len(route.Errors) != 0 {
		t.Errorf("Errors = %v, want none", route.Errors)
	}
}

func TestRunCountsNetworkErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("connection refused has a different OS error code on Windows")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedURL := "http://" + listener.Addr().String()
	listener.Close()

	cfg := Config{
		Target:          job.Target{Method: http.MethodGet, URL: closedURL},
		TargetRPS:       10,
		DurationSeconds: 1,
	}

	route, _ := runSingle(t, context.Background(), cfg)

	want := map[neterror.Category]int{neterror.ConnectionRefused: 10}
	if !maps.Equal(route.Errors, want) {
		t.Errorf("Errors = %v, want %v", route.Errors, want)
	}
	if route.ErrorCount != 10 {
		t.Errorf("ErrorCount = %d, want 10", route.ErrorCount)
	}
	if len(route.StatusCodes) != 0 {
		t.Errorf("StatusCodes = %v, want none", route.StatusCodes)
	}
	if message := route.ErrorSamples[neterror.ConnectionRefused]; !strings.Contains(message, "connection refused") {
		t.Errorf("ErrorSamples = %v, want a connection refused message", route.ErrorSamples)
	}
	if route.ResponseTime != nil {
		t.Errorf("ResponseTime = %+v, want nil: no successful responses", route.ResponseTime)
	}
}

func TestRunCapturesOneSamplePerStatusCode(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1)%2 == 0 {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"not found"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(server.Close)

	cfg := Config{
		Target:          job.Target{Method: http.MethodGet, URL: server.URL},
		TargetRPS:       10,
		DurationSeconds: 2,
	}

	route, publisher := runSingle(t, context.Background(), cfg)

	if len(route.Samples) != 2 {
		t.Fatalf("Samples = %v, want one per status code", route.Samples)
	}
	notFound := route.Samples[http.StatusNotFound]
	if notFound == nil || notFound.Body != `{"error":"not found"}` || notFound.Headers["content-type"] != "application/json" {
		t.Errorf("Samples[404] = %+v", notFound)
	}

	published := 0
	for _, snapshot := range publisher.snapshots {
		published += len(snapshot.Routes[0].Samples)
	}
	if published != 2 {
		t.Errorf("snapshots carry %d samples, want each code once", published)
	}
}
