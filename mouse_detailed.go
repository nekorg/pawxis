package vaxis

import (
	"time"

	"go.rockorager.dev/vaxis/ansi"
)

// kitty's detailed mouse reports, mode 5523:
// https://sw.kovidgoyal.net/kitty/misc-protocol/#detailed-mouse-events

// DetailedMouse is posted once the terminal answers whether it has kitty's
// detailed mouse reports, when [Options].EnableDetailedMouse asked.
type DetailedMouse struct {
	Supported bool
}

// MouseButtons is a set of held buttons.
type MouseButtons uint32

// Has reports whether b is held.
func (h MouseButtons) Has(b MouseButton) bool {
	n := protoButtonNumber(b)
	return n > 0 && n <= 32 && h&(1<<(n-1)) != 0
}

// lowest is the lowest numbered held button, MouseNoButton when none is:
// what a motion report names as its button, as the legacy ones do.
func (h MouseButtons) lowest() MouseButton {
	for n := 1; n <= 32; n++ {
		if h&(1<<(n-1)) != 0 {
			return buttonFromProto(n)
		}
	}
	return MouseNoButton
}

// ScrollUnit is what a [Scroll]'s deltas count.
type ScrollUnit int

const (
	// ScrollUnitWheel is 1/120 of a wheel click.
	ScrollUnitWheel ScrollUnit = 1
	// ScrollUnitPixel is a pixel, in the same coordinates as XPixel.
	ScrollUnitPixel ScrollUnit = 2
)

// ScrollSource is the kind of device a [Scroll] came from.
type ScrollSource int

const (
	ScrollSourceUnknown ScrollSource = iota
	ScrollSourceWheel
	// ScrollSourceFinger is a finger on a touchpad or touchscreen.
	ScrollSourceFinger
	// ScrollSourceContinuous is a trackpoint, a knob and the like.
	ScrollSourceContinuous
	// ScrollSourceWheelTilt is a wheel's sideways clicks.
	ScrollSourceWheelTilt
)

// ScrollPhase is where a [Scroll] sits in a gesture.
type ScrollPhase int

const (
	// ScrollPhaseNone is a device with no gestures, a wheel click.
	ScrollPhaseNone ScrollPhase = iota
	ScrollPhaseBegan
	ScrollPhaseChanged
	ScrollPhaseEnded
	ScrollPhaseCancelled
	// ScrollPhaseMayBegin is fingers resting on a touchpad.
	ScrollPhaseMayBegin
)

// Scroll is one scroll report from kitty's detailed mouse reports. without
// them scrolling arrives as [Mouse] presses of the wheel buttons.
type Scroll struct {
	// DX and DY are the amount scrolled, in Unit. positive DY is toward the
	// end of the content, the legacy wheel down; positive DX is right.
	// natural scrolling is already applied, see Reversed.
	DX, DY int
	Unit   ScrollUnit
	// Multiplier is the terminal's own multiplier for this kind of
	// scrolling, 0 when not sent. the deltas are not scaled by it.
	Multiplier float64
	Source     ScrollSource
	Phase      ScrollPhase
	// Momentum is scrolling made up after the fingers left, slowing down.
	Momentum bool
	// Reversed says the deltas run opposite to the device's movement.
	Reversed  bool
	Row, Col  int
	XPixel    int
	YPixel    int
	Outside   bool
	Modifiers ModifierMask
	Held      MouseButtons
	Serial    uint32
	Time      time.Duration

	// cell size when it arrived, for Lines
	cellW, cellH int
}

// Lines is the scroll in rows and columns: perClick lines for each wheel
// click, a line for each cell of pixels, 0 for pixels with no cell size.
func (s Scroll) Lines(perClick float64) (dx, dy float64) {
	switch s.Unit {
	case ScrollUnitWheel:
		return float64(s.DX) / 120 * perClick, float64(s.DY) / 120 * perClick
	case ScrollUnitPixel:
		if s.cellW > 0 {
			dx = float64(s.DX) / float64(s.cellW)
		}
		if s.cellH > 0 {
			dy = float64(s.DY) / float64(s.cellH)
		}
	}
	return dx, dy
}

// detailed report types
const (
	detailedPress   = 1
	detailedRelease = 2
	detailedMotion  = 3
	detailedScroll  = 4
	detailedEnter   = 5
	detailedLeave   = 6
)

