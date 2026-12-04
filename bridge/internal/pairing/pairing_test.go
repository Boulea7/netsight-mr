package pairing

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPairingClaimValidationExpiryAndRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	mgr, err := NewManager(Options{
		CodeTTL:        2 * time.Minute,
		SessionTTL:     5 * time.Minute,
		ConfirmTTL:     30 * time.Second,
		MaxFailedTries: 3,
		FailWindow:     time.Minute,
		Now:            clock,
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	code, _ := mgr.CurrentCode()
	if len(code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", code)
	}

	// Wrong code should fail
	if _, err := mgr.Claim("000000", "bad", "test"); !errors.Is(err, ErrInvalidCode) && code != "000000" {
		t.Fatalf("expected ErrInvalidCode, got %v", err)
	}

	// Valid claim issues scoped Bearer session
	sess, err := mgr.Claim(code, "NetSight Web", "webspatial")
	if err != nil {
		t.Fatalf("valid Claim failed: %v", err)
	}
	if sess.Token == "" || !sess.HasScope("telemetry:read") || !sess.HasScope("actions:execute") || !sess.HasScope("stream:read") {
		t.Fatalf("unexpected session scopes/token: %+v", sess)
	}

	// Token validation succeeds before expiry
	if got, ok := mgr.ValidateToken(sess.Token); !ok || got.ID != sess.ID {
		t.Fatalf("ValidateToken failed for valid token")
	}

	// Confirm token binding and single-use semantics
	ch, err := mgr.IssueConfirmToken(sess.ID, "workstation-mac", "lock-terminal")
	if err != nil {
		t.Fatalf("IssueConfirmToken failed: %v", err)
	}
	if mgr.ConsumeConfirmToken(ch.Token, sess.ID, "workstation-mac", "other-action") {
		t.Fatalf("confirm token must reject wrong action")
	}
	if mgr.ConsumeConfirmToken(ch.Token, "other-session", "workstation-mac", "lock-terminal") {
		t.Fatalf("confirm token must reject wrong session")
	}
	if !mgr.ConsumeConfirmToken(ch.Token, sess.ID, "workstation-mac", "lock-terminal") {
		t.Fatalf("confirm token should succeed for exact binding")
	}
	if mgr.ConsumeConfirmToken(ch.Token, sess.ID, "workstation-mac", "lock-terminal") {
		t.Fatalf("confirm token must be single-use")
	}

	// Advance clock past pairing code TTL
	now = now.Add(3 * time.Minute)
	if _, err := mgr.Claim(code, "Late", "android"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("expected ErrCodeExpired, got %v", err)
	}

	// Advance past session TTL
	now = now.Add(5 * time.Minute)
	if _, ok := mgr.ValidateToken(sess.Token); ok {
		t.Fatalf("expected session token to expire")
	}

	// Rotate code and trigger rate limiting after 3 bad attempts
	newCode, _, err := mgr.RotateCode()
	if err != nil {
		t.Fatalf("RotateCode failed: %v", err)
	}
	wrong := "999999"
	if newCode == wrong {
		wrong = "888888"
	}
	for i := 0; i < 3; i++ {
		if _, err := mgr.Claim(wrong, "brute", "test"); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("attempt %d: expected ErrInvalidCode, got %v", i, err)
		}
	}
	if _, err := mgr.Claim(newCode, "legit", "test"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited after max failed attempts, got %v", err)
	}
}

func TestExtractTokenHeaderOnlyAndTicket(t *testing.T) {
	// Bearer header is the only accepted long-lived token source (T13).
	req1 := httptest.NewRequest("GET", "/api/v1/devices?token=querytok", nil)
	req1.Header.Set("Authorization", "Bearer headertok")
	if got := ExtractToken(req1); got != "headertok" {
		t.Fatalf("header token must be extracted, got %q", got)
	}

	// A ?token= query parameter is no longer accepted as a session token.
	req2 := httptest.NewRequest("GET", "/api/v1/host?token=querytok", nil)
	if got := ExtractToken(req2); got != "" {
		t.Fatalf("query token must be ignored by ExtractToken, got %q", got)
	}

	// Media/WS URLs carry the short-lived ticket in ?ticket=.
	req3 := httptest.NewRequest("GET", "/ws/telemetry?ticket=tkt_abc", nil)
	if got := ExtractTicket(req3); got != "tkt_abc" {
		t.Fatalf("expected ticket extraction, got %q", got)
	}
	if got := ExtractTicket(httptest.NewRequest("GET", "/ws/telemetry", nil)); got != "" {
		t.Fatalf("missing ticket must yield empty string, got %q", got)
	}
}

func TestTicketIssueConsumeOneTimeAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	mgr, err := NewManager(Options{
		FixedCode: "482910",
		TicketTTL: 60 * time.Second,
		Now:       clock,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	sess, err := mgr.Claim("482910", "media-client", "android")
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}

	tk, err := mgr.IssueTicket(sess)
	if err != nil {
		t.Fatalf("IssueTicket: %v", err)
	}
	if tk.Token == "" || !strings.HasPrefix(tk.Token, "tkt_") || !tk.ExpiresAt.Equal(now.Add(60*time.Second)) {
		t.Fatalf("unexpected ticket: %+v", tk)
	}

	got, ok := mgr.ConsumeTicket(tk.Token)
	if !ok || got.ID != sess.ID {
		t.Fatalf("first ticket consumption must return the bound session")
	}
	if _, ok := mgr.ConsumeTicket(tk.Token); ok {
		t.Fatal("ticket must be single-use")
	}

	// Expired ticket is rejected.
	tk2, err := mgr.IssueTicket(sess)
	if err != nil {
		t.Fatalf("IssueTicket#2: %v", err)
	}
	now = now.Add(61 * time.Second)
	if _, ok := mgr.ConsumeTicket(tk2.Token); ok {
		t.Fatal("expired ticket must not authenticate")
	}

	// Ticket bound to a revoked session is rejected even inside its TTL.
	tk3, err := mgr.IssueTicket(sess)
	if err != nil {
		t.Fatalf("IssueTicket#3: %v", err)
	}
	mgr.RevokeToken(sess.Token)
	if _, ok := mgr.ConsumeTicket(tk3.Token); ok {
		t.Fatal("ticket for a revoked session must not authenticate")
	}
}
