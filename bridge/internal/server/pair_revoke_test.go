package server

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func decodeJSONMap(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode JSON %q: %v", string(raw), err)
	}
	return body
}

func bearerGet(t *testing.T, url, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new GET %s: %v", url, err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func claimPanelToken(t *testing.T, h *testHarness, name, platform string, hostOnly bool) (token, sessionID string) {
	t.Helper()
	resp := postJSON(t, h.ts.URL+"/api/v1/pair/claim", "", map[string]any{
		"code":        "482910",
		"client_name": name,
		"platform":    platform,
		"host_only":   hostOnly,
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("claim %q/%q: want 200, got %d (%s)", name, platform, resp.StatusCode, string(raw))
	}
	var claimed struct {
		Token     string `json:"token"`
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&claimed); err != nil {
		t.Fatalf("decode claim: %v", err)
	}
	if claimed.Token == "" {
		t.Fatalf("claim returned empty token")
	}
	return claimed.Token, claimed.SessionID
}

func TestPairRevokeSelfServiceInvalidatesToken(t *testing.T) {
	h := newTestHarness(t)
	token, sessionID := claimPanelToken(t, h, "Headset Revoke", "pico-os-6", true)

	// Revoke without credentials is rejected.
	noAuth := postJSON(t, h.ts.URL+"/api/v1/pair/revoke", "", map[string]any{})
	_ = noAuth.Body.Close()
	if noAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoke without token: want 401, got %d", noAuth.StatusCode)
	}

	// The presenting session can revoke itself.
	revokeResp := postJSON(t, h.ts.URL+"/api/v1/pair/revoke", token, map[string]any{})
	revokeBody := decodeJSONMap(t, revokeResp)
	_ = revokeResp.Body.Close()
	if revokeResp.StatusCode != http.StatusOK {
		t.Fatalf("revoke: want 200, got %d", revokeResp.StatusCode)
	}
	if revokeBody["ok"] != true || revokeBody["revoked"] != true || revokeBody["session_id"] != sessionID {
		t.Fatalf("unexpected revoke body: %+v", revokeBody)
	}

	// The revoked token is immediately dead on business routes.
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", token); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("host after revoke: want 401, got %d", resp.StatusCode)
	}
	// Revoking the same (now invalid) token again is an auth failure, not a silent success.
	again := postJSON(t, h.ts.URL+"/api/v1/pair/revoke", token, map[string]any{})
	_ = again.Body.Close()
	if again.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoke with revoked token: want 401, got %d", again.StatusCode)
	}

	// Method guard runs after auth for a valid session.
	otherToken, _ := claimPanelToken(t, h, "Headset Method", "pico-os-6", true)
	getReq, _ := http.NewRequest(http.MethodGet, h.ts.URL+"/api/v1/pair/revoke", nil)
	getReq.Header.Set("Authorization", "Bearer "+otherToken)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("GET revoke: %v", err)
	}
	_ = getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET revoke: want 405, got %d", getResp.StatusCode)
	}
}

func TestRepeatedClaimRevokesSameClientIdentity(t *testing.T) {
	h := newTestHarness(t)

	first, _ := claimPanelToken(t, h, "Same Headset", "pico-os-6", true)
	second, _ := claimPanelToken(t, h, "Same Headset", "pico-os-6", true)

	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", first); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("first session of same identity must be revoked, host got %d", resp.StatusCode)
	}
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", second); resp.StatusCode != http.StatusOK {
		t.Fatalf("newest session of same identity must work, host got %d", resp.StatusCode)
	}

	// A different platform for the same client name is a distinct identity.
	androidToken, _ := claimPanelToken(t, h, "Same Headset", "android", true)
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", second); resp.StatusCode != http.StatusOK {
		t.Fatalf("pico session must survive an android re-pair, got %d", resp.StatusCode)
	}
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", androidToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("android session must work, got %d", resp.StatusCode)
	}

	// Auto-pair follows the same identity replacement rule.
	auto1 := postJSON(t, h.ts.URL+"/api/v1/pair/auto", "", map[string]any{
		"client_name": "Auto Device", "platform": "webspatial",
	})
	var a1 struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(auto1.Body).Decode(&a1)
	_ = auto1.Body.Close()
	auto2 := postJSON(t, h.ts.URL+"/api/v1/pair/auto", "", map[string]any{
		"client_name": "Auto Device", "platform": "webspatial",
	})
	var a2 struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(auto2.Body).Decode(&a2)
	_ = auto2.Body.Close()
	if a1.Token == "" || a2.Token == "" || a1.Token == a2.Token {
		t.Fatalf("auto-pair must mint distinct tokens: %q %q", a1.Token, a2.Token)
	}
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", a1.Token); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old auto session must be revoked by repeated auto claim, got %d", resp.StatusCode)
	}
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", a2.Token); resp.StatusCode != http.StatusOK {
		t.Fatalf("new auto session must work, got %d", resp.StatusCode)
	}
}

func TestInsufficientScopeErrorBodyContract(t *testing.T) {
	h := newTestHarness(t)
	token, _ := claimPanelToken(t, h, "Scope Panel", "pico-os-6", true)

	// host-only session may read /api/v1/host.
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", token); resp.StatusCode != http.StatusOK {
		t.Fatalf("host-only token should read /host, got %d", resp.StatusCode)
	}

	// But not telemetry:read routes; the 403 body carries the stable contract fields.
	resp := bearerGet(t, h.ts.URL+"/api/v1/devices", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("/devices with host-only token: want 403, got %d", resp.StatusCode)
	}
	body := decodeJSONMap(t, resp)
	if body["error"] != "insufficient_scope" {
		t.Fatalf("error code must be insufficient_scope, got %+v", body)
	}
	if body["required_scope"] != "telemetry:read" {
		t.Fatalf("required_scope must name telemetry:read, got %+v", body["required_scope"])
	}
	scopes, _ := body["session_scopes"].([]any)
	if len(scopes) != 1 || scopes[0] != "host:read" {
		t.Fatalf("session_scopes must echo the host:read grant, got %+v", body["session_scopes"])
	}
}
