package vaxis

import (
	"bytes"
	"image"
	"io"
	"strings"
	"testing"
)

// fakePlacer records what the diff asked it to do.
type fakePlacer struct{ tag string }

func (f *fakePlacer) writePlacement(w io.Writer, _ placementKey) {
	_, _ = io.WriteString(w, "<place "+f.tag+">")
}

func (f *fakePlacer) deletePlacement(w io.Writer, _ placementKey) {
	_, _ = io.WriteString(w, "<delete "+f.tag+">")
}

// A placement staged after a render that had none has to go out. It did not,
// because the last frame and the next frame were the same map.
func TestAPlacementStagedAfterTheFirstRenderStillGoesOut(t *testing.T) {
	var out bytes.Buffer
	vx := newWriterTestVaxis(&out)

	vx.render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	vx.place(placementKey{col: 1, row: 0, id: 7, w: 1, h: 1}, &fakePlacer{tag: "a"})
	vx.render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "<place a>") {
		t.Fatalf("second frame did not place: %q", out.String())
	}
}

func TestAPlacementNobodyStagedAgainIsDeleted(t *testing.T) {
	var out bytes.Buffer
	vx := newWriterTestVaxis(&out)

	vx.place(placementKey{col: 1, row: 0, id: 7, w: 1, h: 1}, &fakePlacer{tag: "a"})
	vx.render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	vx.render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "<delete a>") {
		t.Fatalf("frame with nothing staged did not delete: %q", out.String())
	}
}

func TestAnUnchangedPlacementIsNotWrittenTwice(t *testing.T) {
	var out bytes.Buffer
	vx := newWriterTestVaxis(&out)
	key := placementKey{col: 1, row: 0, id: 7, w: 1, h: 1}

	vx.place(key, &fakePlacer{tag: "a"})
	vx.render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	vx.place(key, &fakePlacer{tag: "a"})
	vx.render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Contains(got, "<place a>") || strings.Contains(got, "<delete a>") {
		t.Fatalf("unchanged placement was rewritten: %q", got)
	}
}

func TestBeginGraphicsFrameDropsPlacementsFromSuppressedFrame(t *testing.T) {
	var out bytes.Buffer
	vx := newWriterTestVaxis(&out)
	vx.visibility = visibilityState{known: true, potentiallyVisible: false}

	vx.BeginGraphicsFrame()
	vx.place(placementKey{col: 0, row: 0, id: 7, w: 1, h: 1}, &fakePlacer{tag: "old"})
	vx.Render()

	vx.BeginGraphicsFrame()
	vx.place(placementKey{col: 1, row: 0, id: 8, w: 1, h: 1}, &fakePlacer{tag: "current"})
	vx.Render()

	vx.setVisibility(true)
	vx.Render()
	if _, err := vx.tw.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Contains(got, "<place old>") || !strings.Contains(got, "<place current>") {
		t.Fatalf("visible frame placed stale graphics: %q", got)
	}
}

func TestKittyImageDestroyDeferredIntoSyncFrame(t *testing.T) {
	var out bytes.Buffer
	vx := newWriterTestVaxis(&out)
	vx.caps.synchronizedUpdate = true
	vx.winSize = Resize{Cols: 2, Rows: 1, XPixel: 16, YPixel: 16}

	pix := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	img1 := vx.NewKittyPixels(pix)
	img2 := vx.NewKittyPixels(pix)

	img1.Draw(vx.Window())
	vx.Render()
	out.Reset()

	// destroy old image before Render, matching pawbar's paint -> Render order
	img2.Draw(vx.Window())
	img1.Destroy()
	img1.Destroy()
	if out.Len() != 0 {
		t.Fatalf("Destroy wrote outside Render: %q", out.String())
	}

	vx.Render()
	got := out.String()
	if !strings.HasPrefix(got, hideCursorSeq+syncUpdateStartSeq) || !strings.HasSuffix(got, syncUpdateEndSeq) {
		t.Fatalf("render output not wrapped in sync update: %q", got)
	}
	if strings.Count(got, "a=d,d=I,i=1,q=2") != 1 {
		t.Fatalf("expected single deferred image delete for id 1: %q", got)
	}
	if strings.Contains(got, "a=d,d=i,i=1,") {
		t.Fatalf("redundant placement delete emitted for destroyed image: %q", got)
	}
	if !strings.Contains(got, "a=p,i=2,") {
		t.Fatalf("replacement image placement missing: %q", got)
	}
}

func TestPixelImageAndDataStripDestroyDeferredIntoSyncFrame(t *testing.T) {
	vx, out := pixelTestVaxis(t)
	vx.caps.synchronizedUpdate = true

	pimg, err := vx.NewPixelImage(2, 1, make([]byte, 8))
	if err != nil {
		t.Fatal(err)
	}
	strip, err := vx.NewDataStrip(3)
	if err != nil {
		t.Fatal(err)
	}

	pimg.Draw(placementForTest())
	strip.Draw(0, 0)
	vx.Render()
	out.Reset()

	pimg.Destroy()
	pimg.Destroy()
	strip.Destroy()
	strip.Destroy()
	if out.Len() != 0 {
		t.Fatalf("Destroy wrote outside Render: %q", out.String())
	}

	vx.Render()
	got := out.String()
	if !strings.HasPrefix(got, hideCursorSeq+syncUpdateStartSeq) || !strings.HasSuffix(got, syncUpdateEndSeq) {
		t.Fatalf("render output not wrapped in sync update: %q", got)
	}
	if strings.Count(got, "a=d,d=I,i="+itoa(pimg.id)+",q=2") != 1 {
		t.Fatalf("missing deferred PixelImage delete: %q", got)
	}
	if strings.Count(got, "a=d,d=I,i="+itoa(strip.id)+",q=2") != 1 {
		t.Fatalf("missing deferred DataStrip delete: %q", got)
	}
}
