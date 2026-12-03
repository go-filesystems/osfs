// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux && !ppc64 && !ppc64le && !mips && !mipsle && !mips64 && !mips64le

package osfs

// iocRead is _IOC_READ << _IOC_DIRSHIFT in the generic layout (2 bits of
// direction at bit 30, asm-generic/ioctl.h).
const iocRead uint = 2 << 30
