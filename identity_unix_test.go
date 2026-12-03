// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux || darwin

package osfs

import (
	"os"
	"syscall"
	"testing"
	"time"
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
	if _, _, ok := fsys.Identity("/"); !ok {
		t.Log("the root has no durable identity on this filesystem")
	}
}
