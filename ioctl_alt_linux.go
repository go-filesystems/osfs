// Copyright (c) 2026, go-filesystems
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux && (ppc64 || ppc64le || mips || mipsle || mips64 || mips64le)

package osfs

// iocRead is _IOC_READ << _IOC_DIRSHIFT in the powerpc and mips layout (3
// bits of direction at bit 29, 13 bits of size; arch/powerpc/include/uapi/asm
// /ioctl.h, arch/mips/include/uapi/asm/ioctl.h).
const iocRead uint = 2 << 29