// buttonFromProto maps the protocol's numbering (1 left, 2 middle, 3 right,
// then back, forward and the rest) to vaxis's.
func buttonFromProto(n int) MouseButton {
	switch n {
	case 1:
		return MouseLeftButton
	case 2:
		return MouseMiddleButton
	case 3:
		return MouseRightButton
	}
	return MouseButton8 + MouseButton(n-4)
}

func protoButtonNumber(b MouseButton) int {
	switch b {
	case MouseLeftButton:
		return 1
	case MouseMiddleButton:
		return 2
	case MouseRightButton:
		return 3
	}
	if b >= MouseButton8 {
		return int(b-MouseButton8) + 4
	}
	return 0
}

// detailedParams walks a report a parameter at a time, sub-parameters
// included. missing ones read as zero, so a short report decodes as
// zeros instead of panicking.
type detailedParams struct {
	seq ansi.CSI
	i   int
}

func (d *detailedParams) next() []uint32 {
	g, n := d.seq.ParamGroupAt(d.i)
	d.i = n
	if len(g) == 0 {
		d.i++
		return []uint32{0}
	}
	return g
}

func (d *detailedParams) unsigned() int { return toInt(d.next()[0]) }

// signed reads magnitude:sign, where sign 1 is negative
func (d *detailedParams) signed() int {
	g := d.next()
	v := toInt(g[0])
	if len(g) > 1 && g[1] == 1 {
		return -v
	}
	return v
}

func toInt(v uint32) int {
	if uint64(v) > uint64(^uint(0)>>1) {
		return int(^uint(0) >> 1)
	}
	return int(v)
}

// parseDetailedMouse turns CSI > type:serial;x;y;px;py;buttons;mods;t;... M
// into a [Mouse] or a [Scroll]. ok is false for types it does not know,
// which the protocol says to ignore.
func parseDetailedMouse(seq ansi.CSI, ws Resize) (ev Event, ok bool) {
	d := &detailedParams{seq: seq}
	head := d.next()
	typ := int(head[0])
	var serial uint32
	if len(head) > 1 {
		serial = head[1]
	}
	x, y := d.unsigned(), d.unsigned()
	px, py := d.signed(), d.signed()
	held := MouseButtons(d.next()[0])
	var mods ModifierMask
	if m := d.unsigned(); m > 0 {
		mods = ModifierMask(m - 1)
	}
	tg := d.next()
	t := time.Duration(tg[0]) * time.Second
	if len(tg) > 1 {
		t += time.Duration(tg[1]) * time.Microsecond
	}
	outside := px < 0 || py < 0 ||
		(ws.XPixel > 0 && px >= ws.XPixel) ||
		(ws.YPixel > 0 && py >= ws.YPixel)
	m := Mouse{
		Row:       y - 1,
		Col:       x - 1,
		XPixel:    px,
		YPixel:    py,
		Outside:   outside,
		Modifiers: mods,
		Detailed:  true,
		Serial:    serial,
		Time:      t,
		Held:      held,
	}
	switch typ {
	case detailedPress, detailedRelease:
		m.EventType = EventPress
		if typ == detailedRelease {
			m.EventType = EventRelease
		}
		m.Button = buttonFromProto(d.unsigned())
		m.Count = d.unsigned()
		return m, true
	case detailedMotion:
		m.EventType = EventMotion
		m.Button = held.lowest()
		return m, true
	case detailedEnter:
		m.EventType = EventEnter
		m.Button = MouseNoButton
		return m, true
	case detailedLeave:
		// the position is the last one reported, not where the pointer is
		m.EventType = EventLeave
		m.Button = MouseNoButton
		m.Row, m.Col = -1, -1
		m.Outside = true
		return m, true
	case detailedScroll:
		s := Scroll{
			DX:        d.signed(),
			DY:        d.signed(),
			Row:       m.Row,
			Col:       m.Col,
			XPixel:    px,
			YPixel:    py,
			Outside:   outside,
			Modifiers: mods,
			Held:      held,
			Serial:    serial,
			Time:      t,
		}
		if ws.Cols > 0 && ws.Rows > 0 {
			s.cellW, s.cellH = ws.XPixel/ws.Cols, ws.YPixel/ws.Rows
		}
		ug := d.next()
		s.Unit = ScrollUnit(ug[0])
		if len(ug) > 1 {
			s.Multiplier = float64(ug[1]) / 1000
		}
		s.Source = ScrollSource(d.unsigned())
		s.Phase = ScrollPhase(d.unsigned())
		flags := d.unsigned()
		s.Momentum = flags&1 != 0
		s.Reversed = flags&2 != 0
		return s, true
	}
	return nil, false
}
