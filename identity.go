// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

package osfs

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

// Identity reports the durable identity of the object at p, so that a file
// handle handed out for it survives a restart of whatever serves the tree (an
// NFS server, for one) and still goes stale when the object is replaced.
//
// ino is the host inode number. gen is a 64-bit digest of the host's own file
// handle for the object (Linux name_to_handle_at(2), the handle the kernel's
// NFS server hands out): the filesystem puts into it the inode number and the
// inode generation, which is what tells an object from a later one that gets
// the same inode number. The device number and the mount id are left out:
// they are not durable (ZFS datasets and overlay mounts get a fresh one at
// each mount) and the caller compares the identity only at the path it was
// taken at.
//
// The error says why there is no identity, in two kinds that a caller must
// not confuse:
//
//   - errors.Is(err, [errors.ErrUnsupported]): the filesystem, or this kind of
//     object, gives no identity, and gives none every time it is asked (the
//     same object, any object of that filesystem), or the kernel refuses the
//     system call for good (an older kernel, a seccomp filter: ENOSYS, EPERM,
//     EINVAL, EOPNOTSUPP, or EOVERFLOW from a handle too large for the
//     largest buffer). The caller may keep an
//     identity of its own for it.
//   - any other error: the host failed this once (no free descriptor, no
//     memory, an I/O error, a directory above the object that cannot be
//     searched) and the answer says nothing about the object. The caller must
//     not conclude that the object is gone or replaced, nor mint an identity
//     of its own for it: it asks again later.
//
// A path with nothing at it is an error that satisfies
// errors.Is(err, [fs.ErrNotExist]).
//
// The answer is a function of the object and of the filesystem it lives on,
// not of who asks or when:
//
//   - It needs no permission on the object. The handle is read from a
//     descriptor opened with O_PATH, which asks for search permission on the
//     directories above and none on the file, so a client's chmod 000 does
//     not change it (FS_IOC_GETVERSION was dropped because it cannot be asked
//     of an O_PATH descriptor and fails with EACCES on a file the server
//     cannot read).
//   - A filesystem that cannot produce a handle (one with no export
//     operations: procfs, a filesystem with no inode generation to give)
//     answers unsupported for every object on it, every time. So does a FUSE
//     mount, which does give a handle, but one made of numbers its daemon
//     chooses, neither durable across a remount nor unique after a remove and a
//     create. The birth time is never used instead: Linux fills it from the
//     coarse clock (a tick of a few milliseconds), so a file removed and
//     created again within one tick on a filesystem with no generation would
//     get the identity of the first.
//
// A path that is not a regular file or a directory (a symbolic link is never
// followed) is unsupported too. Asking costs no more than a stale handle
// after a restart, never a handle that names another object.
//
// The identity does not change while the object lives: it is the same across
// writes, truncation, renames, and chmod/chown, and it is the same from a new
// FS opened on the same directory. It does change when the host replaces the
// object under the same name. Two cautions, both in the safe direction:
//
//   - A filesystem whose handle holds more than the object (vfat's carries the
//     position of the object's directory entry) gives a new identity after a
//     rename, and the object then goes stale for a caller holding the old one.
//   - An overlay filesystem gives a handle only when it is mounted with
//     nfs_export; an object it has indexed keeps the handle of its lower layer,
//     so a copy-up there keeps the identity (Documentation/filesystems/
//     overlayfs.rst, "NFS export").
//
// A lookup costs system calls: the open walks the path one component at a
// time, so its cost grows with the depth of p, and five more follow it on
// Linux (statx, fstatfs, name_to_handle_at, close).
//
// On darwin and every other platform Identity answers unsupported. APFS moves
// the birth time of a file when its modification time is set to an earlier one
// (utimes, as tar x, rsync -t and an NFS SETATTR do), so the birth time is
// not an identity, and no generation is readable by an ordinary user (st_gen
// is filled in for the superuser only).
func (fsys *FS) Identity(p string) (ino, gen uint64, err error) {
	return hostIdentity(fsys, p)
}

// unsupported is the error of an identity the host never gives for what was
// asked about: it satisfies errors.Is(err, errors.ErrUnsupported).
func unsupported(why string) error {
	return fmt.Errorf("osfs: no durable identity: %s: %w", why, errors.ErrUnsupported)
}

// digestHandle folds a host file handle (its type and its opaque bytes) into
// the 64 bits of gen. It reports false for an empty handle, which names
// nothing. The digest is SHA-256, truncated: a filesystem that takes its
// handle bytes from a remote or user-controlled source cannot choose two
// handles with one digest.
func digestHandle(typ int32, b []byte) (uint64, bool) {
	if len(b) == 0 {
		return 0, false
	}
	var t [4]byte
	binary.BigEndian.PutUint32(t[:], uint32(typ))
	h := sha256.New()
	h.Write(t[:])
	h.Write(b)
	var sum [sha256.Size]byte
	return binary.BigEndian.Uint64(h.Sum(sum[:0])), true
}
