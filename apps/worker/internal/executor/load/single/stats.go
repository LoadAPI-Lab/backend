package single

import (
	"worker/internal/metrics"
	"worker/internal/neterror"
	"worker/internal/sample"
)

type stats struct {
	success       int
	failed        int
	late          int
	statusCodes   map[int]int
	errors        map[neterror.Category]int
	samples       map[int]*sample.Response
	errorSamples  map[neterror.Category]string
	responseTimes *metrics.LatencyWindow
	serviceTimes  *metrics.LatencyWindow
}

func newStats() *stats {
	return &stats{
		statusCodes:   make(map[int]int),
		errors:        make(map[neterror.Category]int),
		samples:       make(map[int]*sample.Response),
		errorSamples:  make(map[neterror.Category]string),
		responseTimes: metrics.NewLatencyWindow(),
		serviceTimes:  metrics.NewLatencyWindow(),
	}
}

func (s *stats) add(r requestResult) {
	if r.late {
		s.late++
	}

	if r.err != nil {
		category := neterror.Classify(r.err)
		s.failed++
		s.errors[category]++
		if r.errorSample != "" {
			s.errorSamples[category] = r.errorSample
		}
		return
	}

	s.statusCodes[r.statusCode]++
	if r.sample != nil {
		s.samples[r.statusCode] = r.sample
	}

	if r.statusCode >= 400 {
		s.failed++
		return
	}

	s.success++
	s.responseTimes.Add(r.responseTime)
	s.serviceTimes.Add(r.serviceTime)
}

func (s *stats) reset() {
	s.success, s.failed, s.late = 0, 0, 0
	clear(s.statusCodes)
	clear(s.errors)
	clear(s.samples)
	clear(s.errorSamples)
	s.responseTimes.Reset()
	s.serviceTimes.Reset()
}
