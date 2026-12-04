//go:build windows

package store

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// protectStateDir applies a protected DACL to the state directory granting
// full control only to the account running the bridge. The ACE is inheritable
// (container + object inherit), so every state file created inside (including
// the atomic-write temp files before rename) picks up the same user-only
// grant. The DACL is protected: inherited permissions from the user profile
// or parent directories are blocked.
func protectStateDir(dir string) error {
	// os.Chmod on Windows only toggles the read-only attribute; clear it so
	// the directory stays writable regardless of historical attributes.
	_ = os.Chmod(dir, 0o700)
	return restrictPathToCurrentUser(dir, true)
}

// protectStateFile applies a protected, non-inheriting DACL to a state file
// granting full control only to the current user. The mode argument is kept
// for platform parity with store_other.go; on Windows the DACL is the real
// access control mechanism (Go's Chmod cannot express ACLs).
func protectStateFile(path string, mode os.FileMode) error {
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("adjust file attributes %q: %w", path, err)
	}
	return restrictPathToCurrentUser(path, false)
}

// restrictPathToCurrentUser replaces the DACL of path with a single-ACE
// user-only ACL built by buildUserOnlyACL.
func restrictPathToCurrentUser(path string, inherit bool) error {
	sid, err := currentUserSIDBytes()
	if err != nil {
		return err
	}
	aclBytes := buildUserOnlyACL(sid, inherit)
	acl := (*windows.ACL)(unsafe.Pointer(&aclBytes[0]))
	err = windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, // owner unchanged
		nil, // group unchanged
		acl,
		nil, // no SACL
	)
	if err != nil {
		return fmt.Errorf("set user-only DACL on %q: %w", path, err)
	}
	return nil
}

// currentUserSIDBytes returns the raw variable-length SID bytes of the user
// associated with the current process token. The bytes are copied into a new
// slice so callers do not depend on the token/Tokenuser lifetime.
func currentUserSIDBytes() ([]byte, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return nil, fmt.Errorf("open process token for SID: %w", err)
	}
	defer token.Close()

	user, err := token.GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("read token user SID: %w", err)
	}
	sid := user.User.Sid
	if sid == nil || !sid.IsValid() {
		return nil, fmt.Errorf("current process token has no valid user SID")
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(sid)), sid.Len())
	out := make([]byte, len(raw))
	copy(out, raw)
	return out, nil
}
