package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorePermissionsAndPersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "netsight-state")
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat state dir: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("expected state dir mode 0700, got %04o", perm)
	}

	if err := st.SetHomeAssistant("http://198.51.100.10:8123", "test-ha-token"); err != nil {
		t.Fatalf("SetHomeAssistant failed: %v", err)
	}
	if err := st.SetMatter("ws://198.51.100.10:5580/ws"); err != nil {
		t.Fatalf("SetMatter failed: %v", err)
	}
	if err := st.UpsertMiIO(MiIODeviceCreds{ID: "miio-1", Name: "Lamp", IP: "198.51.100.11", Token: "0123456789abcdef0123456789abcdef"}); err != nil {
		t.Fatalf("UpsertMiIO failed: %v", err)
	}
	if _, err := st.UpsertAnchor(SpatialAnchor{
		DeviceID:        "chromecast-q990h",
		WorldAnchorUUID: "uuid-anchor-1",
		Label:           "Q990H",
		Kind:            "media",
		WorldX:          0.5,
		WorldY:          1.1,
		WorldZ:          -2.4,
	}); err != nil {
		t.Fatalf("UpsertAnchor failed: %v", err)
	}
	if err := st.SaveSession(PersistedSession{
		ID:         "sess_1",
		Token:      "nsb_test_token",
		ClientName: "PICO Space Pro",
		Platform:   "pico-os-6",
		Scopes:     []string{"telemetry:read"},
		CreatedAt:  time.Now(),
		ExpiresAt:  time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("SaveSession failed: %v", err)
	}

	// Verify chmod 0600 on credentials.json and sessions.json
	for _, fname := range []string{"credentials.json", "anchors.json", "sessions.json"} {
		fi, err := os.Stat(filepath.Join(dir, fname))
		if err != nil {
			t.Fatalf("stat %s: %v", fname, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("expected %s mode 0600, got %04o", fname, fi.Mode().Perm())
		}
	}

	// Reopen and verify persistence
	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	creds := st2.Credentials()
	if creds.HomeAssistant == nil || creds.HomeAssistant.URL != "http://198.51.100.10:8123" {
		t.Fatalf("HA credentials not persisted: %+v", creds.HomeAssistant)
	}
	if creds.Matter == nil || creds.Matter.WSURL != "ws://198.51.100.10:5580/ws" {
		t.Fatalf("Matter credentials not persisted: %+v", creds.Matter)
	}
	if len(creds.MiIODevices) != 1 || creds.MiIODevices[0].Name != "Lamp" {
		t.Fatalf("MiIO credentials not persisted: %+v", creds.MiIODevices)
	}
	if anc, ok := st2.Anchor("chromecast-q990h"); !ok || anc.WorldAnchorUUID != "uuid-anchor-1" || anc.QW != 1 {
		t.Fatalf("anchor not persisted properly: %+v ok=%v", anc, ok)
	}
	if len(st2.Sessions()) != 1 || st2.Sessions()[0].Token != "nsb_test_token" {
		t.Fatalf("session not persisted properly: %+v", st2.Sessions())
	}
}
