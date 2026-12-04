// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osfs

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func identityFixture(t *testing.T) (*FS, string) {
	t.Helper()
	dir := t.TempDir()
	fsys, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fsys.Close() })
	return fsys, dir
}

// offered reports whether the filesystem under the fixture gives an identity,
// and skips the test when it does not (overlayfs without nfs_export, for one).
func offered(t *testing.T, fsys *FS, p string) (ino, gen uint64) {
	t.Helper()
	ino, gen, err := fsys.Identity(p)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("this filesystem offers no durable identity")
	}
	if err != nil {
		t.Fatal(err)
	}
	return ino, gen
}

func TestIdentityDurable(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/a", []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	ino, gen := offered(t, fsys, "/a")
	if ino == 0 {
		t.Error("zero inode")
	}
	// Writes, chmod and a rename keep the identity.
	if err := os.WriteFile(dir+"/a", []byte("longer content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir+"/a", 0o600); err != nil {
		t.Fatal(err)
	}
	if i, g, err := fsys.Identity("/a"); err != nil || i != ino || g != gen {
		t.Errorf("after write+chmod: %d,%d,%v want %d,%d,nil", i, g, err, ino, gen)
	}
	if err := os.Rename(dir+"/a", dir+"/b"); err != nil {
		t.Fatal(err)
	}
	if i, g, err := fsys.Identity("/b"); err != nil || i != ino || g != gen {
		t.Errorf("after rename: %d,%d,%v want %d,%d,nil", i, g, err, ino, gen)
	}
	// A second FS over the same directory (a restart) answers the same.
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if i, g, err := again.Identity("/b"); err != nil || i != ino || g != gen {
		t.Errorf("after reopen: %d,%d,%v want %d,%d,nil", i, g, err, ino, gen)
	}
}

// A client's own chmod 000 must not change the identity of its object, for a
// file or a directory: the identity is read from an O_PATH descriptor, which
// asks no permission on the object.
func TestIdentityDoesNotDependOnPermissions(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/f", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/d", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/f", "/d"} {
		ino, gen := offered(t, fsys, p)
		for _, mode := range []os.FileMode{0o000, 0o200, 0o644} {
			if err := os.Chmod(dir+p, mode); err != nil {
				t.Fatal(err)
			}
			if i, g, err := fsys.Identity(p); err != nil || i != ino || g != gen {
				t.Errorf("%s at mode %o: %d,%d,%v want %d,%d,nil", p, mode, i, g, err, ino, gen)
			}
		}
		os.Chmod(dir+p, 0o755) // let the cleanup remove it
	}
}

// A directory above the object that cannot be searched is the host failing,
// not a statement about the object: the answer is an error that is not
// ErrUnsupported, so that a caller asks again instead of concluding anything.
// (A superuser searches every directory: the test cannot make the host fail.)
func TestIdentityUnsearchableParentIsTransient(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root searches every directory")
	}
	fsys, dir := identityFixture(t)
	if err := os.Mkdir(dir+"/d", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/d/f", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ino, gen := offered(t, fsys, "/d/f")
	if err := os.Chmod(dir+"/d", 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir+"/d", 0o755)
	_, _, err := fsys.Identity("/d/f")
	if err == nil || errors.Is(err, errors.ErrUnsupported) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an unsearchable parent answered %v, want a transient error", err)
	}
	// And once the host can be asked again, the identity is the same one.
	if err := os.Chmod(dir+"/d", 0o755); err != nil {
		t.Fatal(err)
	}
	if i, g, err := fsys.Identity("/d/f"); err != nil || i != ino || g != gen {
		t.Errorf("after the parent is searchable again: %d,%d,%v want %d,%d,nil", i, g, err, ino, gen)
	}
}

// A filesystem answers the same way for every object on it: when one object
// has an identity, a file, a directory and the root all do.
func TestIdentityIsOfTheFilesystemNotTheObject(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/f", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/d", 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, werr := fsys.Identity("/f")
	want := werr == nil
	for _, p := range []string{"/", "/d", "/f"} {
		if _, _, err := fsys.Identity(p); (err == nil) != want {
			t.Errorf("%q answered %v, but a file there answers %v", p, err, werr)
		}
	}
}

func TestIdentityReplacedObjectDiffers(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/a", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ino, gen := offered(t, fsys, "/a")
	// Remove and re-create until the host hands the inode number back (it
	// often does at once), then the pair must still differ.
	for range 200 {
		if err := os.Remove(dir + "/a"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
		if err := os.WriteFile(dir+"/a", nil, 0o644); err != nil {
			t.Fatal(err)
		}
		i, g, err := fsys.Identity("/a")
		if err != nil {
			continue // fail-closed is acceptable
		}
		if i == ino && g == gen {
			t.Fatalf("a replaced object kept the identity %d,%d", i, g)
		}
	}
}

func TestIdentityRefusals(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/f", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", dir+"/l"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(dir+"/p", 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/l", "/p"} {
		// Whatever the filesystem, a link or a FIFO is never an identity, and
		// it is a refusal that holds every time.
		if _, _, err := fsys.Identity(p); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: %v, want ErrUnsupported", p, err)
		}
	}
	if _, _, err := fsys.Identity("/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing path: %v, want ErrNotExist", err)
	}
	if _, _, err := fsys.Identity("/../escape"); err == nil || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a path outside the root: %v, want an error that is not ErrUnsupported", err)
	}
}

