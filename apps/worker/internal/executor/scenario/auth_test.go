package scenario

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"worker/internal/job"
)

func TestApplyAuth(t *testing.T) {
	vars := map[string]string{"token": "tok-1"}

	tests := []struct {
		name        string
		target      job.Target
		auth        *Auth
		wantHeaders map[string]string
		wantURL     string
	}{
		{
			name:        "no auth",
			target:      job.Target{URL: "https://api.example.com/me"},
			wantURL:     "https://api.example.com/me",
			wantHeaders: nil,
		},
		{
			name:        "none",
			target:      job.Target{URL: "https://api.example.com/me"},
			auth:        &Auth{Kind: AuthNone},
			wantURL:     "https://api.example.com/me",
			wantHeaders: nil,
		},
		{
			name:        "bearer with a variable",
			target:      job.Target{URL: "https://api.example.com/me"},
			auth:        &Auth{Kind: AuthBearer, Token: "{{token}}"},
			wantURL:     "https://api.example.com/me",
			wantHeaders: map[string]string{"Authorization": "Bearer tok-1"},
		},
		{
			name:        "bearer skipped while its variable is not extracted",
			target:      job.Target{URL: "https://api.example.com/login"},
			auth:        &Auth{Kind: AuthBearer, Token: "{{sessionId}}"},
			wantURL:     "https://api.example.com/login",
			wantHeaders: nil,
		},
		{
			name: "step header overrides auth, case-insensitive",
			target: job.Target{
				URL:     "https://api.example.com/me",
				Headers: map[string]string{"authorization": "Bearer own"},
			},
			auth:        &Auth{Kind: AuthBearer, Token: "shared"},
			wantURL:     "https://api.example.com/me",
			wantHeaders: map[string]string{"authorization": "Bearer own"},
		},
		{
			name:        "basic",
			target:      job.Target{URL: "https://api.example.com/me"},
			auth:        &Auth{Kind: AuthBasic, Username: "demo", Password: "secret"},
			wantURL:     "https://api.example.com/me",
			wantHeaders: map[string]string{"Authorization": "Basic ZGVtbzpzZWNyZXQ="},
		},
		{
			name: "API key in a header keeps other headers",
			target: job.Target{
				URL:     "https://api.example.com/me",
				Headers: map[string]string{"Accept": "application/json"},
			},
			auth:        &Auth{Kind: AuthAPIKey, Name: "X-Api-Key", Value: "k-{{token}}", Location: APIKeyInHeader},
			wantURL:     "https://api.example.com/me",
			wantHeaders: map[string]string{"Accept": "application/json", "X-Api-Key": "k-tok-1"},
		},
		{
			name:        "API key in the query",
			target:      job.Target{URL: "https://api.example.com/me?page=2"},
			auth:        &Auth{Kind: AuthAPIKey, Name: "api_key", Value: "a b", Location: APIKeyInQuery},
			wantURL:     "https://api.example.com/me?page=2&api_key=a+b",
			wantHeaders: nil,
		},
		{
			name:        "step query parameter overrides an API key in the query",
			target:      job.Target{URL: "https://api.example.com/me?api_key=own"},
			auth:        &Auth{Kind: AuthAPIKey, Name: "api_key", Value: "shared", Location: APIKeyInQuery},
			wantURL:     "https://api.example.com/me?api_key=own",
			wantHeaders: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := applyAuth(tt.target, tt.auth, vars)

			if got.URL != tt.wantURL {
				t.Errorf("URL = %q, want %q", got.URL, tt.wantURL)
			}
			if len(got.Headers) != len(tt.wantHeaders) {
				t.Fatalf("Headers = %v, want %v", got.Headers, tt.wantHeaders)
			}
			for k, v := range tt.wantHeaders {
				if got.Headers[k] != v {
					t.Errorf("Headers[%q] = %q, want %q", k, got.Headers[k], v)
				}
			}
		})
	}
}

