// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build !linux && !darwin

package osfs

import "testing"

// Where no durable identity is offered, Identity says so and never guesses.
func TestIdentityNotOffered(t *testing.T) {
	fsys, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	if _, _, ok := fsys.Identity("/"); ok {
		t.Error("a platform without a durable identity reported one")
	}
}
