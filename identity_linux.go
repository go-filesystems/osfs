// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osfs

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// fsIocGetVersion (ioctl_*_linux.go) is FS_IOC_GETVERSION, _IOR('v', 1, long):
// the inode generation. golang.org/x/sys does not define it. Linux serves it
// from ext2/3/4 (ext4_ioctl), xfs, btrfs and OpenZFS (zpl_ioctl_getversion in
// module/os/linux/zfs/zpl_file.c, which returns the inode's i_generation).
// The number depends on the architecture's _IOC layout.
const fsIocGetVersion = iocRead | uint(unsafe.Sizeof(uintptr(0)))<<16 | 'v'<<8 | 1

func hostIdentity(fsys *FS, p string) (ino, gen uint64, ok bool) {
	// A symbolic link is described by itself, never by what it points at.
	// OpenFile follows it, so the type is read from Lstat and checked
	// against what the descriptor turns out to be.
	li, err := fsys.root.Lstat(rel(p))
	if err != nil || !(li.Mode().IsRegular() || li.IsDir()) {
		return 0, 0, false
	}
	f, err := fsys.root.OpenFile(rel(p), os.O_RDONLY|oNonblock, 0)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	return identityOfFd(int(f.Fd()), inodeOf(li))
}

// identityOfFd reads the identity off an open descriptor. wantIno is the inode
// the path had when it was looked at: a descriptor on another inode means the
// path was replaced in between, and answers not-ok.
func identityOfFd(fd int, wantIno uint64) (ino, gen uint64, ok bool) {
	var stx unix.Statx_t
	if err := unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BTIME|unix.STATX_INO, &stx); err != nil || stx.Mask&unix.STATX_INO == 0 {
		return 0, 0, false
	}
	if wantIno != stx.Ino {
		return 0, 0, false // replaced between Lstat and open
	}
	var g uint32
	hasGen := ioctlGetVersion(fd, &g) == nil
	d, ok := digestIdentity(birthOf(&stx, nil), g, hasGen)
	return stx.Ino, d, ok
}

func ioctlGetVersion(fd int, g *uint32) error {
	_, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(fsIocGetVersion), uintptr(unsafe.Pointer(g)))
	if e != 0 {
		return e
	}
	return nil
}
