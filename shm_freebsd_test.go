package vaxis

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestShmObject(t *testing.T) {
	want := bytes.Repeat([]byte("pixel"), 100_000)
	name, err := newShmObject(want)
	if err != nil {
		t.Fatal(err)
	}
	fd, err := shmOpen(name, unix.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	got, err := io.ReadAll(f)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("read %d bytes, want %d: %v", len(got), len(want), err)
	}
	unlinkShmObject(name)
	if _, err := shmOpen(name, unix.O_RDONLY); !errors.Is(err, unix.ENOENT) {
		t.Fatalf("after unlink: %v", err)
	}
}
