//go:build !windows

package engine

import "syscall"

func dupTunFD(fd int) (int, error) {
	return syscall.Dup(fd)
}
