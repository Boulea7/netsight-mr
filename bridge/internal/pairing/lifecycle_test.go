package pairing

import (
	"testing"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

func TestMintRevokesPriorSessionForSameIdentity(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	mgr, err := NewManager(Options{FixedCode: "482910", Store: st})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	first, err := mgr.ClaimForPanel("482910", "Same Headset", "pico-os-6", true, "127.0.0.1")
	if err != nil {
		t.Fatalf("first claim: %v", err)
	}
	second, err := mgr.ClaimForPanel("482910", "Same Headset", "pico-os-6", true, "127.0.0.1")
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if _, ok := mgr.ValidateToken(first.Token); ok {
		t.Fatal("first session of the same client_name+platform must be revoked in memory")
	}
	if _, ok := mgr.ValidateToken(second.Token); !ok {
		t.Fatal("newest session must remain valid")
	}

	// Same client name on a different platform is a separate identity and survives.
	otherPlatform, err := mgr.ClaimForPanel("482910", "Same Headset", "android", true, "127.0.0.1")
	if err != nil {
		t.Fatalf("android claim: %v", err)
	}
	if _, ok := mgr.ValidateToken(second.Token); !ok {
		t.Fatal("pico session must survive an android re-pair")
	}
	if _, ok := mgr.ValidateToken(otherPlatform.Token); !ok {
		t.Fatal("android session must be valid")
	}

	// The revoked token must also be gone from the persisted sessions file.
	persisted := st.Sessions()
	if len(persisted) != 2 {
		t.Fatalf("expected 2 persisted sessions (second pico + android), got %d: %+v", len(persisted), persisted)
	}
	for _, ps := range persisted {
		if ps.Token == first.Token {
			t.Fatal("revoked first session still present in persisted store")
		}
	}

	// A restarted manager restores only the surviving sessions.
	restored, err := NewManager(Options{FixedCode: "482910", Store: st})
	if err != nil {
		t.Fatalf("restored NewManager: %v", err)
	}
	if _, ok := restored.ValidateToken(first.Token); ok {
		t.Fatal("revoked session must not be restored after restart")
	}
	if _, ok := restored.ValidateToken(second.Token); !ok {
		t.Fatal("surviving session must be restored after restart")
	}
	if _, ok := restored.ValidateToken(otherPlatform.Token); !ok {
		t.Fatal("android session must be restored after restart")
	}
}

func TestRevokeTokenDeletesPersistedSession(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	mgr, err := NewManager(Options{FixedCode: "482910", Store: st})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	sess, err := mgr.Claim("482910", "revoke-me", "test")
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if len(st.Sessions()) != 1 {
		t.Fatalf("expected one persisted session, got %d", len(st.Sessions()))
	}
	mgr.RevokeToken(sess.Token)
	if _, ok := mgr.ValidateToken(sess.Token); ok {
		t.Fatal("RevokeToken must invalidate the session")
	}
	if len(st.Sessions()) != 0 {
		t.Fatalf("RevokeToken must remove the persisted session, got %d", len(st.Sessions()))
	}
}
