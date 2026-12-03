// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build darwin

package osfs

import (
	"syscall"
	"testing"
)

func TestIdentityOfSys(t *testing.T) {
	if _, _, ok := identityOfSys(nil); ok {
		t.Error("no Stat_t: want not-ok")
	}
	if _, _, ok := identityOfSys(&syscall.Stat_t{Gen: 5}); ok {
		t.Error("inode 0: want not-ok")
	}
	st := &syscall.Stat_t{Ino: 42, Gen: 5}
	ino, g, ok := identityOfSys(st)
	if !ok || ino != 42 {
		t.Fatalf("got %d,%d,%v want ino 42, ok", ino, g, ok)
	}
	if _, g2, _ := identityOfSys(&syscall.Stat_t{Ino: 42, Gen: 6}); g2 == g {
		t.Error("st_gen moved, same digest")
	}
}
