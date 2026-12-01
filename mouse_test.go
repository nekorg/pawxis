package vaxis

import (
	"testing"

	"go.rockorager.dev/vaxis/ansi"
)

func TestParseMouseEventHorizontalWheelButtons(t *testing.T) {
	tests := []struct {
		name   string
		button MouseButton
		code   uint32
	}{
		{name: "left", button: MouseWheelLeft, code: 66},
		{name: "right", button: MouseWheelRight, code: 67},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mouse := parseMouseEvent(ansi.MouseSeq{Button: tt.code, X: 1, Y: 1}, Resize{}, false)
			if mouse.Button != tt.button {
				t.Fatalf("parsed button = %d, want %d", mouse.Button, tt.button)
			}
		})
	}
}

func TestParseMouseEventOutside(t *testing.T) {
	ws := Resize{Cols: 10, Rows: 5, XPixel: 100, YPixel: 50}
	tests := []struct {
		name     string
		code     uint32
		x, y     int
		pixels   bool
		outside  bool
		col, row int
	}{
		{name: "inside", code: 32, x: 50, y: 25, pixels: true, col: 5, row: 2},
		{name: "last pixel", code: 32, x: 99, y: 49, pixels: true, col: 9, row: 4},
		// floored, not truncated onto row 0
		{name: "just above", code: 32, x: 50, y: -5, pixels: true, outside: true, col: 5, row: -1},
		{name: "left", code: 32, x: -3, y: 25, pixels: true, outside: true, col: -1, row: 2},
		{name: "a cell left", code: 32, x: -10, y: 25, pixels: true, outside: true, col: -1, row: 2},
		{name: "two cells left", code: 32, x: -11, y: 25, pixels: true, outside: true, col: -2, row: 2},
		{name: "right", code: 32, x: 100, y: 25, pixels: true, outside: true, col: 10, row: 2},
		{name: "below", code: 32, x: 50, y: 50, pixels: true, outside: true, col: 5, row: 5},
		{name: "leave", code: 32 | 256, x: 50, y: 25, pixels: true, outside: true, col: -1, row: -1},
		{name: "cells", code: 32, x: 1, y: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mouse := parseMouseEvent(ansi.MouseSeq{Button: tt.code, X: tt.x, Y: tt.y}, ws, tt.pixels)
			if mouse.Outside != tt.outside {
				t.Fatalf("outside = %v, want %v (px %d,%d)", mouse.Outside, tt.outside, mouse.XPixel, mouse.YPixel)
			}
			if mouse.Col != tt.col || mouse.Row != tt.row {
				t.Fatalf("cell = %d,%d, want %d,%d", mouse.Col, mouse.Row, tt.col, tt.row)
			}
		})
	}
}

func TestParseMouseEventLeaveIgnoresTheRest(t *testing.T) {
	ws := Resize{Cols: 10, Rows: 5, XPixel: 100, YPixel: 50}
	// leave, motion, ctrl and shift, with button bits that read as right
	mouse := parseMouseEvent(ansi.MouseSeq{Button: 256 | 32 | 16 | 4 | 2, X: 50, Y: 25}, ws, true)
	if mouse.EventType != EventLeave || mouse.Button != MouseNoButton || mouse.Modifiers != 0 {
		t.Fatalf("leave = %+v, want EventLeave with no button and no modifiers", mouse)
	}
}
