package single

import (
	"net/http"
	"worker/internal/broker"
	"worker/internal/job"
	"worker/internal/sample"
)

type Executor struct {
	testId            string
	cfg               Config
	client            *http.Client
	snapshotPublisher broker.Publisher
	scrubber          *sample.Scrubber
	claims            *sampleClaims
}

type Config struct {
	Target          job.Target `json:"target"`
	TargetRPS       int        `json:"targetRps"`
	DurationSeconds int        `json:"durationSeconds"`
	RampUpSeconds   int        `json:"rampUpSeconds"`
}
