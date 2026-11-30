//go:build !unix

package app

import "errors"

func makeTestFIFO(string) error {
	return errors.New("mkfifo unsupported on this platform")
}
