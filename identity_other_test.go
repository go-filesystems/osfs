// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build !linux

package osfs

import (
	"errors"
	"testing"
)

// Where no durable identity is offered, Identity says so, for every object
// alike, as a refusal that holds every time, and never guesses.
func TestIdentityNotOffered(t *testing.T) {
	dir := t.TempDir()
	fsys, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	for _, p := range []string{"/", "/missing"} {
		if _, _, err := fsys.Identity(p); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("a platform without a durable identity answered %v for %q, want ErrUnsupported", err, p)
		}
	}
}
