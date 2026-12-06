package sample

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func response(header http.Header, body string) *http.Response {
	return &http.Response{Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

func TestReadKeepsOnlyUsefulHeaders(t *testing.T) {
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("Set-Cookie", "session=abc")
	header.Set("X-RateLimit-Remaining", "0")
	header.Set("X-Internal-Thing", "x")

	got, err := NewScrubber("http://api.test", nil).Read(response(header, "{}"))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"content-type": "application/json", "x-ratelimit-remaining": "0"}
	if len(got.Headers) != len(want) {
		t.Fatalf("Headers = %v, want %v", got.Headers, want)
	}
	for name, value := range want {
		if got.Headers[name] != value {
			t.Errorf("Headers[%q] = %q, want %q", name, got.Headers[name], value)
		}
	}
}

func TestReadTruncatesLongBodies(t *testing.T) {
	body := strings.Repeat("a", MaxBodyBytes-1) + "é" + "tail"

	got, err := NewScrubber("http://api.test", nil).Read(response(http.Header{}, body))
	if err != nil {
		t.Fatal(err)
	}

	if !got.Truncated {
		t.Error("Truncated = false, want true")
	}
	if got.Body != strings.Repeat("a", MaxBodyBytes-1) {
		t.Errorf("Body has %d bytes, want the first %d without the split rune", len(got.Body), MaxBodyBytes-1)
	}
}

func TestReadKeepsShortBodies(t *testing.T) {
	got, err := NewScrubber("http://api.test", nil).Read(response(http.Header{}, `{"error":"not found"}`))
	if err != nil {
		t.Fatal(err)
	}

	if got.Truncated || got.Binary || got.Body != `{"error":"not found"}` {
		t.Errorf("got %+v, want the whole body", got)
	}
}

func TestReadMarksBinaryBodies(t *testing.T) {
	got, err := NewScrubber("http://api.test", nil).Read(response(http.Header{}, "\xff\xfe\x00\x01"))
	if err != nil {
		t.Fatal(err)
	}

	if !got.Binary || got.Body != "" {
		t.Errorf("got %+v, want binary without a body", got)
	}
}

func TestReadMasksRequestSecrets(t *testing.T) {
	scrubber := NewScrubber(
		"http://api.test/items?api_key=query-secret&page=2",
		map[string]string{"Authorization": "Bearer header-secret", "Accept": "application/json"},
	)
	header := http.Header{}
	header.Set("Location", "/login?api_key=query-secret")
	body := `{"echo":"Bearer header-secret","key":"query-secret","accept":"application/json"}`

	got, err := scrubber.Read(response(header, body))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(got.Body, "secret") || strings.Contains(got.Headers["location"], "secret") {
		t.Errorf("secrets leaked: body %q, location %q", got.Body, got.Headers["location"])
	}
	if !strings.Contains(got.Body, "application/json") {
		t.Errorf("Body = %q, want non-secret values kept", got.Body)
	}
}

func TestErrorMessageDropsTheURL(t *testing.T) {
	scrubber := NewScrubber("http://api.test/?token=query-secret", nil)
	err := &url.Error{Op: "Get", URL: "http://api.test/?token=query-secret", Err: errors.New("connect: connection refused")}

	if got := scrubber.ErrorMessage(err); got != "connect: connection refused" {
		t.Errorf("ErrorMessage() = %q", got)
	}
}
