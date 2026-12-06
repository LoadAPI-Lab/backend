package httpclient

import (
	"net"
	"net/http"
	"time"
	"worker/internal/config"
)

func New() *http.Client {
	transport := &http.Transport{
		DialContext: guardedDial(&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}),
		MaxIdleConns:        0,
		MaxIdleConnsPerHost: config.Get().MaxWorkers,
		IdleConnTimeout:     90 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   config.Get().RequestTimeout,
	}
}
