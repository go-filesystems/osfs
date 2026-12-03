// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osfs

import (
	"errors"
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

func TestIdentityDurable(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/a", []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	ino, gen, ok := fsys.Identity("/a")
	if !ok {
		t.Skip("this filesystem offers no durable identity")
	}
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
	if i, g, ok := fsys.Identity("/a"); !ok || i != ino || g != gen {
		t.Errorf("after write+chmod: %d,%d,%v want %d,%d,true", i, g, ok, ino, gen)
	}
	if err := os.Rename(dir+"/a", dir+"/b"); err != nil {
		t.Fatal(err)
	}
	if i, g, ok := fsys.Identity("/b"); !ok || i != ino || g != gen {
		t.Errorf("after rename: %d,%d,%v want %d,%d,true", i, g, ok, ino, gen)
	}
	// A second FS over the same directory (a restart) answers the same.
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if i, g, ok := again.Identity("/b"); !ok || i != ino || g != gen {
		t.Errorf("after reopen: %d,%d,%v want %d,%d,true", i, g, ok, ino, gen)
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
		ino, gen, ok := fsys.Identity(p)
		if !ok {
			t.Skip("this filesystem offers no durable identity")
		}
		for _, mode := range []os.FileMode{0o000, 0o200, 0o644} {
			if err := os.Chmod(dir+p, mode); err != nil {
				t.Fatal(err)
			}
			if i, g, ok := fsys.Identity(p); !ok || i != ino || g != gen {
				t.Errorf("%s at mode %o: %d,%d,%v want %d,%d,true", p, mode, i, g, ok, ino, gen)
			}
		}
		os.Chmod(dir+p, 0o755) // let the cleanup remove it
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
	_, _, want := fsys.Identity("/f")
	for _, p := range []string{"/", "/d", "/f"} {
		if _, _, ok := fsys.Identity(p); ok != want {
			t.Errorf("%q answered ok=%v, but a file there answers ok=%v", p, ok, want)
		}
	}
}

func TestIdentityReplacedObjectDiffers(t *testing.T) {
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/a", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ino, gen, ok := fsys.Identity("/a")
	if !ok {
		t.Skip("this filesystem offers no durable identity")
	}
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
		i, g, ok := fsys.Identity("/a")
		if !ok {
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
	if _, _, ok := fsys.Identity("/l"); ok {
		t.Error("a symbolic link reported the identity of its target")
	}
	if err := syscall.Mkfifo(dir+"/p", 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := fsys.Identity("/p"); ok {
		t.Error("a FIFO reported an identity")
	}
	if _, _, ok := fsys.Identity("/missing"); ok {
		t.Error("a missing path reported an identity")
	}
	if _, _, ok := fsys.Identity("/../escape"); ok {
		t.Error("a path outside the root reported an identity")
	}
}

// The branches the kernel does not take on a healthy tree: a descriptor that
// cannot be asked, a real file whose filesystem cannot give a handle, and a
// handle with nothing in it.
func TestIdentityOfFdRefusals(t *testing.T) {
	if _, _, ok := identityOfFd(-1); ok {
		t.Error("a bad descriptor reported an identity")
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
	if _, _, ok := identityOfFd(int(f.Fd())); ok {
		t.Error("a file whose filesystem gives no handle reported an identity")
	}
	g, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	defer func(old func(int) (int32, []byte, error)) { handleOf = old }(handleOf)
	handleOf = func(int) (int32, []byte, error) { return 1, nil, nil }
	if _, _, ok := identityOfFd(int(g.Fd())); ok {
		t.Error("an empty handle reported an identity")
	}
	handleOf = func(int) (int32, []byte, error) { return 0, nil, errors.New("x") }
	if _, _, ok := identityOfFd(int(g.Fd())); ok {
		t.Error("a failed handle lookup reported an identity")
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
