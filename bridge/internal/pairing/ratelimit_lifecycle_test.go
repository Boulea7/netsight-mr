package pairing

import (
	"errors"
	"testing"
	"time"
)

func newRateLimitManager(t *testing.T, now *time.Time, maxPerSource, globalMax int) *Manager {
	t.Helper()
	clock := func() time.Time { return *now }
	mgr, err := NewManager(Options{
		FixedCode:            "482910",
		CodeTTL:              time.Hour,
		SessionTTL:           time.Hour,
		MaxFailedTries:       maxPerSource,
		GlobalMaxFailedTries: globalMax,
		FailWindow:           time.Minute,
		Now:                  clock,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return mgr
}

func TestPerSourceRateLimitBucketsAreIndependent(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	mgr := newRateLimitManager(t, &now, 3, 100)

	const sourceA = "198.51.100.10:51000"
	const sourceB = "198.51.100.20:52000"

	// Source A burns its per-source bucket with three wrong codes.
	for i := 0; i < 3; i++ {
		_, err := mgr.ClaimForPanel("00000"+string(rune('1'+i)), "brute-a", "test", false, sourceA)
		if !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("source A wrong attempt %d: want ErrInvalidCode, got %v", i+1, err)
		}
	}
	// The fourth attempt is rate-limited even with the correct code.
	if _, err := mgr.ClaimForPanel("482910", "brute-a", "test", false, sourceA); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("source A after 3 failures: want ErrRateLimited, got %v", err)
	}

	// Source B is a different bucket and can still pair with the correct code.
	sessB, err := mgr.ClaimForPanel("482910", "legit-b", "android", true, sourceB)
	if err != nil {
		t.Fatalf("source B must not be locked out by source A: %v", err)
	}
	if sessB.Token == "" || !sessB.HasScope(HostReadScope) {
		t.Fatalf("source B unexpected session: %+v", sessB)
	}

	// After the fail window slides past, source A's bucket recovers.
	now = now.Add(61 * time.Second)
	sessA, err := mgr.ClaimForPanel("482910", "legit-a", "pico", true, sourceA)
	if err != nil {
		t.Fatalf("source A after window recovery: want success, got %v", err)
	}
	if sessA.Token == "" {
		t.Fatal("source A recovery session empty")
	}
}

func TestGlobalFailureCapBackstop(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	// Per-source limit high; global backstop small.
	mgr := newRateLimitManager(t, &now, 12, 5)

	for i := 0; i < 5; i++ {
		src := "198.51.100." + string(rune('1'+i)) + ":1"
		if _, err := mgr.ClaimForPanel("999999", "brute", "test", false, src); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("global-cap setup attempt %d: want ErrInvalidCode, got %v", i, err)
		}
	}
	// A sixth distinct source hits the global cap even though its own bucket is fresh.
	_, err := mgr.ClaimForPanel("482910", "legit", "test", false, "198.51.100.99:1")
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("global cap must lock new sources, got %v", err)
	}
}

func TestFixedPairCodeIsNotBlockedByTTL(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	mgr := newRateLimitManager(t, &now, 12, 100) // FixedCode 482910, CodeTTL 1h

	if !mgr.FixedCode() {
		t.Fatal("manager must report fixed code")
	}
	if code, exp := mgr.CurrentCode(); code != "482910" || !exp.IsZero() {
		t.Fatalf("fixed code must have zero expiry, got code=%q exp=%v", code, exp)
	}
	if _, err := mgr.ClaimForPanel("482910", "fixed-user-1", "pico", true, "127.0.0.1"); err != nil {
		t.Fatalf("fixed code claim at T0: %v", err)
	}
	// Advance far beyond the ephemeral CodeTTL (the old code path blocked fixed codes).
	now = now.Add(24 * time.Hour)
	if _, err := mgr.ClaimForPanel("482910", "fixed-user-2", "pico", true, "127.0.0.1"); err != nil {
		t.Fatalf("explicit fixed code must remain valid past CodeTTL: %v", err)
	}
}

func TestEphemeralCodeAutoRotationBeforeExpiry(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	mgr, err := NewManager(Options{
		CodeTTL:        2 * time.Minute,
		SessionTTL:     time.Hour,
		MaxFailedTries: 12,
		FailWindow:     time.Minute,
		Now:            clock,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	code0, exp0 := mgr.CurrentCode()
	if mgr.FixedCode() {
		t.Fatal("random code must not be fixed")
	}

	// Far from expiry: no rotation.
	if code, _, rotated := mgr.MaybeRotateCode(30 * time.Second); rotated || code != code0 {
		t.Fatalf("rotation must not fire early: rotated=%v code same=%v", rotated, code == code0)
	}

	// At 100s of a 120s TTL with a 30s lead, rotation is due.
	now = now.Add(100 * time.Second)
	code1, exp1, rotated := mgr.MaybeRotateCode(30 * time.Second)
	if !rotated || code1 == code0 || len(code1) != 6 {
		t.Fatalf("expected rotation to a new 6-digit code, rotated=%v code0=%q code1=%q", rotated, code0, code1)
	}
	if !exp1.Equal(now.Add(2 * time.Minute)) {
		t.Fatalf("rotated expiry = %v, want %v", exp1, now.Add(2*time.Minute))
	}
	if !exp0.Before(exp1) {
		t.Fatal("rotated expiry must be later than the original")
	}

	// The old code no longer works; the rotated code does.
	if _, err := mgr.ClaimForPanel(code0, "late", "test", false, "127.0.0.1"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("old code after rotation: want ErrInvalidCode, got %v", err)
	}
	if _, err := mgr.ClaimForPanel(code1, "fresh", "test", false, "127.0.0.1"); err != nil {
		t.Fatalf("rotated code must work: %v", err)
	}

	// Without rotation, advancing past the new TTL yields ErrCodeExpired.
	now = now.Add(3 * time.Minute)
	if _, err := mgr.ClaimForPanel(code1, "too-late", "test", false, "127.0.0.1"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("expired ephemeral code: want ErrCodeExpired, got %v", err)
	}
}
