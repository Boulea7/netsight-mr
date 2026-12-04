package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
)

func corsTestHandler(corsValue string, withConfig bool) http.Handler {
	var cfg *config.Config
	if withConfig {
		cfg = &config.Config{Server: config.ServerConfig{CORSAllowOrigin: corsValue}}
	}
	s := &Server{deps: Dependencies{Config: cfg}}
	stub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return s.withCORS(stub)
}

func serveCORS(t *testing.T, h http.Handler, method, origin string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/health", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCORSWhitelistEchoesOnlyConfiguredOrigins(t *testing.T) {
	h := corsTestHandler("https://allowed.example, http://localhost:5173 ", true)

	allowed := serveCORS(t, h, http.MethodOptions, "https://allowed.example")
	if allowed.Code != http.StatusNoContent {
		t.Fatalf("preflight allowed: want 204, got %d", allowed.Code)
	}
	if got := allowed.Header().Get("Access-Control-Allow-Origin"); got != "https://allowed.example" {
		t.Fatalf("allowed origin ACAO = %q", got)
	}
	if got := allowed.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("Vary = %q, want Origin", got)
	}
	if got := allowed.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "POST") {
		t.Fatalf("Allow-Methods missing POST: %q", got)
	}

	// Actual GET with an allowed origin also echoes and reaches the stub.
	getAllowed := serveCORS(t, h, http.MethodGet, "http://localhost:5173")
	if getAllowed.Code != http.StatusOK || getAllowed.Body.String() != "ok" {
		t.Fatalf("GET allowed origin should reach handler: code=%d body=%q", getAllowed.Code, getAllowed.Body.String())
	}
	if got := getAllowed.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("GET allowed ACAO = %q", got)
	}

	// Disallowed origin gets no ACAO (browser blocks the read).
	denied := serveCORS(t, h, http.MethodOptions, "https://evil.example")
	if denied.Code != http.StatusNoContent {
		t.Fatalf("preflight denied still returns 204 (CORS decision is header-based), got %d", denied.Code)
	}
	if got := denied.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin must not receive ACAO, got %q", got)
	}
	getDenied := serveCORS(t, h, http.MethodGet, "https://evil.example")
	if got := getDenied.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("GET disallowed origin must not receive ACAO, got %q", got)
	}

	// Native clients send no Origin: no CORS headers needed, request proceeds.
	noOrigin := serveCORS(t, h, http.MethodGet, "")
	if noOrigin.Code != http.StatusOK {
		t.Fatalf("no-origin request should proceed, got %d", noOrigin.Code)
	}
	if got := noOrigin.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("no-origin request must not get ACAO, got %q", got)
	}
}

func TestCORSWildcardIsExplicitOptIn(t *testing.T) {
	h := corsTestHandler("*", true)
	rec := serveCORS(t, h, http.MethodGet, "https://anything.example")
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("explicit * must emit wildcard ACAO, got %q", got)
	}
}

func TestCORSDefaultEmptyAndNilConfigDenyCrossOrigin(t *testing.T) {
	empty := corsTestHandler("", true)
	rec := serveCORS(t, empty, http.MethodGet, "http://localhost:5173")
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("empty CORS config must not allow origins, got %q", got)
	}

	nilCfg := corsTestHandler("", false)
	recNil := serveCORS(t, nilCfg, http.MethodOptions, "https://example.org")
	if recNil.Code != http.StatusNoContent {
		t.Fatalf("nil config OPTIONS: want 204, got %d", recNil.Code)
	}
	if got := recNil.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("nil config must not emit ACAO, got %q", got)
	}
}
