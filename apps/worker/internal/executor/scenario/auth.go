package scenario

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"worker/internal/job"
	"worker/internal/template"
)

type AuthKind string

const (
	AuthNone   AuthKind = "none"
	AuthBearer AuthKind = "bearer"
	AuthBasic  AuthKind = "basic"
	AuthAPIKey AuthKind = "apiKey"
)

const (
	APIKeyInHeader = "header"
	APIKeyInQuery  = "query"
)

const authorizationHeader = "Authorization"

var authNameRe = regexp.MustCompile("^[\\w!#$%&'*+.^`|~-]+$")

type Auth struct {
	Kind     AuthKind `json:"kind"`
	Token    string   `json:"token,omitempty"`
	Username string   `json:"username,omitempty"`
	Password string   `json:"password,omitempty"`
	Name     string   `json:"name,omitempty"`
	Value    string   `json:"value,omitempty"`
	Location string   `json:"location,omitempty"`
}

func (a *Auth) texts() []string {
	if a == nil {
		return nil
	}
	switch a.Kind {
	case AuthBearer:
		return []string{a.Token}
	case AuthBasic:
		return []string{a.Username, a.Password}
	case AuthAPIKey:
		return []string{a.Value}
	}
	return nil
}

func (a *Auth) Validate() error {
	if a == nil {
		return nil
	}
	switch a.Kind {
	case AuthNone, AuthBasic:
		return nil
	case AuthBearer:
		if strings.TrimSpace(a.Token) == "" {
			return fmt.Errorf("bearer token must not be empty")
		}
		return nil
	case AuthAPIKey:
		if !authNameRe.MatchString(strings.TrimSpace(a.Name)) {
			return fmt.Errorf("API key name %q is not a valid header or parameter name", a.Name)
		}
		if a.Location != APIKeyInHeader && a.Location != APIKeyInQuery {
			return fmt.Errorf("unsupported API key location %q", a.Location)
		}
		return nil
	}
	return fmt.Errorf("unsupported auth kind %q", a.Kind)
}

func applyAuth(target job.Target, auth *Auth, vars map[string]string) job.Target {
	if auth == nil || auth.Kind == AuthNone || hasMissingVariables(auth.texts(), vars) {
		return target
	}

	resolve := func(s string) string { return template.ResolveWithVars(s, vars) }

	switch auth.Kind {
	case AuthBearer:
		return withHeader(target, authorizationHeader, "Bearer "+strings.TrimSpace(resolve(auth.Token)))
	case AuthBasic:
		credentials := resolve(auth.Username) + ":" + resolve(auth.Password)
		return withHeader(target, authorizationHeader, "Basic "+base64.StdEncoding.EncodeToString([]byte(credentials)))
	case AuthAPIKey:
		name := strings.TrimSpace(auth.Name)
		if auth.Location == APIKeyInQuery {
			return withQueryParam(target, name, resolve(auth.Value))
		}
		return withHeader(target, name, resolve(auth.Value))
	}
	return target
}

func withHeader(target job.Target, name, value string) job.Target {
	for k := range target.Headers {
		if strings.EqualFold(k, name) {
			return target
		}
	}

	headers := make(map[string]string, len(target.Headers)+1)
	for k, v := range target.Headers {
		headers[k] = v
	}
	headers[name] = value
	target.Headers = headers
	return target
}

func withQueryParam(target job.Target, name, value string) job.Target {
	u, err := url.Parse(target.URL)
	if err != nil {
		return target
	}

	query := u.Query()
	if query.Has(name) {
		return target
	}

	param := url.QueryEscape(name) + "=" + url.QueryEscape(value)
	if u.RawQuery == "" {
		u.RawQuery = param
	} else {
		u.RawQuery += "&" + param
	}
	target.URL = u.String()
	return target
}

func hasMissingVariables(texts []string, vars map[string]string) bool {
	for _, text := range texts {
		for _, name := range template.VariableNames(text) {
			if _, ok := vars[name]; !ok {
				return true
			}
		}
	}
	return false
}
