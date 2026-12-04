package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestServiceVersionAlignmentLock pins the bridge version to the Android
// versionName at the shared integration base (android/app/build.gradle.kts:
// versionName "0.3.2", versionCode 5; E-zone T11 owns that file and kept the
// value). The 0.3.x protocol line carries the host:read scope, GET
// /api/v1/host and the T01/T13 revoke/ticket/security-header contract, so the
// version lets older v0.2 companions and panels distinguish the new surface
// (T19 / review M7).
//
// Note: the T19 task card was written against the recon snapshot that quoted
// Android 0.2.0/code 2 and named 0.3.0 as the target; the PR head adb0135 had
// already advanced Android through 0.3.0/0.3.1 to 0.3.2. Alignment with the
// actual T11 Android versionName is the task's acceptance criterion, hence the
// literal lock here. If integration/U3 renumbers the release line to 0.3.0,
// bump this constant, this assertion and android versionName together.
func TestServiceVersionAlignmentLock(t *testing.T) {
	const alignedAndroidVersionName = "0.3.2"
	if ServiceVersion != alignedAndroidVersionName {
		t.Fatalf("ServiceVersion = %q, want %q to match Android versionName", ServiceVersion, alignedAndroidVersionName)
	}
}

// TestHealthReportsAlignedVersion verifies the public health endpoint returns
// the locked constant (the same value printed by `netdeck-bridge --version`
// and advertised in the mDNS TXT).
func TestHealthReportsAlignedVersion(t *testing.T) {
	h := newTestHarness(t)
	resp, err := http.Get(h.ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET /api/v1/health: %v", err)
	}
	defer resp.Body.Close()

	var health map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if got := health["version"]; got != ServiceVersion {
		t.Fatalf("health version = %v, want ServiceVersion %q", got, ServiceVersion)
	}
	if got := health["version"]; got != "0.3.2" {
		t.Fatalf("health version = %v, want literal alignment lock 0.3.2", got)
	}
	if health["service"] != ServiceName {
		t.Fatalf("health service = %v, want %q", health["service"], ServiceName)
	}
}
