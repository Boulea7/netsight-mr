package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// claimViaRecorder drives the claim handler with a spoofable direct peer address
// (httptest.Server clients always share 127.0.0.1, so per-source buckets need
// the recorder path).
func claimViaRecorder(t *testing.T, h *testHarness, remoteAddr string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal claim body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pair/claim", bytes.NewReader(raw))
	req.RemoteAddr = remoteAddr
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestClaimRateLimitPerSourceOverHTTP(t *testing.T) {
	h := newTestHarness(t)
	const sourceA = "198.51.100.77:5000"
	const sourceB = "198.51.100.88:5001"

	// The harness manager allows 12 failures per source per minute.
	for i := 0; i < 12; i++ {
		rec := claimViaRecorder(t, h, sourceA, map[string]any{
			"code": "000001", "client_name": "brute", "platform": "test",
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("source A wrong attempt %d: want 401, got %d (%s)", i+1, rec.Code, rec.Body.String())
		}
	}

	// The 13th attempt from the same source is rate-limited even with the right code.
	limited := claimViaRecorder(t, h, sourceA, map[string]any{
		"code": "482910", "client_name": "brute", "platform": "test",
	})
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("source A 13th attempt: want 429, got %d (%s)", limited.Code, limited.Body.String())
	}
	var limitedBody map[string]any
	if err := json.Unmarshal(limited.Body.Bytes(), &limitedBody); err != nil || limitedBody["error"] != "rate_limited" {
		t.Fatalf("429 body must carry error=rate_limited: %s", limited.Body.String())
	}

	// A different source IP is unaffected and pairs successfully.
	other := claimViaRecorder(t, h, sourceB, map[string]any{
		"code": "482910", "client_name": "Legit Headset", "platform": "pico-os-6", "host_only": true,
	})
	if other.Code != http.StatusOK {
		t.Fatalf("source B must not be locked out by source A: %d (%s)", other.Code, other.Body.String())
	}
	var claimed struct {
		Token  string   `json:"token"`
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(other.Body.Bytes(), &claimed); err != nil || claimed.Token == "" || len(claimed.Scopes) != 1 {
		t.Fatalf("source B claim response unexpected: %s", other.Body.String())
	}
}

func TestPairCodeEndpointLoopbackOnly(t *testing.T) {
	h := newTestHarness(t)

	// Real loopback client (httptest server peer is 127.0.0.1) can read the code.
	resp, err := http.Get(h.ts.URL + "/api/v1/pair/code")
	if err != nil {
		t.Fatalf("GET pair/code: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("loopback pair/code: want 200, got %d", resp.StatusCode)
	}
	var codeBody map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&codeBody); err != nil {
		t.Fatalf("decode pair/code: %v", err)
	}
	if codeBody["ok"] != true || codeBody["code"] != "482910" || codeBody["fixed"] != true {
		t.Fatalf("unexpected pair/code body: %+v", codeBody)
	}

	// Non-loopback peer is rejected.
	nonLoop := httptest.NewRequest(http.MethodGet, "/api/v1/pair/code", nil)
	nonLoop.RemoteAddr = "198.51.100.66:41000"
	rec := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec, nonLoop)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback pair/code: want 403, got %d", rec.Code)
	}
	var denied map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &denied)
	if denied["error"] != "loopback_required" {
		t.Fatalf("expected loopback_required, got %s", rec.Body.String())
	}

	// Loopback peer with a cross-origin browser Origin is rejected by the dual check.
	crossOrigin := httptest.NewRequest(http.MethodGet, "/api/v1/pair/code", nil)
	crossOrigin.RemoteAddr = "127.0.0.1:41001"
	crossOrigin.Header.Set("Origin", "https://evil.example")
	rec2 := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec2, crossOrigin)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("cross-origin pair/code: want 403, got %d", rec2.Code)
	}

	// Loopback peer without Origin (native/curl) is allowed.
	local := httptest.NewRequest(http.MethodGet, "/api/v1/pair/code", nil)
	local.RemoteAddr = "127.0.0.1:41002"
	rec3 := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec3, local)
	if rec3.Code != http.StatusOK {
		t.Fatalf("loopback no-origin pair/code: want 200, got %d (%s)", rec3.Code, rec3.Body.String())
	}

	// Method guard.
	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/pair/code", nil)
	postReq.RemoteAddr = "127.0.0.1:41003"
	rec4 := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec4, postReq)
	if rec4.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST pair/code: want 405, got %d", rec4.Code)
	}
}