// The branches the kernel does not take on a healthy tree: a descriptor that
// cannot be asked, a real file whose filesystem cannot give a handle, a handle
// with nothing in it, and a host failing once.
func TestIdentityOfFdRefusals(t *testing.T) {
	// A bad descriptor is the host failing, not "never".
	if _, _, err := identityOfFd(-1); err == nil || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a bad descriptor: %v, want a transient error", err)
	}
	// procfs keeps no export operations: a regular file on it has an inode
	// and a type and no handle.
	f, err := os.Open("/proc/self/stat")
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if _, _, err := handleOf(int(f.Fd())); err == nil {
		t.Skip("procfs gives a file handle on this kernel")
	}
	if _, _, err := identityOfFd(int(f.Fd())); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a file whose filesystem gives no handle: %v, want ErrUnsupported", err)
	}
	g, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	defer func(old func(int) (int32, []byte, error)) { handleOf = old }(handleOf)
	handleOf = func(int) (int32, []byte, error) { return 1, nil, nil }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("an empty handle: %v, want ErrUnsupported", err)
	}
	handleOf = func(int) (int32, []byte, error) { return 0, nil, unix.EMFILE }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, unix.EMFILE) || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a failed handle lookup (EMFILE): %v, want it returned as it is", err)
	}
}

// A FUSE mount cannot be made in a test, so the filesystem type is forced: its
// handles are refused whatever name_to_handle_at says, and without reading one.
func TestIdentityRefusesFUSE(t *testing.T) {
	g, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	defer func(s func(int) (int64, error), h func(int) (int32, []byte, error)) { statfsType, handleOf = s, h }(statfsType, handleOf)
	asked := false
	handleOf = func(int) (int32, []byte, error) { asked = true; return 1, []byte{1, 2, 3}, nil }
	statfsType = func(int) (int64, error) { return unix.FUSE_SUPER_MAGIC, nil }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a FUSE filesystem: %v, want ErrUnsupported", err)
	}
	if asked {
		t.Error("a FUSE filesystem was asked for its handle")
	}
	// Control: the same descriptor on another filesystem type is identified.
	statfsType = func(int) (int64, error) { return unix.TMPFS_MAGIC, nil }
	if _, _, err := identityOfFd(int(g.Fd())); err != nil {
		t.Errorf("control: %v", err)
	}
	// A statfs that fails is the host failing once, unless the call is not
	// there at all (a seccomp filter, an old kernel): that never changes.
	statfsType = func(int) (int64, error) { return 0, unix.ENOMEM }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, unix.ENOMEM) || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a failed statfs: %v, want it returned as it is", err)
	}
	statfsType = func(int) (int64, error) { return 0, unix.ENOSYS }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("statfs ENOSYS: %v, want ErrUnsupported", err)
	}
	// The same for statx.
	defer func(old func(int, *unix.Statx_t) error) { statxOf = old }(statxOf)
	statxOf = func(int, *unix.Statx_t) error { return unix.EPERM }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("statx EPERM: %v, want ErrUnsupported", err)
	}
	statxOf = func(int, *unix.Statx_t) error { return unix.EMFILE }
	if _, _, err := identityOfFd(int(g.Fd())); !errors.Is(err, unix.EMFILE) || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("statx EMFILE: %v, want it returned as it is", err)
	}
}

// The real statfs of a descriptor answers a type, and it is not FUSE here.
func TestStatfsType(t *testing.T) {
	g, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	magic, err := statfsType(int(g.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if magic == 0 || magic == unix.FUSE_SUPER_MAGIC {
		t.Errorf("statfs type %#x", magic)
	}
	if fuseSuperMagic != unix.FUSE_SUPER_MAGIC {
		t.Errorf("fuseSuperMagic %#x differs from x/sys's %#x", fuseSuperMagic, unix.FUSE_SUPER_MAGIC)
	}
	if _, err := statfsType(-1); err == nil {
		t.Error("statfs of a bad descriptor succeeded")
	}
}

// Which failures of name_to_handle_at are "never" and which are "not now".
func TestHandleError(t *testing.T) {
	for _, c := range []struct {
		err         error
		unsupported bool
	}{
		{unix.EOPNOTSUPP, true},
		{unix.ENOSYS, true},
		{unix.EPERM, true},
		{unix.EINVAL, true},
		{unix.EOVERFLOW, true},
		{unix.EBADF, false},
		{unix.ENOMEM, false},
		{unix.EMFILE, false},
		{unix.ENFILE, false},
		{unix.EIO, false},
		{unix.EINTR, false},
	} {
		got := handleError(c.err)
		if errors.Is(got, errors.ErrUnsupported) != c.unsupported {
			t.Errorf("%v: unsupported = %v, want %v", c.err, !c.unsupported, c.unsupported)
		}
		if !c.unsupported && got != c.err {
			t.Errorf("%v was changed into %v", c.err, got)
		}
	}
}

func TestIdentifiable(t *testing.T) {
	full := uint32(unix.STATX_INO | unix.STATX_TYPE)
	for _, c := range []struct {
		name string
		mask uint32
		mode uint16
		want bool
	}{
		{"file", full, unix.S_IFREG, true},
		{"directory", full, unix.S_IFDIR, true},
		{"symlink", full, unix.S_IFLNK, false},
		{"fifo", full, unix.S_IFIFO, false},
		{"no inode", unix.STATX_TYPE, unix.S_IFREG, false},
		{"no type", unix.STATX_INO, unix.S_IFREG, false},
	} {
		if got := identifiable(&unix.Statx_t{Mask: c.mask, Mode: c.mode}); got != c.want {
			t.Errorf("%s: identifiable = %v, want %v", c.name, got, c.want)
		}
	}
}
