// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osfs

import (
	"errors"

	"golang.org/x/sys/unix"
)

// hostIdentity opens the object with O_PATH|O_NOFOLLOW: a symbolic link is
// then the descriptor of the link itself, never of its target, and the type is
// read off the descriptor, so no second lookup can disagree with it. The open
// asks for search permission on the directories above the object and nothing
// on the object, and it cannot block on a FIFO. Three system calls then read
// the identity off it (statx, fstatfs and name_to_handle_at), so a lookup costs
// five in all with the close, and more with the depth of the path: the open
// walks it one component at a time (os.Root).
func hostIdentity(fsys *FS, p string) (ino, gen uint64, err error) {
	f, err := fsys.root.OpenFile(rel(p), unix.O_PATH|unix.O_NOFOLLOW, 0)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	return identityOfFd(int(f.Fd()))
}

// identityOfFd reads the identity off an open (possibly O_PATH) descriptor.
// It answers one of three things: an identity; an error that is
// [errors.ErrUnsupported], which the filesystem or the kind of object gives
// every time it is asked; or any other error, which is the host failing this
// once (no descriptor, no memory, an I/O error) and says nothing about the
// object.
func identityOfFd(fd int) (ino, gen uint64, err error) {
	var stx unix.Statx_t
	if err := statxOf(fd, &stx); err != nil {
		return 0, 0, handleError(err)
	}
	if !identifiable(&stx) {
		return 0, 0, unsupported("not a regular file or a directory")
	}
	magic, err := statfsType(fd)
	if err != nil {
		return 0, 0, handleError(err)
	}
	if magic == fuseSuperMagic {
		return 0, 0, unsupported("a FUSE filesystem chooses its own handles")
	}
	typ, b, err := handleOf(fd)
	if err != nil {
		return 0, 0, handleError(err)
	}
	d, ok := digestHandle(typ, b)
	if !ok {
		return 0, 0, unsupported("the filesystem gave an empty file handle")
	}
	return stx.Ino, d, nil
}

// statxOf reads the inode and the type of the object a descriptor is on. It is
// a variable so that a test can have the kernel answer ENOSYS, as a seccomp
// filter does.
var statxOf = func(fd int, stx *unix.Statx_t) error {
	return unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_INO|unix.STATX_TYPE, stx)
}

// fuseSuperMagic is f_type of a FUSE mount: FUSE_SUPER_MAGIC in the kernel's
// include/uapi/linux/magic.h, 0x65735546 (the ASCII of "esUF"), the same
// value as golang.org/x/sys/unix.FUSE_SUPER_MAGIC. The kernel's FUSE gives a
// handle (fuse_encode_fh in fs/fuse/inode.c: the node id and the generation)
// built from numbers its user-space daemon chooses, and a daemon may reuse
// them after a remove and a create or give new ones at a remount: such a handle
// is neither durable nor unique, and the identity is refused for the whole
// filesystem, before any handle is read.
const fuseSuperMagic = 0x65735546

// statfsType reads the filesystem type of the object a descriptor is on
// (fstatfs(2) accepts an O_PATH descriptor since Linux 3.12). It is a variable
// so that a test can answer FUSE, which cannot be mounted in a test.
var statfsType = func(fd int) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Fstatfs(fd, &st); err != nil {
		return 0, err
	}
	return int64(st.Type), nil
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

// handleError sorts a failure of statx(2), fstatfs(2) or name_to_handle_at(2).
// The ones that say the filesystem (or the kernel, or a seccomp filter) has no
// such call for it are [errors.ErrUnsupported]: asked again, they answer the
// same. EOVERFLOW is among them: the handle does not fit the buffer the
// library gives (MAX_HANDLE_SZ, the largest the kernel allows), or a value
// does not fit the answer, and neither changes by asking again. Every other
// one (ENOMEM, EMFILE, EIO, EINTR, EBADF...) is the host failing this once and
// is returned as it is.
func handleError(err error) error {
	for _, no := range []unix.Errno{unix.EOPNOTSUPP, unix.ENOSYS, unix.EPERM, unix.EINVAL, unix.EOVERFLOW} {
		if errors.Is(err, no) {
			return unsupported("the filesystem gives no file handle: " + err.Error())
		}
	}
	return err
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
