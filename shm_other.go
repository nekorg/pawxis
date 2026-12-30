//go:build !linux && !freebsd

package vaxis

import "errors"

func newShmObject([]byte) (string, error) {
	return "", errors.New("shared memory graphics unsupported on this platform")
}

func unlinkShmObject(string) {}
