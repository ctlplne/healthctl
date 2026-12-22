package main

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

func lock(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}
func detached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
func availableBytes(path string) uint64 {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}
	var available uint64
	result, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&available)), 0, 0)
	if result == 0 {
		return 0
	}
	return available
}

func physicalMemory() uint64 {
	// MEMORYSTATUSEX consists of two DWORDs and seven DWORDLONGs.
	var state struct {
		Length, Load uint32
		Total        uint64
		Remaining    [6]uint64
	}
	state.Length = uint32(unsafe.Sizeof(state))
	result, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&state)))
	if result == 0 {
		return 0
	}
	return state.Total
}
