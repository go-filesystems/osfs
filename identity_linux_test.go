// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osfs

import (
	"os"
	"testing"
	"unsafe"
)

// FS_IOC_GETVERSION is _IOR('v', 1, long): 0x80087601 with an 8-byte long,
// 0x80047601 with a 4-byte one (linux/fs.h), and 0x40087601 / 0x40047601 in
// the powerpc and mips layout.
func TestFsIocGetVersionValue(t *testing.T) {
	want := uint(0x80007601)
	if iocRead == 2<<29 {
		want = 0x40007601
	}
	want |= uint(unsafe.Sizeof(uintptr(0))) << 16
	if fsIocGetVersion != want {
		t.Errorf("fsIocGetVersion = %#x, want %#x", uint(fsIocGetVersion), want)
	}
}

// A descriptor that cannot be asked, or that is not the inode the path had,
// answers not-ok; so does a file that cannot be opened.
func TestIdentityOfFdRefusals(t *testing.T) {
	if _, _, ok := identityOfFd(-1, 0); ok {
		t.Error("a bad descriptor reported an identity")
	}
	f, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, _, ok := identityOfFd(int(f.Fd()), 0); ok {
		t.Error("a descriptor on another inode reported an identity")
	}
}

func TestIdentityUnopenableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens everything")
	}
	fsys, dir := identityFixture(t)
	if err := os.WriteFile(dir+"/locked", []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := fsys.Identity("/locked"); ok {
		t.Error("an unopenable file reported an identity")
	}
}

// A descriptor the ioctl does not apply to answers an error, not a number.
func TestIoctlGetVersionRefused(t *testing.T) {
	var g uint32
	if err := ioctlGetVersion(-1, &g); err == nil {
		t.Error("ioctl on a bad descriptor succeeded")
	}
	f, err := os.Open("/dev/null")
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if err := ioctlGetVersion(int(f.Fd()), &g); err == nil {
		t.Error("ioctl on /dev/null succeeded")
	}
}
