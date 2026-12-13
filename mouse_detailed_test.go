package vaxis

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"go.rockorager.dev/vaxis/ansi"
)

func parseDetailed(t *testing.T, body string, ws Resize) (Event, bool) {
	t.Helper()
	p := ansi.NewParser(strings.NewReader("\x1b[>" + body + "M"))
	seq := <-p.Next()
	csi, ok := seq.(ansi.CSI)
	if !ok {
		t.Fatalf("parsed %T, want CSI", seq)
	}
	if string(csi.Intermediates()) != ">" || csi.Final != 'M' {
		t.Fatalf("intermediate %q final %q", string(csi.Intermediates()), csi.Final)
	}
	return parseDetailedMouse(csi, ws)
}

// the examples from kitty's spec, cells 10x20 px
func TestParseDetailedMouseSpecExamples(t *testing.T) {
	ws := Resize{Cols: 20, Rows: 10, XPixel: 200, YPixel: 200}
	mouse := []struct {
		body string
		want Mouse
	}{
		{"1:101;10;5;95;83;1;1;4:16000;1;1", Mouse{EventType: EventPress, Button: MouseLeftButton, Col: 9, Row: 4, XPixel: 95, YPixel: 83, Serial: 101, Held: 1, Count: 1, Time: 4*time.Second + 16*time.Millisecond}},
		{"3:102;11;5;104;83;1;1;4:24000", Mouse{EventType: EventMotion, Button: MouseLeftButton, Col: 10, Row: 4, XPixel: 104, YPixel: 83, Serial: 102, Held: 1, Time: 4*time.Second + 24*time.Millisecond}},
		{"3:103;1;5;30:1;83;1;1;4:40000", Mouse{EventType: EventMotion, Button: MouseLeftButton, Col: 0, Row: 4, XPixel: -30, YPixel: 83, Outside: true, Serial: 103, Held: 1, Time: 4*time.Second + 40*time.Millisecond}},
		{"2:104;1;5;30:1;83;0;1;4:52000;1;1", Mouse{EventType: EventRelease, Button: MouseLeftButton, Col: 0, Row: 4, XPixel: -30, YPixel: 83, Outside: true, Serial: 104, Count: 1, Time: 4*time.Second + 52*time.Millisecond}},
		{"6:105;1;5;30:1;83;0;1;4:52000", Mouse{EventType: EventLeave, Button: MouseNoButton, Col: -1, Row: -1, XPixel: -30, YPixel: 83, Outside: true, Serial: 105, Time: 4*time.Second + 52*time.Millisecond}},
		{"5:106;1;5;2:1;83;0;1;5:300000", Mouse{EventType: EventEnter, Button: MouseNoButton, Col: 0, Row: 4, XPixel: -2, YPixel: 83, Outside: true, Serial: 106, Time: 5*time.Second + 300*time.Millisecond}},
		{"1:109;10;5;95;83;4;5;7:350000;3;2", Mouse{EventType: EventPress, Button: MouseRightButton, Col: 9, Row: 4, XPixel: 95, YPixel: 83, Modifiers: ModCtrl, Serial: 109, Held: 4, Count: 2, Time: 7*time.Second + 350*time.Millisecond}},
		// unknown trailing parameters and sub-parameters are ignored
		{"1:7;10;5;95;83;1;1;4:16000:9;1;1;42;43:1", Mouse{EventType: EventPress, Button: MouseLeftButton, Col: 9, Row: 4, XPixel: 95, YPixel: 83, Serial: 7, Held: 1, Count: 1, Time: 4*time.Second + 16*time.Millisecond}},
		// back button, held as bit 4
		{"1:8;10;5;95;83;8;1;4:0;4;1", Mouse{EventType: EventPress, Button: MouseButton8, Col: 9, Row: 4, XPixel: 95, YPixel: 83, Serial: 8, Held: 8, Count: 1, Time: 4 * time.Second}},
	}
	for _, tt := range mouse {
		t.Run(tt.body, func(t *testing.T) {
			ev, ok := parseDetailed(t, tt.body, ws)
			if !ok {
				t.Fatal("not decoded")
			}
			got, isMouse := ev.(Mouse)
			if !isMouse {
				t.Fatalf("got %T", ev)
			}
			tt.want.Detailed = true
			if got != tt.want {
				t.Fatalf("\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}

	scroll := []struct {
		body string
		want Scroll
	}{
		{"4:111;10;5;95;83;0;1;9:520000;0;120;1:5000;1;0;0", Scroll{DY: 120, Unit: ScrollUnitWheel, Multiplier: 5, Source: ScrollSourceWheel, Phase: ScrollPhaseNone, Serial: 111, Time: 9*time.Second + 520*time.Millisecond}},
		{"4:112;10;5;95;83;0;1;9:830000;0;30:1;1:5000;1;0;0", Scroll{DY: -30, Unit: ScrollUnitWheel, Multiplier: 5, Source: ScrollSourceWheel, Serial: 112, Time: 9*time.Second + 830*time.Millisecond}},
		{"4:113;10;5;95;83;0;1;12:0;0;0;2:1000;2;1;0", Scroll{Unit: ScrollUnitPixel, Multiplier: 1, Source: ScrollSourceFinger, Phase: ScrollPhaseBegan, Serial: 113, Time: 12 * time.Second}},
		{"4:114;10;5;95;83;0;1;12:8000;0;42:1;2:1000;2;2;0", Scroll{DY: -42, Unit: ScrollUnitPixel, Multiplier: 1, Source: ScrollSourceFinger, Phase: ScrollPhaseChanged, Serial: 114, Time: 12*time.Second + 8*time.Millisecond}},
		{"4:115;10;5;95;83;0;1;12:16000;0;0;2:1000;2;3;0", Scroll{Unit: ScrollUnitPixel, Multiplier: 1, Source: ScrollSourceFinger, Phase: ScrollPhaseEnded, Serial: 115, Time: 12*time.Second + 16*time.Millisecond}},
		{"4:116;10;5;95;83;0;1;12:17000;0;35:1;2:1000;2;1;1", Scroll{DY: -35, Unit: ScrollUnitPixel, Multiplier: 1, Source: ScrollSourceFinger, Phase: ScrollPhaseBegan, Momentum: true, Serial: 116, Time: 12*time.Second + 17*time.Millisecond}},
		// no multiplier sub-parameter, natural scrolling, shift held
		{"4:117;10;5;95;83;0;2;1:0;7:1;0;2;2;2;2", Scroll{DX: -7, Unit: ScrollUnitPixel, Source: ScrollSourceFinger, Phase: ScrollPhaseChanged, Reversed: true, Modifiers: ModShift, Serial: 117, Time: time.Second}},
	}
	for _, tt := range scroll {
		t.Run(tt.body, func(t *testing.T) {
			ev, ok := parseDetailed(t, tt.body, ws)
			if !ok {
				t.Fatal("not decoded")
			}
			got, isScroll := ev.(Scroll)
			if !isScroll {
				t.Fatalf("got %T", ev)
			}
			tt.want.Col, tt.want.Row, tt.want.XPixel, tt.want.YPixel = 9, 4, 95, 83
			tt.want.cellW, tt.want.cellH = 10, 20
			if got != tt.want {
				t.Fatalf("\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestParseDetailedMouseUnknownType(t *testing.T) {
	if ev, ok := parseDetailed(t, "9:1;1;1;0;0;0;1;0:0", Resize{}); ok {
		t.Fatalf("decoded unknown type as %#v", ev)
	}
	// truncated: reads as zeros, no panic
	if _, ok := parseDetailed(t, "1:1", Resize{}); !ok {
		t.Fatal("truncated press not decoded")
	}
}

func TestDetailedMouseQueryAnswer(t *testing.T) {
	p := ansi.NewParser(strings.NewReader("\x1b[?5523;2$y"))
	csi, ok := (<-p.Next()).(ansi.CSI)
	if !ok || csi.Param(0) != mouseDetailed || csi.Param(1) != 2 {
		t.Fatalf("got %#v", csi)
	}
}

func TestMouseButtonsHas(t *testing.T) {
	h := MouseButtons(1 | 4 | 8)
	for _, b := range []MouseButton{MouseLeftButton, MouseRightButton, MouseButton8} {
		if !h.Has(b) {
			t.Errorf("missing %d", b)
		}
	}
	if h.Has(MouseMiddleButton) || h.Has(MouseWheelUp) {
		t.Error("extra buttons")
	}
}

func TestDetailedMouseAskedThenEnabled(t *testing.T) {
	for _, tt := range []struct {
		answer string
		on     bool
	}{{"2", true}, {"1", true}, {"0", false}} {
		t.Run(tt.answer, func(t *testing.T) {
			var out bytes.Buffer
			vx := &Vaxis{queue: make(chan Event, 4), detailedMouse: true}
			vx.tw = &writer{buf: bytes.NewBuffer(nil), terminal: &terminalWriter{w: &out}, vx: vx}
			vx.assumeKitty(Options{})
			out.Reset()

			vx.enableModes()
			if !strings.Contains(out.String(), "\x1b[?5523$p") || strings.Contains(out.String(), "\x1b[?5523h") {
				t.Fatalf("enable wrote %q, want the query and no decset", out.String())
			}
			out.Reset()

			p := ansi.NewParser(strings.NewReader("\x1b[?5523;" + tt.answer + "$y"))
			vx.handleSequence(<-p.Next())
			if got := strings.Contains(out.String(), "\x1b[?5523h"); got != tt.on {
				t.Fatalf("after answer %s wrote %q", tt.answer, out.String())
			}
			if ev := <-vx.queue; ev != (DetailedMouse{Supported: tt.on}) {
				t.Fatalf("posted %#v", ev)
			}

			// a resume re-enables without asking again
			out.Reset()
			vx.enableModes()
			if got := strings.Contains(out.String(), "\x1b[?5523h"); got != tt.on {
				t.Fatalf("re-enable wrote %q", out.String())
			}
			out.Reset()
			vx.disableModes()
			if got := strings.Contains(out.String(), "\x1b[?5523l"); got != tt.on {
				t.Fatalf("disable wrote %q", out.String())
			}
		})
	}
}

func TestScrollLines(t *testing.T) {
	ws := Resize{Cols: 20, Rows: 10, XPixel: 200, YPixel: 200}
	ev, _ := parseDetailed(t, "4:1;1;1;0;0;0;1;0:0;5;30:1;2;2;2;0", ws)
	if dx, dy := ev.(Scroll).Lines(3); dx != 0.5 || dy != -1.5 {
		t.Fatalf("pixels: %v %v", dx, dy)
	}
	ev, _ = parseDetailed(t, "4:1;1;1;0;0;0;1;0:0;0;60;1;1;0;0", ws)
	if dx, dy := ev.(Scroll).Lines(3); dx != 0 || dy != 1.5 {
		t.Fatalf("wheel: %v %v", dx, dy)
	}
}
