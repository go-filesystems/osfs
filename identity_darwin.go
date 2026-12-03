// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build darwin

package osfs

import (
	"syscall"
	"time"
)

// hostIdentity reads the inode, the birth time and st_gen off one Lstat (a
// symbolic link is described by itself). st_gen is filled in only for the
// superuser on darwin, so a zero is taken as "not given".
func hostIdentity(fsys *FS, p string) (ino, gen uint64, ok bool) {
	fi, err := fsys.root.Lstat(rel(p))
	if err != nil || !(fi.Mode().IsRegular() || fi.IsDir()) {
		return 0, 0, false
	}
	return identityOfSys(fi.Sys())
}

// identityOfSys is the part of [hostIdentity] that reads the Stat_t: no
// Stat_t, or an inode number of zero, is no identity.
func identityOfSys(sys any) (ino, gen uint64, ok bool) {
	st, isStat := sys.(*syscall.Stat_t)
	if !isStat || st.Ino == 0 {
		return 0, 0, false
	}
	bt := unixTS(st.Birthtimespec.Sec, st.Birthtimespec.Nsec, time.Nanosecond)
	d, ok := digestIdentity(bt, st.Gen, st.Gen != 0)
	return uint64(st.Ino), d, ok
}
