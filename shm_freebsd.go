package vaxis

import (
	"os"
	"strconv"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"
)

// sysShmOpen2 is what libc's shm_open calls. x/sys only has the old
// shm_open, which needs COMPAT_FREEBSD12 in the kernel.
const sysShmOpen2 = 571

var shmSeq atomic.Uint64

// newShmObject writes b to a fresh POSIX shared memory object and returns
// the name to hand the terminal. The terminal unlinks the object once it
// has read it, so every call needs a name of its own.
func newShmObject(b []byte) (string, error) {
	name := "/vaxis-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatUint(shmSeq.Add(1), 36)
	fd, err := shmOpen(name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL)
	if err != nil {
		return "", err
	}
	f := os.NewFile(uintptr(fd), name)
	// writes don't grow the object
	if err = f.Truncate(int64(len(b))); err == nil {
		_, err = f.Write(b)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		unlinkShmObject(name)
		return "", err
	}
	return name, nil
}

func shmOpen(name string, flags int) (int, error) {
	p, err := unix.BytePtrFromString(name)
	if err != nil {
		return -1, err
	}
	fd, _, errno := unix.Syscall6(sysShmOpen2, uintptr(unsafe.Pointer(p)), uintptr(flags|unix.O_CLOEXEC), 0o600, 0, 0, 0)
	if errno != 0 {
		return -1, &os.PathError{Op: "shm_open", Path: name, Err: errno}
	}
	return int(fd), nil
}

// unlinkShmObject drops an object the terminal never claimed.
func unlinkShmObject(name string) {
	if name == "" {
		return
	}
	if p, err := unix.BytePtrFromString(name); err == nil {
		_, _, _ = unix.Syscall(unix.SYS_SHM_UNLINK, uintptr(unsafe.Pointer(p)), 0, 0)
	}
}
