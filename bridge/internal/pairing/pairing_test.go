package pairing

import (
	"errors"
	"net/http/httptest"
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

func TestExtractTokenHeaderAndQuery(t *testing.T) {
	req1 := httptest.NewRequest("GET", "/api/v1/devices?token=querytok", nil)
	req1.Header.Set("Authorization", "Bearer headertok")
	if got := ExtractToken(req1); got != "headertok" {
		t.Fatalf("header must take precedence over query, got %q", got)
	}

	req2 := httptest.NewRequest("GET", "/ws/telemetry?token=querytok", nil)
	if got := ExtractToken(req2); got != "querytok" {
		t.Fatalf("expected query token fallback, got %q", got)
	}
}