func TestApplyAuthDoesNotMutateStepHeaders(t *testing.T) {
	headers := map[string]string{"Accept": "application/json"}
	applyAuth(job.Target{URL: "https://api.example.com/me", Headers: headers}, &Auth{Kind: AuthBearer, Token: "t"}, nil)

	if _, ok := headers["Authorization"]; ok {
		t.Error("applyAuth added a header to the step's own map")
	}
}

func TestAuthValidate(t *testing.T) {
	tests := []struct {
		name    string
		auth    *Auth
		wantErr bool
	}{
		{"nil", nil, false},
		{"none", &Auth{Kind: AuthNone}, false},
		{"bearer", &Auth{Kind: AuthBearer, Token: "t"}, false},
		{"basic", &Auth{Kind: AuthBasic, Username: "u"}, false},
		{"API key", &Auth{Kind: AuthAPIKey, Name: "X-Api-Key", Location: APIKeyInHeader}, false},
		{"unknown kind", &Auth{Kind: "oauth2"}, true},
		{"empty bearer token", &Auth{Kind: AuthBearer, Token: " "}, true},
		{"API key without a name", &Auth{Kind: AuthAPIKey, Location: APIKeyInHeader}, true},
		{"API key name with a space", &Auth{Kind: AuthAPIKey, Name: "X Key", Location: APIKeyInHeader}, true},
		{"API key in the body", &Auth{Kind: AuthAPIKey, Name: "key", Location: "body"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.auth.Validate()
			if tt.wantErr && err == nil {
				t.Error("Validate() succeeded, want error")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("Validate() error: %v", err)
			}
		})
	}
}

func TestConfigValidateAuthVariables(t *testing.T) {
	login := Step{
		Target:  job.Target{Method: "POST", URL: "https://api.example.com/login"},
		Extract: []ExtractRule{{Name: "token", Path: "accessToken"}},
	}
	me := Step{Target: job.Target{Method: "GET", URL: "https://api.example.com/me"}}

	if err := (Config{Steps: []Step{me, login}, Auth: &Auth{Kind: AuthBearer, Token: "{{token}}"}}).Validate(); err != nil {
		t.Errorf("Validate() error for a variable a later step extracts: %v", err)
	}
	if err := (Config{Steps: []Step{login}, Auth: &Auth{Kind: AuthBearer, Token: "{{sessionId}}"}}).Validate(); err == nil {
		t.Error("Validate() succeeded for a variable no step extracts, want error")
	}
	if err := (Config{Steps: []Step{login}, Auth: &Auth{Kind: "oauth2"}}).Validate(); err == nil {
		t.Error("Validate() succeeded for an unknown auth kind, want error")
	}
}

func TestRunAppliesAuthOnceTheTokenIsExtracted(t *testing.T) {
	allowPrivateNetworks(t)

	var mu sync.Mutex
	seen := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		w.Write([]byte(`{"accessToken":"tok-1"}`))
	}))
	t.Cleanup(server.Close)

	cfg := Config{
		Steps: []Step{
			{
				Target:  job.Target{Method: "POST", URL: server.URL + "/login"},
				Extract: []ExtractRule{{Name: "token", Path: "accessToken"}},
			},
			{Target: job.Target{Method: "GET", URL: server.URL + "/me"}},
			{Target: job.Target{
				Method:  "GET",
				URL:     server.URL + "/admin",
				Headers: map[string]string{"Authorization": "Bearer admin"},
			}},
		},
		Auth: &Auth{Kind: AuthBearer, Token: "{{token}}"},
	}

	result := run(t, cfg)

	if result.Summary.OkCount != 3 {
		t.Fatalf("OkCount = %d, want 3: %+v", result.Summary.OkCount, result.Steps)
	}
	want := map[string]string{"/login": "", "/me": "Bearer tok-1", "/admin": "Bearer admin"}
	for path, header := range want {
		if seen[path] != header {
			t.Errorf("Authorization on %s = %q, want %q", path, seen[path], header)
		}
	}
}
