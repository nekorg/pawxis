package vaxis

import "testing"

func BenchmarkWindowFill(b *testing.B) {
	win := NewOffscreenWindow(120, 40)
	pane := win.New(0, 0, 34, 40)
	cell := Cell{Character: Character{Grapheme: " ", Width: 1}, Style: Style{Background: IndexColor(4)}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pane.Fill(cell)
	}
}

func BenchmarkWindowFillNested(b *testing.B) {
	win := NewOffscreenWindow(120, 40)
	row := win.New(0, 0, 34, 40).New(0, 2, 34, 2)
	cell := Cell{Character: Character{Grapheme: " ", Width: 1}, Style: Style{Background: IndexColor(4)}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row.Fill(cell)
	}
}

func TestFillStaysInsideEveryAncestor(t *testing.T) {
	win := NewOffscreenWindow(20, 6)
	pane := win.New(2, 1, 6, 3)
	// Asks for more than the pane holds; New clamps it, and Fill must not
	// write a cell past what came back.
	pane.New(1, 1, 99, 99).Fill(Cell{Character: Character{Grapheme: "x", Width: 1}})

	for row := 0; row < 6; row++ {
		for col := 0; col < 20; col++ {
			want := ""
			if col >= 3 && col < 8 && row >= 2 && row < 4 {
				want = "x"
			}
			if got := win.Vx.Cell(col, row).Grapheme; got != want {
				t.Fatalf("cell %d,%d = %q, want %q", col, row, got, want)
			}
		}
	}
}

func TestFillOffScreenWritesNothing(t *testing.T) {
	win := NewOffscreenWindow(10, 4)
	win.New(20, 20, 4, 4).Fill(Cell{Character: Character{Grapheme: "x", Width: 1}})
	for row := 0; row < 4; row++ {
		for col := 0; col < 10; col++ {
			if got := win.Vx.Cell(col, row).Grapheme; got != "" {
				t.Fatalf("cell %d,%d = %q, want empty", col, row, got)
			}
		}
	}
}
