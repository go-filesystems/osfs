// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

package osfs

import "testing"

func TestDigestHandle(t *testing.T) {
	if _, ok := digestHandle(1, nil); ok {
		t.Error("an empty handle: want not-ok")
	}
	a, ok := digestHandle(1, []byte{1, 2, 3, 4})
	if !ok {
		t.Fatal("a handle: want ok")
	}
	if b, _ := digestHandle(1, []byte{1, 2, 3, 4}); a != b {
		t.Error("same handle, different digest")
	}
	if b, _ := digestHandle(2, []byte{1, 2, 3, 4}); a == b {
		t.Error("another handle type, same digest")
	}
	if b, _ := digestHandle(1, []byte{1, 2, 3, 5}); a == b {
		t.Error("another handle, same digest")
	}
	if b, _ := digestHandle(1, []byte{1, 2, 3}); a == b {
		t.Error("a shorter handle, same digest")
	}
}
