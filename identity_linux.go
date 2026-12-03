// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osfs

import (
	"golang.org/x/sys/unix"
)

// hostIdentity opens the object with O_PATH|O_NOFOLLOW: a symbolic link is
// then the descriptor of the link itself, never of its target, and the type is
// read off the descriptor, so no second lookup can disagree with it. The open
// asks for search permission on the directories above the object and nothing
// on the object, and it cannot block on a FIFO. Two system calls then read
// the identity off it (statx and name_to_handle_at), so a lookup costs four
// in all with the open and the close.
func hostIdentity(fsys *FS, p string) (ino, gen uint64, ok bool) {
	f, err := fsys.root.OpenFile(rel(p), unix.O_PATH|unix.O_NOFOLLOW, 0)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	return identityOfFd(int(f.Fd()))
}

// identityOfFd reads the identity off an open (possibly O_PATH) descriptor.
func identityOfFd(fd int) (ino, gen uint64, ok bool) {
	var stx unix.Statx_t
	if err := unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_INO|unix.STATX_TYPE, &stx); err != nil || !identifiable(&stx) {
		return 0, 0, false
	}
	typ, b, err := handleOf(fd)
	if err != nil {
		return 0, 0, false
	}
	d, ok := digestHandle(typ, b)
	if !ok {
		return 0, 0, false
	}
	return stx.Ino, d, true
}

// handleOf reads the host's file handle of the object a descriptor is on. It
// is a variable so that a test can have the kernel answer with an empty one,
// which no real filesystem does.
var handleOf = func(fd int) (int32, []byte, error) {
	h, _, err := unix.NameToHandleAt(fd, "", unix.AT_EMPTY_PATH)
	if err != nil {
		return 0, nil, err
	}
	return h.Type(), h.Bytes(), nil
}

// identifiable is the verdict on a statx result: the kernel must have given the
// inode and the type, and the object must be a regular file or a directory.
func identifiable(stx *unix.Statx_t) bool {
	if stx.Mask&(unix.STATX_INO|unix.STATX_TYPE) != unix.STATX_INO|unix.STATX_TYPE {
		return false
	}
	switch uint32(stx.Mode) & unix.S_IFMT {
	case unix.S_IFREG, unix.S_IFDIR:
		return true
	}
	return false
}
