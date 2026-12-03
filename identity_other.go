// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build !linux && !darwin

package osfs

// hostIdentity: no durable identity is offered here (Windows has no inode
// number reachable through os.Root, the other Unixes are not audited), so the
// caller keeps its own, which does not survive a restart.
func hostIdentity(*FS, string) (ino, gen uint64, ok bool) { return 0, 0, false }
