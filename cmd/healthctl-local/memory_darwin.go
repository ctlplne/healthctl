package main

import (
	"encoding/binary"
	"syscall"
)

func physicalMemory() uint64 {
	value, err := syscall.Sysctl("hw.memsize")
	// Sysctl removes one trailing NUL even for a binary 64-bit value.
	if err != nil || len(value) < 7 || len(value) > 8 {
		return 0
	}
	var raw [8]byte
	copy(raw[:], value)
	return binary.LittleEndian.Uint64(raw[:])
}
