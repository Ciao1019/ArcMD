//go:build unix

package app

import "syscall"

func makeTestFIFO(path string) error {
	return syscall.Mkfifo(path, 0o600)
}
