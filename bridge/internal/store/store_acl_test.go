package store

import (
	"encoding/binary"
	"testing"
)

// syntheticUserSID builds the raw bytes of a typical domain user SID
// S-1-5-21-1-2-3-1001 (revision 1, NT authority, five sub-authorities).
func syntheticUserSID(t *testing.T) []byte {
	t.Helper()
	subs := []uint32{21, 1, 2, 3, 1001}
	sid := make([]byte, 8+4*len(subs))
	sid[0] = 1 // SID revision
	sid[1] = byte(len(subs))
	sid[2:8][5] = 5 // SECURITY_NT_AUTHORITY (IdentifierAuthority.Value[5])
	for i, v := range subs {
		binary.LittleEndian.PutUint32(sid[8+4*i:], v)
	}
	return sid
}

func TestBuildUserOnlyACLLayout(t *testing.T) {
	sid := syntheticUserSID(t)
	if got := sidByteLength(sid); got != len(sid) || got != 28 {
		t.Fatalf("sidByteLength = %d, want 28 (len=%d)", got, len(sid))
	}

	for _, inherit := range []bool{false, true} {
		acl := buildUserOnlyACL(sid, inherit)

		// ACL header (8 bytes).
		if acl[0] != aclRevision {
			t.Fatalf("inherit=%v: AclRevision = %d, want %d", inherit, acl[0], aclRevision)
		}
		if acl[1] != 0 {
			t.Fatalf("inherit=%v: Sbz1 = %d, want 0", inherit, acl[1])
		}
		if size := binary.LittleEndian.Uint16(acl[2:4]); int(size) != len(acl) {
			t.Fatalf("inherit=%v: AclSize = %d, want %d", inherit, size, len(acl))
		}
		if count := binary.LittleEndian.Uint16(acl[4:6]); count != 1 {
			t.Fatalf("inherit=%v: AceCount = %d, want 1", inherit, count)
		}

		// Single ACE starts at offset 8.
		ace := acl[aclHeaderSize:]
		if ace[0] != accessAllowedAceType {
			t.Fatalf("inherit=%v: AceType = %d, want ACCESS_ALLOWED (%d)", inherit, ace[0], accessAllowedAceType)
		}
		wantFlags := uint8(0)
		if inherit {
			wantFlags = aceFlagContainerInherit | aceFlagObjectInherit
		}
		if ace[1] != wantFlags {
			t.Fatalf("inherit=%v: AceFlags = 0x%02x, want 0x%02x", inherit, ace[1], wantFlags)
		}
		wantAceSize := aceHeaderSize + aceMaskSize + len(sid)
		if aceSize := binary.LittleEndian.Uint16(ace[2:4]); int(aceSize) != wantAceSize {
			t.Fatalf("inherit=%v: AceSize = %d, want %d", inherit, aceSize, wantAceSize)
		}
		if mask := binary.LittleEndian.Uint32(ace[aceHeaderSize : aceHeaderSize+aceMaskSize]); mask != fileAllAccessMask {
			t.Fatalf("inherit=%v: access mask = 0x%08x, want 0x%08x (FILE_ALL_ACCESS)", inherit, mask, fileAllAccessMask)
		}
		gotSID := ace[aceHeaderSize+aceMaskSize:]
		if len(gotSID) != len(sid) {
			t.Fatalf("inherit=%v: SID length = %d, want %d", inherit, len(gotSID), len(sid))
		}
		for i := range sid {
			if gotSID[i] != sid[i] {
				t.Fatalf("inherit=%v: SID byte %d = 0x%02x, want 0x%02x", inherit, i, gotSID[i], sid[i])
			}
		}

		// Walk the ACL exactly as the Win32 ACL layout implies: header then
		// AceCount consecutive ACEs whose AceSize fields must consume the
		// whole buffer.
		off := aclHeaderSize
		for i := uint16(0); i < binary.LittleEndian.Uint16(acl[4:6]); i++ {
			off += int(binary.LittleEndian.Uint16(acl[off+2 : off+4]))
		}
		if off != len(acl) {
			t.Fatalf("inherit=%v: ACE walk ends at offset %d, ACL size %d", inherit, off, len(acl))
		}
	}
}

func TestBuildUserOnlyACLRejectsShortSIDLengthHelper(t *testing.T) {
	if got := sidByteLength([]byte{1}); got != 0 {
		t.Fatalf("sidByteLength on truncated SID = %d, want 0", got)
	}
}
