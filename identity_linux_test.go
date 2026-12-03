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
