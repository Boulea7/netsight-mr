//go:build windows

package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readOnlyACE reads the single ACE of the DACL on path and returns its type,
// flags, access mask and raw trustee SID bytes. It is the Windows-side
// verification for T18; the same ACL encoding is unit-tested on every platform
// in store_acl_test.go.
func readOnlyACE(t *testing.T, path string) (aceType uint8, aceFlags uint8, mask uint32, sid []byte) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo(%s): %v", path, err)
	}
	if sd == nil {
		t.Fatalf("GetNamedSecurityInfo(%s) returned nil security descriptor", path)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatalf("DACL(%s): %v", path, err)
	}
	if dacl == nil {
		t.Fatalf("DACL(%s) is nil (empty DACL would mean fully permissive)", path)
	}
	if dacl.AceCount != 1 {
		t.Fatalf("%s: AceCount = %d, want exactly 1 user-only ACE", path, dacl.AceCount)
	}

	base := unsafe.Pointer(dacl)
	headerSize := int(unsafe.Sizeof(windows.ACL{}))
	hdr := (*windows.ACE_HEADER)(unsafe.Add(base, headerSize))
	aceSize := int(hdr.AceSize)
	if aceSize < aceHeaderSize+aceMaskSize {
		t.Fatalf("%s: ACE size %d too small", path, aceSize)
	}
	mask = *(*uint32)(unsafe.Add(base, headerSize+aceHeaderSize))
	sidOff := headerSize + aceHeaderSize + aceMaskSize
	sidAvail := aceSize - (aceHeaderSize + aceMaskSize)
	rawSID := unsafe.Slice((*byte)(unsafe.Add(base, sidOff)), sidAvail)
	sidLen := sidByteLength(rawSID)
	if sidLen <= 0 || sidLen > sidAvail {
		t.Fatalf("%s: cannot parse SID length from ACE (avail=%d)", path, sidAvail)
	}
	sid = append([]byte(nil), rawSID[:sidLen]...)
	return hdr.AceType, hdr.AceFlags, mask, sid
}

func assertDACLProtected(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo control(%s): %v", path, err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatalf("Control(%s): %v", path, err)
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("%s: DACL is not protected (SE_DACL_PROTECTED missing); parent inheritance could widen access", path)
	}
}

// TestWindowsStateDACLRestrictsToCurrentUser verifies the T18 contract on a
// real Windows host: the state directory and every state file carry a
// protected DACL with one allow ACE (FILE_ALL_ACCESS) for the current user
// only; the directory ACE is inheritable and the file ACE is not.
//
// This test is compiled for windows/amd64 by CI cross-compile checks and is
// executed on the Windows companion machine during the T06/T18 acceptance
// window (real-machine evidence).
func TestWindowsStateDACLRestrictsToCurrentUser(t *testing.T) {
	userSID, err := currentUserSIDBytes()
	if err != nil {
		t.Fatalf("currentUserSIDBytes: %v", err)
	}
	userSIDString := (*windows.SID)(unsafe.Pointer(&userSID[0])).String()
	if userSIDString == "" {
		t.Fatal("current user SID string is empty")
	}

	dir := t.TempDir()
	if err := protectStateDir(dir); err != nil {
		t.Fatalf("protectStateDir: %v", err)
	}
	assertDACLProtected(t, dir)
	typ, flags, mask, sid := readOnlyACE(t, dir)
	if typ != windows.ACCESS_ALLOWED_ACE_TYPE {
		t.Fatalf("dir ACE type = %d, want ACCESS_ALLOWED (%d)", typ, windows.ACCESS_ALLOWED_ACE_TYPE)
	}
	if want := uint8(windows.CONTAINER_INHERIT_ACE | windows.OBJECT_INHERIT_ACE); flags != want {
		t.Fatalf("dir ACE flags = 0x%02x, want inheritable 0x%02x", flags, want)
	}
	if mask != fileAllAccessMask {
		t.Fatalf("dir ACE mask = 0x%08x, want FILE_ALL_ACCESS 0x%08x", mask, fileAllAccessMask)
	}
	if !bytes.Equal(sid, userSID) {
		t.Fatalf("dir ACE SID %x != current user SID %x (%s)", sid, userSID, userSIDString)
	}

	// A state file written into the protected directory and then explicitly
	// hardened gets a non-inheriting user-only ACE.
	file := filepath.Join(dir, "credentials.json")
	if err := os.WriteFile(file, []byte(`{"home_assistant":null}`), 0o600); err != nil {
		t.Fatalf("write state file: %v", err)
	}
	if err := protectStateFile(file, 0o600); err != nil {
		t.Fatalf("protectStateFile: %v", err)
	}
	assertDACLProtected(t, file)
	typ, flags, mask, sid = readOnlyACE(t, file)
	if typ != windows.ACCESS_ALLOWED_ACE_TYPE {
		t.Fatalf("file ACE type = %d, want ACCESS_ALLOWED", typ)
	}
	if flags != 0 {
		t.Fatalf("file ACE flags = 0x%02x, want 0 (explicit non-inheriting ACE)", flags)
	}
	if mask != fileAllAccessMask {
		t.Fatalf("file ACE mask = 0x%08x, want FILE_ALL_ACCESS", mask)
	}
	if !bytes.Equal(sid, userSID) {
		t.Fatalf("file ACE SID %x != current user SID %x", sid, userSID)
	}

	// End-to-end through Store.Open: the state directory created by the
	// store and a persisted sessions.json both end up user-only protected.
	stateDir := filepath.Join(t.TempDir(), "netsight-bridge-state")
	st, err := Open(stateDir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := st.SaveSession(PersistedSession{
		ID:         "sess-win-1",
		Token:      "nsb_windows_acl_token",
		ClientName: "Windows Companion",
		Platform:   "windows",
		Scopes:     []string{"host:read"},
	}); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}
	assertDACLProtected(t, stateDir)
	_, _, _, dirSID := readOnlyACE(t, stateDir)
	if !bytes.Equal(dirSID, userSID) {
		t.Fatalf("store dir ACE SID != current user SID")
	}
	sessionsFile := filepath.Join(stateDir, "sessions.json")
	assertDACLProtected(t, sessionsFile)
	_, fileFlags, _, fileSID := readOnlyACE(t, sessionsFile)
	if fileFlags != 0 {
		t.Fatalf("sessions.json ACE flags = 0x%02x, want 0", fileFlags)
	}
	if !bytes.Equal(fileSID, userSID) {
		t.Fatalf("sessions.json ACE SID != current user SID")
	}
}
