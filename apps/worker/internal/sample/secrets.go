package sample

import "strings"

var secretHeaderNames = []string{
	"authorization",
	"proxy-authorization",
	"cookie",
	"x-api-key",
	"api-key",
	"x-auth-token",
}

var secretHeaderNameParts = []string{"token", "secret", "password", "apikey", "session"}

var secretQueryParamNames = []string{
	"api_key",
	"access_token",
	"token",
	"key",
	"secret",
	"password",
	"signature",
}

var secretQueryParamNameParts = []string{"token", "secret", "password"}

func isSecretName(name string, exact, parts []string) bool {
	normalized := strings.ToLower(name)
	for _, candidate := range exact {
		if normalized == candidate {
			return true
		}
	}
	for _, part := range parts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}

func isSecretHeader(name string) bool {
	return isSecretName(name, secretHeaderNames, secretHeaderNameParts)
}

func isSecretQueryParam(name string) bool {
	return isSecretName(name, secretQueryParamNames, secretQueryParamNameParts)
}
