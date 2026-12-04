//go:build !windows

package store

import "os"

// protectStateDir tightens the state directory to owner-only access. On
// POSIX systems the 0700 mode bits are enforced by the kernel.
func protectStateDir(dir string) error {
	return os.Chmod(dir, 0o700)
}

// protectStateFile tightens a state file to the given owner-only mode
// (0600 for credentials/sessions/anchors).
func protectStateFile(path string, mode os.FileMode) error {
	return os.Chmod(path, mode)
}
