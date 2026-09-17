package vaxis

// NewOffscreenWindow returns a window backed by nothing but a cell buffer: no
// tty, no terminal, no rendering. Layout code that has to draw in order to be
// tested can draw into one of these and then read the cells back with
// [Window.Vx].Cell.
//
// Not a terminal. [Vaxis.Render] and anything else that writes escapes will
// not work on it.
func NewOffscreenWindow(cols int, rows int) Window {
	vx := &Vaxis{
		screenNext: newScreen(),
		screenLast: newScreen(),
		charCache:  make(map[string]int),
	}
	vx.screenNext.resize(cols, rows)
	vx.screenLast.resize(cols, rows)
	return vx.Window()
}

// Cell returns the cell staged at col,row, for reading back what a layout drew
// into an offscreen window.
func (vx *Vaxis) Cell(col int, row int) Cell {
	vx.mu.Lock()
	defer vx.mu.Unlock()
	return vx.screenNext.cell(col, row)
}
