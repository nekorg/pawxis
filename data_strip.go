package vaxis

import (
	"encoding/base64"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// stripZ keeps a data strip above text and every other image: a shader
// reading it must get the strip's pixels, not whatever was drawn over them.
const stripZ = 1 << 30

// DataStrip is a one pixel tall rgb image whose bytes are read by a kitty
// custom shader rather than looked at. It is drawn like a [PixelImage],
// once per frame, but its contents change every frame, so after the first
// upload only the bytes that changed go out, as a kitty frame edit.
//
// A full upload goes out instead whenever kitty may have lost the image:
// after a refresh (resize, Refresh, DropGraphics, screen switches), when
// kitty answers an edit with ENOENT, and every keyframe interval in case of
// anything else. Full screen mode only; the primary screen renderer skips it.
//
// Like PixelImage, create, fill and draw it on the goroutine that renders.
type DataStrip struct {
	vx       *Vaxis
	id       uint64
	px       []byte
	sent     []byte
	keyframe time.Duration

	uploaded    bool
	uploadEpoch uint64
	lastFull    time.Time
	// wrote marks a strip whose placement went out this frame with its data
	wrote     bool
	lost      atomic.Bool
	destroyed bool
}

// NewDataStrip makes a strip width pixels wide. It fails when the window is
// known to be narrower, a strip kitty clips is a strip a shader cannot read.
func (vx *Vaxis) NewDataStrip(width int) (*DataStrip, error) {
	if width <= 0 || width > 0xffff {
		return nil, fmt.Errorf("vaxis: data strip width %d out of range", width)
	}
	vx.mu.Lock()
	defer vx.mu.Unlock()
	if vx.winSize.XPixel > 0 && width > vx.winSize.XPixel {
		return nil, fmt.Errorf("vaxis: data strip is %d px, the window only %d", width, vx.winSize.XPixel)
	}
	id := vx.nextGraphicID()
	if id == 0 || id > uint64(^uint32(0)) {
		return nil, fmt.Errorf("kitty image ID space exhausted")
	}
	s := &DataStrip{
		vx: vx, id: id, keyframe: time.Second,
		px: make([]byte, width*3), sent: make([]byte, width*3),
	}
	if vx.strips == nil {
		vx.strips = map[uint64]*DataStrip{}
	}
	vx.strips[id] = s
	return s, nil
}

// Pixels is the strip's rgb bytes, read when the frame renders.
func (s *DataStrip) Pixels() []byte { return s.px }

// SetKeyframe sets how often a full upload goes out even when nothing says
// the image is gone. 0 turns it off. The default is a second.
func (s *DataStrip) SetKeyframe(d time.Duration) { s.keyframe = d }

// Draw puts the strip at a cell for this frame. Like every placement it is
// gone after the next Render unless drawn again.
func (s *DataStrip) Draw(col int, row int) {
	if s == nil || s.destroyed {
		panic("vaxis: draw destroyed data strip")
	}
	s.vx.place(placementKey{col: col, row: row, id: s.id, z: stripZ, pixelID: 1}, (*stripPlacement)(s))
}

// Destroy drops the strip's placement and frees it in the terminal. Safe to
// call more than once.
func (s *DataStrip) Destroy() {
	if s == nil || s.destroyed {
		return
	}
	s.destroyed = true
	s.vx.mu.Lock()
	delete(s.vx.strips, s.id)
	s.vx.mu.Unlock()
	s.vx.removeImagePlacement(s.id)
	s.vx.writeControlString(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", s.id))
}

func (s *DataStrip) needsFull() bool {
	return !s.uploaded || s.uploadEpoch != s.vx.graphicsEpoch || s.lost.Load() ||
		(s.keyframe > 0 && time.Since(s.lastFull) >= s.keyframe)
}

// writeFull sends and places the whole strip at the cursor. Sending data for
// an id deletes its placements in kitty, so it always places again.
func (s *DataStrip) writeFull(w io.Writer) {
	s.lost.Store(false)
	writeStripChunks(w, fmt.Sprintf("a=T,f=24,i=%d,p=1,s=%d,v=1,C=1,z=%d,q=1", s.id, len(s.px)/3, stripZ), s.px)
	copy(s.sent, s.px)
	s.uploaded = true
	s.uploadEpoch = s.vx.graphicsEpoch
	s.lastFull = time.Now()
}

// writeEdit sends the changed pixels, first to last, as one frame edit.
func (s *DataStrip) writeEdit(w io.Writer) {
	lo := 0
	for lo < len(s.px) && s.px[lo] == s.sent[lo] {
		lo++
	}
	if lo == len(s.px) {
		return
	}
	hi := len(s.px) - 1
	for s.px[hi] == s.sent[hi] {
		hi--
	}
	x0, x1 := lo/3, hi/3
	ctrl := fmt.Sprintf("a=f,i=%d,r=1,x=%d,y=0,s=%d,v=1,X=1,f=24,q=1", s.id, x0, x1-x0+1)
	writeStripChunks(w, ctrl, s.px[x0*3:(x1+1)*3])
	copy(s.sent[x0*3:(x1+1)*3], s.px[x0*3:(x1+1)*3])
}

func writeStripChunks(w io.Writer, ctrl string, data []byte) {
	b64 := base64.StdEncoding.EncodeToString(data)
	for off := 0; off < len(b64); off += 4096 {
		end := min(off+4096, len(b64))
		more := 0
		if end < len(b64) {
			more = 1
		}
		if off == 0 {
			_, _ = fmt.Fprintf(w, "\x1b_G%s,m=%d;%s\x1b\\", ctrl, more, b64[off:end])
		} else {
			_, _ = fmt.Fprintf(w, "\x1b_Gm=%d;%s\x1b\\", more, b64[off:end])
		}
	}
}

// stripPlacement is a DataStrip as the frame diff sees it.
type stripPlacement DataStrip

func (p *stripPlacement) writePlacement(w io.Writer, _ placementKey) {
	s := (*DataStrip)(p)
	s.wrote = true
	if s.needsFull() {
		s.writeFull(w)
		return
	}
	_, _ = fmt.Fprintf(w, "\x1b_Ga=p,i=%d,p=1,C=1,z=%d,q=1\x1b\\", s.id, stripZ)
	s.writeEdit(w)
}

func (p *stripPlacement) deletePlacement(w io.Writer, _ placementKey) {
	// lowercase keeps the data, the strip may be placed again next frame
	_, _ = fmt.Fprintf(w, "\x1b_Ga=d,d=i,i=%d,p=1,q=2\x1b\\", p.id)
}

// syncStrips brings every strip drawn this frame up to date, for the ones
// the placement diff left alone because they did not move.
func (vx *Vaxis) syncStrips() {
	for key, p := range vx.graphicsNext {
		sp, ok := p.(*stripPlacement)
		if !ok {
			continue
		}
		s := (*DataStrip)(sp)
		if s.wrote {
			s.wrote = false
			continue
		}
		if s.needsFull() {
			vx.tw.writeCUP(key.row+1, key.col+1)
			s.writeFull(vx.tw)
			continue
		}
		s.writeEdit(vx.tw)
	}
}

// stripLost handles a graphics reply. An ENOENT for a strip means kitty no
// longer has it: mark it so the next frame sends it whole, and report true
// so the caller asks for that frame.
func (vx *Vaxis) stripLost(reply string) bool {
	// "Gi=12,r=1;ENOENT:..."
	head, msg, ok := strings.Cut(reply, ";")
	if !ok || !strings.HasPrefix(msg, "ENOENT") {
		return false
	}
	for _, kv := range strings.Split(strings.TrimPrefix(head, "G"), ",") {
		v, found := strings.CutPrefix(kv, "i=")
		if !found {
			continue
		}
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return false
		}
		vx.mu.Lock()
		s := vx.strips[id]
		vx.mu.Unlock()
		if s == nil {
			return false
		}
		s.lost.Store(true)
		return true
	}
	return false
}
