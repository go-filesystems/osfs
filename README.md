# osfs

A host directory as a [go-filesystems/interface](https://github.com/go-filesystems/interface)
`Filesystem`, confined with [`os.Root`](https://pkg.go.dev/os#Root).

Every other driver of the org decodes a format out of an image. This one hands
each call to the host kernel, relative to one directory, so that a server written
against the interface — [go-fileshare/fileshare](https://github.com/go-fileshare/fileshare)
serves SMB, NFS, WebDAV, SFTP and S3 that way — can export a directory tree
(a container volume, a home directory) exactly as it exports an image.

```go
fsys, err := osfs.Open("/data/photos")                // read-write
fsys, err := osfs.Open("/data/photos", osfs.ReadOnly()) // every write refused
fsys, err := osfs.OpenRoot(root)                      // through an *os.Root you hold; Close closes it
total, free, err := fsys.Usage()                       // statfs of the tree
```

`ReadFile` refuses a file above 1 GiB (`ErrTooLarge`; change it with
`osfs.MaxReadFile(n)`), since a client that may write can truncate a sparse
file to any size; use `OpenFile` for large files.

## Confinement

A client cannot leave the tree. `..` that climbs out, and a symbolic link whose
target is outside, are refused by the kernel-backed `os.Root` — not by a string
check. A client may *create* a link to `/etc` with `Symlink` (the interface stores
targets as given), but no call will follow it. A FIFO planted in the tree is
refused rather than left to hang an open.

## Capabilities

`Filesystem`, `Opener` (positional `ReadAt`/`WriteAt` straight on the `*os.File`,
`WritableFile` when writable), `Truncater`, `MetadataSetter`, `TimesReader` (atime, mtime, ctime and, where the host keeps one, birth time, with "not recorded" distinct from a zero time), `Identity` (on Linux, the host inode plus a digest of the filesystem's own file handle, `name_to_handle_at(2)`, which carries the inode generation on ext4, xfs, btrfs, ZFS and tmpfs, so an NFS file handle survives a server restart and still goes stale when the file is replaced; read from an `O_PATH` descriptor, so it needs no permission on the file; `Identity` returns an error, and the error says why: `errors.Is(err, errors.ErrUnsupported)` means the filesystem gives none, every time (one with no handle, a kernel or a seccomp filter that refuses `statx`, `fstatfs` or `name_to_handle_at` for good with ENOSYS, EPERM, EINVAL or EOPNOTSUPP, a handle too large for the largest buffer (EOVERFLOW), a FUSE mount, whose daemon chooses its own handles, a link or a FIFO, and every other platform), any other error means the host failed this once and the caller asks again, a missing path satisfies `fs.ErrNotExist`; a rename on vfat gives a new identity, and a lookup costs more system calls with the depth of the path), `Symlinker`,
`HardLinker`, and `HostFile` (since v0.3.0): a file's `Read`, `Seek` and
`SyscallConn` are its own host descriptor's, which lets a server send it with
`sendfile(2)` -- go-filesystems/webdav does for a GET -- instead of copying it
through user space. `Read` and `Seek` share one position per handle; `ReadAt`
does not touch it and stays safe to call concurrently. Pure Go, `CGO_ENABLED=0`. Tested on Linux, macOS and Windows, and
under QEMU on riscv64, loong64, ppc64le and s390x; built for the BSDs, plan9, js
and wasip1.

## License

BSD-3-Clause.
