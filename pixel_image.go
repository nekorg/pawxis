package vaxis

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io"
)

// PixelPlacement describes an exact Kitty image placement. Source coordinates
// and dimensions are pixels; destination coordinates and dimensions are cells.
// ID must be nonzero and is scoped to its PixelImage. Drawing the same ID again
// replaces its queued placement. Z must be positive.
type PixelPlacement struct {
	ID                                             uint32
	Column, Row, Columns, Rows                     int
	SourceX, SourceY, SourceWidth, SourceHeight, Z int
}

// PixelImage is an immutable, full-resolution straight-alpha RGBA8 image.
// It uses Kitty graphics only; check [Vaxis.SupportsKittyGraphics] before use.
// Only the pixels are immutable: create images and call their methods on the
// same goroutine that draws and renders Vaxis. These operations are not safe
// to call concurrently.
type PixelImage struct {
	vx          *Vaxis
	id          uint64
	width       int
	height      int
	png         []byte
	uploaded    bool
	uploadEpoch uint64
	destroyed   bool
	generation  uint64
}

// NewPixelImage synchronously PNG-encodes a static straight-alpha RGBA8 image.
func (vx *Vaxis) NewPixelImage(width int, height int, rgba []byte) (*PixelImage, error) {
	if width <= 0 || height <= 0 || width > int(^uint(0)>>1)/4/height || len(rgba) != width*height*4 {
		return nil, fmt.Errorf("invalid RGBA8 image dimensions or data length")
	}
	img := &image.NRGBA{Pix: append([]byte(nil), rgba...), Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		return nil, fmt.Errorf("encode pixel image: %w", err)
	}
	id := vx.nextGraphicID()
	if id == 0 || id > uint64(^uint32(0)) {
		return nil, fmt.Errorf("kitty image ID space exhausted")
	}
	return &PixelImage{vx: vx, id: id, width: width, height: height, png: encoded.Bytes()}, nil
}

// Draw queues an exact placement. Invalid protocol rectangles panic.
// placements last one frame: whatever is not drawn again before the next
// Render gets deleted.
func (p *PixelImage) Draw(at PixelPlacement) {
	if p == nil || p.destroyed {
		panic("vaxis: draw destroyed pixel image")
	}
	if at.ID == 0 || at.Column < 0 || at.Row < 0 || at.Columns <= 0 || at.Rows <= 0 ||
		at.SourceX < 0 || at.SourceY < 0 || at.SourceWidth <= 0 || at.SourceHeight <= 0 || at.Z <= 0 ||
		at.SourceX > p.width-at.SourceWidth || at.SourceY > p.height-at.SourceHeight {
		panic("vaxis: invalid pixel image placement")
	}
	variant := fmt.Sprintf("%d/%d/%d/%d/%d/%d/%d/%d", at.ID, at.SourceX, at.SourceY,
		at.SourceWidth, at.SourceHeight, at.Columns, at.Rows, at.Z)
	// drawing the same id again replaces what is queued under it
	for key := range p.vx.graphicsNext {
		if key.id == p.id && key.pixelID == at.ID {
			delete(p.vx.graphicsNext, key)
		}
	}
	p.vx.place(placementKey{
		col: at.Column, row: at.Row, id: p.id, w: at.Columns, h: at.Rows,
		z: int32(at.Z), pixelID: at.ID, variant: variant, generation: p.generation,
	}, &pixelPlacement{img: p, at: at})
}

// pixelPlacement is one queued placement of a PixelImage. The key cannot hold
// the source rectangle and z, so they travel here.
type pixelPlacement struct {
	img *PixelImage
	at  PixelPlacement
}

func (pp *pixelPlacement) writePlacement(w io.Writer, _ placementKey) {
	p, at := pp.img, pp.at
	if !p.uploaded || p.uploadEpoch != p.vx.graphicsEpoch {
		p.writeUpload(w)
		p.uploaded = true
		p.uploadEpoch = p.vx.graphicsEpoch
	}
	_, _ = fmt.Fprintf(w, "\x1b_Ga=p,i=%d,p=%d,x=%d,y=%d,w=%d,h=%d,c=%d,r=%d,z=%d,C=1,q=2\x1b\\",
		p.id, at.ID, at.SourceX, at.SourceY, at.SourceWidth, at.SourceHeight, at.Columns, at.Rows, at.Z)
}

func (pp *pixelPlacement) deletePlacement(w io.Writer, _ placementKey) {
	_, _ = fmt.Fprintf(w, "\x1b_Ga=d,d=i,i=%d,p=%d,q=2\x1b\\", pp.img.id, pp.at.ID)
}

func (p *PixelImage) writeUpload(w io.Writer) {
	b64 := base64.StdEncoding.EncodeToString(p.png)
	for offset := 0; offset < len(b64); offset += 4096 {
		end := offset + 4096
		if end > len(b64) {
			end = len(b64)
		}
		more := 0
		if end < len(b64) {
			more = 1
		}
		if offset == 0 {
			_, _ = fmt.Fprintf(w, "\x1b_Ga=t,f=100,i=%d,m=%d,q=2;%s\x1b\\", p.id, more, b64[offset:end])
		} else {
			_, _ = fmt.Fprintf(w, "\x1b_Gm=%d,q=2;%s\x1b\\", more, b64[offset:end])
		}
	}
}

// Invalidate retains the PNG but forces a new upload before the next rendered
// placement. All queued placements of this image will be recreated, including
// those drawn before Invalidate was called.
func (p *PixelImage) Invalidate() {
	if p == nil || p.destroyed {
		return
	}
	p.uploaded = false
	p.generation++
}

// Destroy removes pending placements, deletes terminal data, and releases the
// cached PNG. It is safe to call repeatedly.
func (p *PixelImage) Destroy() {
	if p == nil || p.destroyed {
		return
	}
	p.destroyed = true
	p.vx.removeImagePlacement(p.id)
	p.vx.writeControlString(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", p.id))
	p.png = nil
	p.uploaded = false
}
