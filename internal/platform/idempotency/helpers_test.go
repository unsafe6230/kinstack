package idempotency

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func httptestRequest(t *testing.T, body, key string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(body))
	request.Header.Set("Accept", "application/json")
	if key != "" {
		request.Header.Set(Header, key)
	}
	return request
}
