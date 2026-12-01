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
			mouse, ok := parseMouseEvent(ansi.CSI{
				Intermediate:    [ansi.MaxIntermediate]rune{'<'},
				NumIntermediate: 1,
				Parameters:      [ansi.InlineCSIParams]uint32{tt.code, 1, 1},
				NumParameters:   3,
				Final:           'M',
			}, Resize{}, false)
			if !ok {
				t.Fatal("mouse parse failed")
			}
			if mouse.Button != tt.button {
				t.Fatalf("parsed button = %d, want %d", mouse.Button, tt.button)
			}
		})
	}
}

func TestParseMouseEventOutside(t *testing.T) {
	ws := Resize{Cols: 10, Rows: 5, XPixel: 100, YPixel: 50}
	tests := []struct {
		name    string
		code    uint32
		x, y    uint32
		neg     uint32
		pixels  bool
		outside bool
	}{
		{name: "inside", code: 32, x: 50, y: 25, pixels: true},
		{name: "last pixel", code: 32, x: 99, y: 49, pixels: true},
		// truncation puts this on row 0, which is why the flag exists
		{name: "just above", code: 32, x: 50, y: 5, neg: 1 << 2, pixels: true, outside: true},
		{name: "left", code: 32, x: 3, y: 25, neg: 1 << 1, pixels: true, outside: true},
		{name: "right", code: 32, x: 100, y: 25, pixels: true, outside: true},
		{name: "below", code: 32, x: 50, y: 50, pixels: true, outside: true},
		{name: "leave", code: 32 | 256, x: 50, y: 25, pixels: true, outside: true},
		{name: "cells", code: 32, x: 1, y: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mouse, ok := parseMouseEvent(ansi.CSI{
				Intermediate:    [ansi.MaxIntermediate]rune{'<'},
				NumIntermediate: 1,
				Parameters:      [ansi.InlineCSIParams]uint32{tt.code, tt.x, tt.y},
				NumParameters:   3,
				NegativeParams:  tt.neg,
				Final:           'M',
			}, ws, tt.pixels)
			if !ok {
				t.Fatal("mouse parse failed")
			}
			if mouse.Outside != tt.outside {
				t.Fatalf("outside = %v, want %v (px %d,%d)", mouse.Outside, tt.outside, mouse.XPixel, mouse.YPixel)
			}
		})
	}
}
