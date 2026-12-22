//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func lock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_NB|syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func detached(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func availableBytes(path string) uint64 {
	var stats syscall.Statfs_t
	if syscall.Statfs(path, &stats) != nil {
		return 0
	}
	return uint64(stats.Bavail) * uint64(stats.Bsize)
}
