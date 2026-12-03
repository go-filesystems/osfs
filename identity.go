// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

package osfs

import (
	"encoding/binary"
	"hash/fnv"
	"time"

	filesystem "github.com/go-filesystems/interface"
)

// Identity reports the durable identity of the object at p, so that a file
// handle handed out for it survives a restart of whatever serves the tree (an
// NFS server, for one) and still goes stale when the object is replaced.
//
// ino is the host inode number. gen is a 64-bit digest of what tells one
// object from another that later gets the same inode number: the birth time
// where the host filesystem keeps one, and the inode generation where it
// exposes one (Linux FS_IOC_GETVERSION on ext2/3/4, xfs, btrfs and ZFS; st_gen
// on darwin and the BSDs). The device number is deliberately left out: it is
// not durable (ZFS datasets and overlay mounts get a fresh one at each mount)
// and the caller compares the identity only at the path it was taken at.
//
// ok is false, and the caller must then refuse to trust a stored identity,
// when the path is not a regular file or a directory (a symbolic link is
// never followed), when the host cannot be asked, or when it offers nothing
// that separates an object from its successor: no generation, and no birth
// time with sub-millisecond resolution (a coarser granule, 10 ms on FAT, 1 s
// on HFS+, lets a freed inode number come back inside one tick). Answering
// not-ok costs only a stale handle after a restart; it can never make a
// handle name another object.
//
// The identity does not change while the object lives: it is the same across
// writes, truncation, renames, and chmod/chown.
func (fsys *FS) Identity(p string) (ino, gen uint64, ok bool) {
	return hostIdentity(fsys, p)
}

// digestIdentity folds what separates objects into one number. hasBirth is
// whether the host recorded a birth time, g the host's generation and hasGen
// whether it gave one. It reports false when neither is strong enough, see
// [FS.Identity].
func digestIdentity(btime filesystem.Timestamp, g uint32, hasGen bool) (uint64, bool) {
	var bt time.Time
	hasBirth := false
	if t, ok := btime.Get(); ok {
		bt, hasBirth = t, true
	}
	if !hasGen && (!hasBirth || bt.Nanosecond()%1_000_000 == 0) {
		return 0, false
	}
	var b [13]byte
	if hasBirth {
		b[0] |= 1
		binary.BigEndian.PutUint64(b[1:], uint64(bt.UnixNano()))
	}
	if hasGen {
		b[0] |= 2
		binary.BigEndian.PutUint32(b[9:], g)
	}
	h := fnv.New64a()
	h.Write(b[:])
	return h.Sum64(), true
}
