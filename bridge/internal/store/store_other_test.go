//go:build !windows

package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPlatformStateProtectionModes verifies the POSIX backend of the T18
// platform hook contract: directories end up 0700 and state files 0600 even
// when created with looser modes.
func TestPlatformStateProtectionModes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "netsight-state")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := protectStateDir(dir); err != nil {
		t.Fatalf("protectStateDir: %v", err)
	}
	if info, err := os.Stat(dir); err != nil {
		t.Fatalf("stat dir: %v", err)
	} else if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("dir perm = %04o, want 0700", perm)
	}

	file := filepath.Join(dir, "credentials.json")
	if err := os.WriteFile(file, []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := protectStateFile(file, 0o600); err != nil {
		t.Fatalf("protectStateFile: %v", err)
	}
	if info, err := os.Stat(file); err != nil {
		t.Fatalf("stat file: %v", err)
	} else if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file perm = %04o, want 0600", perm)
	}
}

// TestProtectExistingStateFilesTightensLooseFiles ensures Open-time
// hardening rewrites loose modes on files already present in the state dir.
func TestProtectExistingStateFilesTightensLooseFiles(t *testing.T) {
	dir := t.TempDir()
	loose := filepath.Join(dir, "sessions.json")
	if err := os.WriteFile(loose, []byte("[]"), 0o644); err != nil {
		t.Fatalf("write loose file: %v", err)
	}
	if err := protectExistingStateFiles(dir); err != nil {
		t.Fatalf("protectExistingStateFiles: %v", err)
	}
	info, err := os.Stat(loose)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("loose file perm after hardening = %04o, want 0600", perm)
	}
}
