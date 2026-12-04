package store

import "encoding/binary"

// Windows DACL layout constants used by buildUserOnlyACL. The binary layout is
// defined by the Win32 ACL/ACE structures (aclapi.h / winnt.h); keeping the
// builder platform-neutral lets the ACL encoding be unit-tested on macOS while
// store_windows.go only applies the bytes through SetNamedSecurityInfo.
const (
	aclRevision             byte   = 2          // ACL_REVISION
	accessAllowedAceType    byte   = 0          // ACCESS_ALLOWED_ACE_TYPE
	aceFlagObjectInherit    uint8  = 0x01       // OBJECT_INHERIT_ACE
	aceFlagContainerInherit uint8  = 0x02       // CONTAINER_INHERIT_ACE
	fileAllAccessMask       uint32 = 0x000F01FF // FILE_ALL_ACCESS (standard rights + SYNCHRONIZE + 0x1FF)
	aclHeaderSize           int    = 8          // ACL header: Revision, Sbz1, AclSize, AceCount, Sbz2
	aceHeaderSize           int    = 4          // ACE_HEADER: AceType, AceFlags, AceSize
	aceMaskSize             int    = 4          // ACCESS_MASK
)

// buildUserOnlyACL encodes a self-contained DACL with exactly one
// ACCESS_ALLOWED ACE granting fileAllAccessMask to the SID whose raw bytes
// are sid. When inherit is true the ACE carries CONTAINER_INHERIT_ACE and
// OBJECT_INHERIT_ACE so child files and directories created inside a protected
// state directory inherit the same user-only grant.
//
// The returned slice is a complete ACL buffer: an 8-byte ACL header followed
// by one ACCESS_ALLOWED_ACE (4-byte header + 4-byte mask + variable-length
// SID). It can be cast to *windows.ACL on Windows and passed to
// SetNamedSecurityInfo.
func buildUserOnlyACL(sid []byte, inherit bool) []byte {
	aceSize := aceHeaderSize + aceMaskSize + len(sid)
	aclSize := aclHeaderSize + aceSize
	acl := make([]byte, aclSize)

	// ACL header.
	acl[0] = aclRevision                                     // AclRevision
	acl[1] = 0                                               // Sbz1
	binary.LittleEndian.PutUint16(acl[2:4], uint16(aclSize)) // AclSize
	binary.LittleEndian.PutUint16(acl[4:6], 1)               // AceCount
	binary.LittleEndian.PutUint16(acl[6:8], 0)               // Sbz2

	// ACCESS_ALLOWED_ACE at offset aclHeaderSize.
	ace := acl[aclHeaderSize:]
	ace[0] = accessAllowedAceType // AceType
	var flags uint8
	if inherit {
		flags = aceFlagContainerInherit | aceFlagObjectInherit
	}
	ace[1] = flags                                           // AceFlags
	binary.LittleEndian.PutUint16(ace[2:4], uint16(aceSize)) // AceSize
	binary.LittleEndian.PutUint32(ace[aceHeaderSize:aceHeaderSize+aceMaskSize], fileAllAccessMask)
	copy(ace[aceHeaderSize+aceMaskSize:], sid)
	return acl
}

// sidByteLength returns the on-wire length of a raw SID: 8-byte fixed prefix
// (Revision, SubAuthorityCount, 6-byte IdentifierAuthority) plus four bytes
// per sub-authority.
func sidByteLength(sid []byte) int {
	if len(sid) < 2 {
		return 0
	}
	return 8 + 4*int(sid[1])
}
