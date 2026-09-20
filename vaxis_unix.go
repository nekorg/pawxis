//go:build darwin || freebsd || linux || netbsd || openbsd || zos || illumos

package vaxis

import (
	"os/signal"
	"syscall"
	"time"

	"go.rockorager.dev/vaxis/log"
	"golang.org/x/sys/unix"
)

func (vx *Vaxis) setupSignals() {
	// SIGWINCH as well as the in-band report, never instead of it.
	//
	// Mode 2048 is the terminal promising to say when the grid changes, and a
	// terminal that only remembers on a window resize leaves the application
	// laid out for a grid that is gone: ghostty does exactly that when the
	// font size changes under a window that stands still, and everything is in
	// the wrong place until the window is resized. The kernel does not forget.
	// A resize that arrives twice is a resize that is applied once, because
	// detectResize compares before it posts.
	signal.Notify(
		vx.chSigWinSz,
		syscall.SIGWINCH,
	)
	signal.Notify(
		vx.chSigKill,
		// kill signals
		syscall.SIGABRT,
		syscall.SIGBUS,
		syscall.SIGFPE,
		syscall.SIGILL,
		syscall.SIGINT,
		syscall.SIGQUIT,
		syscall.SIGSEGV,
		syscall.SIGTERM,
	)
}

// reportWinsize
func (vx *Vaxis) reportWinsize() (Resize, error) {
	vx.mu.Lock()
	inBandResize := vx.caps.inBandResize
	xtwinops := vx.xtwinops
	reportSizeChars := vx.caps.reportSizeChars
	reportSizePixels := vx.caps.reportSizePixels
	vx.mu.Unlock()
	if inBandResize {
		select {
		case report := <-vx.chSizeReport:
			if report.chars && report.pixels {
				return report.size, nil
			}
		default:
		}
	}
	// The kernel before the terminal. A terminal sets the pty's window size
	// when it resizes and the kernel has held it ever since: that answer is
	// free, cannot be late, and cannot be stale. Asking the terminal instead
	// is a round trip whose answer some terminals compute from a state they
	// have not finished changing, which lands the application in a layout for
	// a grid that is gone.
	//
	// The one thing the kernel can be short of is pixels: a multiplexer
	// passes cells through and reports no pixel size at all. That is what the
	// terminal's own answer is for.
	size, err := vx.winsizeFromKernel()
	if err == nil && (size.XPixel > 0 && size.YPixel > 0) {
		return size, nil
	}
	if xtwinops && reportSizeChars && reportSizePixels {
		log.Trace("requesting screen size from terminal")
		vx.drainSizeReports()
		vx.writeControlString(textAreaSize)
		deadline := time.NewTimer(100 * time.Millisecond)
		defer deadline.Stop()
		asked := Resize{}
		chars := false
		pixels := false
		for !chars || !pixels {
			select {
			case <-deadline.C:
				// The terminal said it would answer and did not.
				log.Debug("screen size request deadline exceeded, keeping the kernel's answer")
				return size, err
			case report := <-vx.chSizeReport:
				if report.chars {
					asked.Cols = report.size.Cols
					asked.Rows = report.size.Rows
					chars = true
				}
				if report.pixels {
					asked.XPixel = report.size.XPixel
					asked.YPixel = report.size.YPixel
					pixels = true
				}
			}
		}
		// Cells from the kernel where it has them, because that is the half
		// an application lays out with.
		if err == nil && size.Cols > 0 && size.Rows > 0 {
			asked.Cols, asked.Rows = size.Cols, size.Rows
		}
		return asked, nil
	}
	return vx.winsizeFromKernel()
}

// winsizeFromKernel asks the tty how big it is, which is the answer that does
// not depend on the terminal choosing to say.
func (vx *Vaxis) winsizeFromKernel() (Resize, error) {
	log.Trace("requesting screen size from ioctl")
	ws, err := unix.IoctlGetWinsize(int(vx.tty.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		cws, err := vx.tty.Size()
		if err == nil {
			return cws, nil
		}

		return Resize{}, err
	}
	return Resize{
		Cols:   int(ws.Col),
		Rows:   int(ws.Row),
		XPixel: int(ws.Xpixel),
		YPixel: int(ws.Ypixel),
	}, nil
}
