package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSecurityHeadersAndRedactedHealth(t *testing.T) {
	h := newTestHarness(t)

	resp, err := http.Get(h.ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET health: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status: %d", resp.StatusCode)
	}
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q, want no-referrer", got)
	}
	var health map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if _, ok := health["hostname"]; ok {
		t.Fatal("public health must not expose hostname (T13)")
	}
	if _, ok := health["bridge_id"]; ok {
		t.Fatal("public health must not expose bridge_id (T13)")
	}

	// Security headers are also present on auth failures.
	unauth := bearerGet(t, h.ts.URL+"/api/v1/host", "")
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth host: want 401, got %d", unauth.StatusCode)
	}
	if got := unauth.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("401 missing X-Content-Type-Options: %q", got)
	}
	if got := unauth.Header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("401 missing Referrer-Policy: %q", got)
	}
}

func TestBusinessAPIsRejectQueryToken(t *testing.T) {
	h := newTestHarness(t)
	token, _ := claimPanelToken(t, h, "Query Token", "pico-os-6", true)

	// The long-lived token in ?token= must not authenticate business APIs.
	for _, path := range []string{"/api/v1/host", "/api/v1/devices"} {
		resp, err := http.Get(h.ts.URL + path + "?token=" + token)
		if err != nil {
			t.Fatalf("GET %s?token: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s?token=<long-lived> must be rejected with 401, got %d", path, resp.StatusCode)
		}
	}

	// The same token via Authorization header still works for /host.
	if resp := bearerGet(t, h.ts.URL+"/api/v1/host", token); resp.StatusCode != http.StatusOK {
		t.Fatalf("Bearer header on /host: want 200, got %d", resp.StatusCode)
	}
}

func TestPairTicketEndpointAndWebSocketTicketFlow(t *testing.T) {
	h := newTestHarness(t)
	fullToken, _ := claimPanelToken(t, h, "Ticket Client", "webspatial", false)

	// Ticket minting requires a valid Bearer session.
	noAuth := postJSON(t, h.ts.URL+"/api/v1/pair/ticket", "", map[string]any{})
	_ = noAuth.Body.Close()
	if noAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("mint ticket without auth: want 401, got %d", noAuth.StatusCode)
	}

	ticket := mintTicket(t, h, fullToken)
	wsBase := "ws" + strings.TrimPrefix(h.ts.URL, "http") + "/ws/telemetry"

	// A ticket opens the WebSocket and delivers the initial telemetry envelope.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, err := DialWS(ctx, wsBase+"?ticket="+ticket, nil)
	if err != nil {
		t.Fatalf("DialWS with ticket failed: %v", err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(4 * time.Second))
	if _, raw, err := ws.ReadMessage(); err != nil {
		t.Fatalf("read initial envelope: %v", err)
	} else {
		var env map[string]any
		if json.Unmarshal(raw, &env) != nil || env["type"] != "telemetry" {
			t.Fatalf("expected initial telemetry envelope, got %s", string(raw))
		}
	}
	_ = ws.Close()

	// The ticket is single-use: replaying it must be rejected at the upgrade.
	replayCtx, replayCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer replayCancel()
	if _, err := DialWS(replayCtx, wsBase+"?ticket="+ticket, nil); err == nil {
		t.Fatal("reused one-time ticket must not open a second WebSocket")
	}

	// The legacy long-lived ?token= query parameter is rejected on WS too.
	tokenCtx, tokenCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer tokenCancel()
	if _, err := DialWS(tokenCtx, wsBase+"?token="+fullToken, nil); err == nil {
		t.Fatal("WebSocket must reject long-lived ?token= after T13")
	}

	// A host-only panel session's ticket lacks telemetry:read and is forbidden.
	panelToken, _ := claimPanelToken(t, h, "Panel Only", "pico-os-6", true)
	panelTicket := mintTicket(t, h, panelToken)
	panelCtx, panelCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer panelCancel()
	if _, err := DialWS(panelCtx, wsBase+"?ticket="+panelTicket, nil); err == nil {
		t.Fatal("host-only ticket must not access the telemetry WebSocket (403)")
	}
}
