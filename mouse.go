package vaxis

import (
	"time"

	"go.rockorager.dev/vaxis/ansi"
)

// Mouse is a mouse event
type Mouse struct {
	Button    MouseButton
	Row       int
	Col       int
	EventType EventType
	Modifiers ModifierMask
	XPixel    int
	YPixel    int
	// Outside says the pointer is off the window: a held-button drag that
	// left it, or a leave. Row and Col mean nothing then. only known with
	// SGR pixel or kitty's detailed reports, since cell reports never leave
	// the grid.
	Outside bool

	// the rest is only filled in by kitty's detailed reports, see
	// [Options].EnableDetailedMouse; Detailed says this one was.
	Detailed bool
	// Serial identifies the event to the terminal, for protocols that
	// want proof of a real click. opaque.
	Serial uint32
	// Time is on the terminal's clock, only differences mean anything
	Time time.Duration
	// Held is the buttons down after the event.
	Held MouseButtons
	// Count is the press's place in a run of clicks, 2 for a double, on
	// the press and its release. kitty counts with its click_interval.
	Count int
}

// MouseButton represents a mouse button
type MouseButton int

const (
	MouseLeftButton MouseButton = iota
	MouseMiddleButton
	MouseRightButton
	MouseNoButton

	MouseWheelUp    MouseButton = 64
	MouseWheelDown  MouseButton = 65
	MouseWheelLeft  MouseButton = 66
	MouseWheelRight MouseButton = 67

	MouseButton8  MouseButton = 128
	MouseButton9  MouseButton = 129
	MouseButton10 MouseButton = 130
	MouseButton11 MouseButton = 131
)

// MouseShape is used with OSC 22 to change the shape of the mouse cursor
type MouseShape string

const (
	MouseShapeDefault          MouseShape = "default"
	MouseShapeContextMenu      MouseShape = "context-menu"
	MouseShapeTextInput        MouseShape = "text"
	MouseShapeVerticalText     MouseShape = "vertical-text"
	MouseShapeClickable        MouseShape = "pointer"
	MouseShapeHelp             MouseShape = "help"
	MouseShapeBusyBackground   MouseShape = "progress"
	MouseShapeBusy             MouseShape = "wait"
	MouseShapeAlias            MouseShape = "alias"
	MouseShapeCopy             MouseShape = "copy"
	MouseShapeMove             MouseShape = "move"
	MouseShapeNoDrop           MouseShape = "no-drop"
	MouseShapeNotAllowed       MouseShape = "not-allowed"
	MouseShapeGrab             MouseShape = "grab"
	MouseShapeGrabbing         MouseShape = "grabbing"
	MouseShapeAllScroll        MouseShape = "all-scroll"
	MouseShapeCrosshair        MouseShape = "crosshair"
	MouseShapeResizeColumn     MouseShape = "col-resize"
	MouseShapeResizeRow        MouseShape = "row-resize"
	MouseShapeResizeNorth      MouseShape = "n-resize"
	MouseShapeResizeEast       MouseShape = "e-resize"
	MouseShapeResizeSouth      MouseShape = "s-resize"
	MouseShapeResizeWest       MouseShape = "w-resize"
	MouseShapeResizeNorthEast  MouseShape = "ne-resize"
	MouseShapeResizeNorthWest  MouseShape = "nw-resize"
	MouseShapeResizeSouthEast  MouseShape = "se-resize"
	MouseShapeResizeSouthWest  MouseShape = "sw-resize"
	MouseShapeResizeHorizontal MouseShape = "ew-resize"
	MouseShapeResizeVertical   MouseShape = "ns-resize"
	MouseShapeResizeNESW       MouseShape = "nesw-resize"
	MouseShapeResizeNWSE       MouseShape = "nwse-resize"
	MouseShapeZoomIn           MouseShape = "zoom-in"
	MouseShapeZoomOut          MouseShape = "zoom-out"
	// The thick plus sign cursor that's typically used in spread-sheet applications to select cells.
	MouseShapeCell MouseShape = "cell"
)

const (
	motion        = 0b00100000
	buttonBits    = 0b11000011
	mouseModShift = 0b00000100
	mouseModAlt   = 0b00001000
	mouseModCtrl  = 0b00010000
	mouseLeave    = 0b100000000
)

func pixelToCell(px, length, cells int) int {
	if length <= 0 {
		return 0
	}
	n := px * cells
	// floor, so a pixel left of or above the window is cell -1, not 0
	if n < 0 {
		return (n - length + 1) / length
	}
	return n / length
}

func parseMouseEvent(seq ansi.MouseSeq, ws Resize, enableSGRPixels bool) Mouse {
	code := int(seq.Button)
	if enableSGRPixels && code&mouseLeave != 0 {
		// kitty sets motion and whatever else on a leave and says to ignore
		// all of it, the position too
		return Mouse{
			Button:    MouseNoButton,
			Row:       -1,
			Col:       -1,
			EventType: EventLeave,
			XPixel:    seq.X,
			YPixel:    seq.Y,
			Outside:   true,
		}
	}

	mouse := Mouse{EventType: EventPress}
	if seq.Release {
		mouse.EventType = EventRelease
	}

	// buttons are encoded with the high two and low two bits
	mouse.Button = MouseButton(code & buttonBits)

	if code&motion != 0 {
		mouse.EventType = EventMotion
	}

	if code&mouseModShift != 0 {
		mouse.Modifiers |= ModShift
	}
	if code&mouseModAlt != 0 {
		mouse.Modifiers |= ModAlt
	}
	if code&mouseModCtrl != 0 {
		mouse.Modifiers |= ModCtrl
	}

	if enableSGRPixels {
		mouse.XPixel = seq.X
		mouse.YPixel = seq.Y
		mouse.Col = pixelToCell(mouse.XPixel, ws.XPixel, ws.Cols)
		mouse.Row = pixelToCell(mouse.YPixel, ws.YPixel, ws.Rows)
		mouse.Outside = mouse.XPixel < 0 || mouse.YPixel < 0 ||
			(ws.XPixel > 0 && mouse.XPixel >= ws.XPixel) ||
			(ws.YPixel > 0 && mouse.YPixel >= ws.YPixel)
	} else {
		mouse.Col = seq.X - 1
		mouse.Row = seq.Y - 1
	}

	return mouse
}
