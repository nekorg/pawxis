package vaxis

import (
	"bytes"
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func stripTestVaxis(t *testing.T, xpx int) (*Vaxis, *bytes.Buffer) {
	t.Helper()
	vx, out := pixelTestVaxis(t)
	vx.winSize.XPixel = xpx
	return vx, out
}

var stripCmd = regexp.MustCompile(`\x1b_G([^;\x1b]*);?([^\x1b]*)\x1b\\`)

type stripCommand struct {
	ctrl string
	data []byte
}

// stripCommands parses the graphics commands in out, joining chunked
// payloads onto the command that started them.
func stripCommands(t *testing.T, out string) []stripCommand {
	t.Helper()
	var cmds []stripCommand
	var b64 strings.Builder
	for _, m := range stripCmd.FindAllStringSubmatch(out, -1) {
		ctrl, payload := m[1], m[2]
		cont := strings.HasPrefix(ctrl, "m=")
		if !cont {
			cmds = append(cmds, stripCommand{ctrl: ctrl})
			b64.Reset()
		}
		b64.WriteString(payload)
		if !strings.Contains(ctrl, "m=1") && len(cmds) > 0 {
			data, err := base64.StdEncoding.DecodeString(b64.String())
			if err != nil {
				t.Fatalf("bad payload in %q: %v", ctrl, err)
			}
			cmds[len(cmds)-1].data = data
		}
	}
	return cmds
}

func renderStrip(t *testing.T, vx *Vaxis, out *bytes.Buffer, s *DataStrip) []stripCommand {
	t.Helper()
	s.Draw(0, 0)
	return stripCommands(t, renderPixelTest(t, vx, out))
}

func TestDataStripFirstFrameUploadsAndPlaces(t *testing.T) {
	vx, out := stripTestVaxis(t, 20)
	s, err := vx.NewDataStrip(4)
	if err != nil {
		t.Fatal(err)
	}
	copy(s.Pixels(), []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	cmds := renderStrip(t, vx, out, s)
	if len(cmds) != 1 || !strings.HasPrefix(cmds[0].ctrl, "a=T,f=24,") || !strings.Contains(cmds[0].ctrl, ",s=4,v=1,") ||
		!strings.Contains(cmds[0].ctrl, ",q=1") {
		t.Fatalf("first frame = %+v", cmds)
	}
	if !bytes.Equal(cmds[0].data, s.Pixels()) {
		t.Fatalf("uploaded % x, want % x", cmds[0].data, s.Pixels())
	}
}

func TestDataStripSendsOnlyWhatChanged(t *testing.T) {
	vx, out := stripTestVaxis(t, 20)
	s, _ := vx.NewDataStrip(6)
	renderStrip(t, vx, out, s)

	if cmds := renderStrip(t, vx, out, s); len(cmds) != 0 {
		t.Fatalf("unchanged strip sent %+v", cmds)
	}

	// pixel 2's blue and pixel 4's red: one edit covering pixels 2 to 4
	s.Pixels()[2*3+2] = 0xaa
	s.Pixels()[4*3] = 0xbb
	cmds := renderStrip(t, vx, out, s)
	if len(cmds) != 1 || !strings.HasPrefix(cmds[0].ctrl, "a=f,") || !strings.Contains(cmds[0].ctrl, ",x=2,y=0,s=3,v=1,") {
		t.Fatalf("edit = %+v", cmds)
	}
	if !bytes.Equal(cmds[0].data, s.Pixels()[2*3:5*3]) {
		t.Fatalf("edit data % x, want % x", cmds[0].data, s.Pixels()[2*3:5*3])
	}
	if cmds := renderStrip(t, vx, out, s); len(cmds) != 0 {
		t.Fatalf("edit sent twice: %+v", cmds)
	}
}

func TestDataStripRefreshSendsItWhole(t *testing.T) {
	vx, out := stripTestVaxis(t, 20)
	s, _ := vx.NewDataStrip(3)
	renderStrip(t, vx, out, s)
	vx.refresh = true
	cmds := renderStrip(t, vx, out, s)
	var full bool
	for _, c := range cmds {
		full = full || strings.HasPrefix(c.ctrl, "a=T,")
	}
	if !full {
		t.Fatalf("refresh did not resend: %+v", cmds)
	}
}

func TestDataStripENOENTSendsItWhole(t *testing.T) {
	vx, out := stripTestVaxis(t, 20)
	s, _ := vx.NewDataStrip(3)
	other, _ := vx.NewDataStrip(3)
	renderStrip(t, vx, out, s)

	if vx.stripLost("Gi=999,r=1;ENOENT:gone") {
		t.Fatal("unknown id reported as a lost strip")
	}
	if vx.stripLost("Gi=" + itoa(s.id) + ";OK") {
		t.Fatal("OK reported as lost")
	}
	if !vx.stripLost("Gi=" + itoa(s.id) + ",r=1;ENOENT:Animation command refers to non-existent image") {
		t.Fatal("ENOENT for the strip not reported")
	}
	if other.lost.Load() {
		t.Fatal("another strip marked lost")
	}
	cmds := renderStrip(t, vx, out, s)
	if len(cmds) != 1 || !strings.HasPrefix(cmds[0].ctrl, "a=T,") {
		t.Fatalf("lost strip not resent whole: %+v", cmds)
	}
	if cmds := renderStrip(t, vx, out, s); len(cmds) != 0 {
		t.Fatalf("resent again after recovering: %+v", cmds)
	}
}

func TestDataStripKeyframe(t *testing.T) {
	vx, out := stripTestVaxis(t, 20)
	s, _ := vx.NewDataStrip(3)
	s.SetKeyframe(time.Nanosecond)
	renderStrip(t, vx, out, s)
	cmds := renderStrip(t, vx, out, s)
	if len(cmds) != 1 || !strings.HasPrefix(cmds[0].ctrl, "a=T,") {
		t.Fatalf("keyframe not sent: %+v", cmds)
	}
	s.SetKeyframe(0)
	s.lastFull = time.Time{}
	if cmds := renderStrip(t, vx, out, s); len(cmds) != 0 {
		t.Fatalf("keyframe sent while off: %+v", cmds)
	}
}

func TestDataStripWideUploadIsChunked(t *testing.T) {
	vx, out := stripTestVaxis(t, 3000)
	s, _ := vx.NewDataStrip(3000)
	for i := range s.Pixels() {
		s.Pixels()[i] = byte(i * 7)
	}
	raw := func() string { s.Draw(0, 0); return renderPixelTest(t, vx, out) }()
	if strings.Count(raw, "\x1b_G") < 3 {
		t.Fatalf("9000 bytes went out in fewer than 3 chunks")
	}
	cmds := stripCommands(t, raw)
	if len(cmds) != 1 || !bytes.Equal(cmds[0].data, s.Pixels()) {
		t.Fatal("chunks do not reassemble into the strip")
	}
}

func TestDataStripNotDrawnIsDeletedNotFreed(t *testing.T) {
	vx, out := stripTestVaxis(t, 20)
	s, _ := vx.NewDataStrip(3)
	renderStrip(t, vx, out, s)
	got := renderPixelTest(t, vx, out)
	if !strings.Contains(got, "a=d,d=i,i="+itoa(s.id)+",p=1") {
		t.Fatalf("undrawn strip not deleted: %q", got)
	}
	s.Destroy()
	if _, ok := vx.strips[s.id]; ok {
		t.Fatal("destroyed strip still registered")
	}
	s.Destroy()
}

func TestNewDataStripRejectsBadWidths(t *testing.T) {
	vx, _ := stripTestVaxis(t, 20)
	for _, w := range []int{0, -1, 21, 0x10000} {
		if _, err := vx.NewDataStrip(w); err == nil {
			t.Errorf("width %d accepted", w)
		}
	}
	vx.winSize.XPixel = 0
	if _, err := vx.NewDataStrip(500); err != nil {
		t.Fatalf("unknown window width rejected: %v", err)
	}
}

func itoa(v uint64) string { return strconv.FormatUint(v, 10) }
