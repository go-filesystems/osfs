// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build !linux

package osfs

// hostIdentity: no durable identity is offered here, so the caller keeps its
// own, which does not survive a restart. Windows has no inode number reachable
// through os.Root; darwin's APFS moves a file's birth time when its
// modification time is set to an earlier one, and gives an ordinary user no
// generation (see [FS.Identity]); the other Unixes are not audited.
func hostIdentity(*FS, string) (ino, gen uint64, err error) {
	return 0, 0, unsupported("this platform offers none")
}
