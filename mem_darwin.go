package main

import "syscall"

// hostMemBytes is the machine's memory; 0 when it cannot be read. Sysctl
// hands back the raw little-endian value less one trailing zero byte.
func hostMemBytes() uint64 {
	v, err := syscall.Sysctl("hw.memsize")
	if err != nil || len(v) > 8 {
		return 0
	}
	var n uint64
	for i := len(v) - 1; i >= 0; i-- {
		n = n<<8 | uint64(v[i])
	}
	return n
}
