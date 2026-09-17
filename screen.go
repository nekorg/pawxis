package vaxis

type screen struct {
	buf  []packedCell
	rows int
	cols int
	// strs interns the strings its cells carry. Both screens of a [Vaxis]
	// share one, so an id from either means the same string.
	strs *strTable
}

func newScreen(strs *strTable) *screen {
	return &screen{strs: strs}
}

func (s *screen) size() (cols int, rows int) {
	return s.cols, s.rows
}

// resize resizes the stdsurface based on a SIGWINCH
func (s *screen) resize(cols int, rows int) {
	s.buf = make([]packedCell, rows*cols)
	s.rows = rows
	s.cols = cols
}

func (s *screen) index(col int, row int) int {
	return row*s.cols + col
}

// row hands out the raw packed cells. The render loop writes back through
// them, and diffing a packed cell is one 24 byte value compare with no call
// and no string deref, which is the whole point of packing them.
func (s *screen) row(row int) []packedCell {
	start := row * s.cols
	return s.buf[start : start+s.cols]
}

func (s *screen) cell(col int, row int) Cell {
	return s.strs.unpack(s.buf[s.index(col, row)])
}

func (s *screen) setCellDirect(col int, row int, text Cell) {
	s.buf[s.index(col, row)] = s.strs.pack(text)
}

// setStyleDirect restyles a cell without touching its grapheme, its width or
// the sixel bit.
func (s *screen) setStyleDirect(col int, row int, style Style) {
	p := &s.buf[s.index(col, row)]
	p.link = s.strs.linkID(style.Hyperlink, style.HyperlinkParams)
	p.fg = style.Foreground
	p.bg = style.Background
	p.ul = style.UnderlineColor
	p.attr = style.Attribute
	p.flags = p.flags&^0x0f | uint8(style.UnderlineStyle)&0x0f
}

// Set a cell at col, row
func (s *screen) setCell(col int, row int, text Cell) {
	if col < 0 || row < 0 {
		return
	}
	if col >= s.cols {
		return
	}
	if row >= s.rows {
		return
	}
	s.setCellDirect(col, row, text)
}
