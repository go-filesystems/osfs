// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

package osfs

import (
	"testing"
	"time"

	filesystem "github.com/go-filesystems/interface"
)

func TestDigestIdentity(t *testing.T) {
	fine := filesystem.NewTimestamp(time.Unix(1700000000, 123456789), time.Nanosecond)
	coarse := filesystem.NewTimestamp(time.Unix(1700000000, 120000000), 10*time.Millisecond)

	if _, ok := digestIdentity(filesystem.Timestamp{}, 0, false); ok {
		t.Error("nothing recorded: want not-ok")
	}
	if _, ok := digestIdentity(coarse, 0, false); ok {
		t.Error("a millisecond-granule birth time alone: want not-ok")
	}
	a, ok := digestIdentity(fine, 0, false)
	if !ok {
		t.Fatal("a fine birth time alone: want ok")
	}
	if b, _ := digestIdentity(fine, 0, false); a != b {
		t.Error("same input, different digest")
	}
	if b, _ := digestIdentity(filesystem.NewTimestamp(time.Unix(1700000000, 123456790), time.Nanosecond), 0, false); a == b {
		t.Error("birth time moved by 1 ns, same digest")
	}
	g1, ok := digestIdentity(filesystem.Timestamp{}, 7, true)
	if !ok {
		t.Fatal("a generation alone: want ok")
	}
	if g2, _ := digestIdentity(filesystem.Timestamp{}, 8, true); g1 == g2 {
		t.Error("generation moved, same digest")
	}
	if g3, _ := digestIdentity(coarse, 7, true); g3 == g1 {
		t.Error("a coarse birth time was not folded in beside a generation")
	}
	if g4, _ := digestIdentity(filesystem.Timestamp{}, 0, true); g4 == a {
		t.Error("generation 0 collides with an absent generation")
	}
}
