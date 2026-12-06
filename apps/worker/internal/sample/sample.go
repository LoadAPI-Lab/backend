package sample

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	MaxBodyBytes        = 2048
	maxErrorMessageLen  = 300
	minSecretLen        = 4
	maskedValue         = "***"
	headerValueSep      = ", "
	authSchemeSeparator = " "
)

type Response struct {
	Headers   map[string]string `json:"headers,omitempty"`
	Body      string            `json:"body,omitempty"`
	Truncated bool              `json:"truncated,omitempty"`
	Binary    bool              `json:"binary,omitempty"`
}

var keptHeaders = []string{
	"Allow",
	"Cache-Control",
	"Content-Encoding",
	"Content-Length",
	"Content-Type",
	"Location",
	"Retry-After",
	"Server",
	"Www-Authenticate",
	"X-Correlation-Id",
	"X-Request-Id",
}

var keptHeaderPrefixes = []string{"ratelimit-", "x-ratelimit-"}

func keepHeader(name string) bool {
	canonical := http.CanonicalHeaderKey(name)
	for _, kept := range keptHeaders {
		if canonical == kept {
			return true
		}
	}

	lower := strings.ToLower(name)
	for _, prefix := range keptHeaderPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	return false
}

type Scrubber struct {
	secrets   []string
	maxSecret int
}

func NewScrubber(rawURL string, headers map[string]string) *Scrubber {
	s := &Scrubber{}

	for name, value := range headers {
		if !isSecretHeader(name) {
			continue
		}
		s.add(value)
		if scheme, credentials, ok := strings.Cut(strings.TrimSpace(value), authSchemeSeparator); ok && scheme != "" {
			s.add(credentials)
		}
	}

	if parsed, err := url.Parse(rawURL); err == nil {
		for name, values := range parsed.Query() {
			if !isSecretQueryParam(name) {
				continue
			}
			for _, value := range values {
				s.add(value)
				s.add(url.QueryEscape(value))
			}
		}
	}

	return s
}

func (s *Scrubber) add(secret string) {
	secret = strings.TrimSpace(secret)
	if len(secret) < minSecretLen {
		return
	}
	s.secrets = append(s.secrets, secret)
	s.maxSecret = max(s.maxSecret, len(secret))
}

func (s *Scrubber) Scrub(text string) string {
	for _, secret := range s.secrets {
		text = strings.ReplaceAll(text, secret, maskedValue)
	}
	return text
}

func (s *Scrubber) Read(resp *http.Response) (*Response, error) {
	limit := int64(MaxBodyBytes + s.maxSecret + 1)
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}

	captured := &Response{Headers: s.headers(resp.Header)}

	if !utf8.Valid(trimPartialRune(raw)) {
		captured.Binary = true
		return captured, nil
	}

	body := s.Scrub(string(raw))
	if len(body) > MaxBodyBytes || int64(len(raw)) == limit {
		captured.Truncated = true
	}
	if len(body) > MaxBodyBytes {
		body = string(trimPartialRune([]byte(body[:MaxBodyBytes])))
	}
	captured.Body = body

	return captured, nil
}

func (s *Scrubber) headers(header http.Header) map[string]string {
	kept := make(map[string]string)
	for name, values := range header {
		if keepHeader(name) {
			kept[strings.ToLower(name)] = s.Scrub(strings.Join(values, headerValueSep))
		}
	}
	return kept
}

func (s *Scrubber) ErrorMessage(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}

	message := s.Scrub(err.Error())
	if len(message) > maxErrorMessageLen {
		message = string(trimPartialRune([]byte(message[:maxErrorMessageLen])))
	}
	return message
}

func trimPartialRune(data []byte) []byte {
	for cut := 0; cut < utf8.UTFMax && cut < len(data); cut++ {
		if utf8.Valid(data[:len(data)-cut]) {
			return data[:len(data)-cut]
		}
	}
	return data
}
