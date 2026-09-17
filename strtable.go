package vaxis

// Grapheme ids. 0 is the empty string. 1..128 are the single byte strings
// 0x00..0x7f, which is arithmetic rather than a lookup and covers nearly every
// cell a bar draws. Everything else indexes graphemeList.
const (
	graphemeEmpty     uint32 = 0
	graphemeASCIIBase uint32 = 1
	graphemeDynBase   uint32 = graphemeASCIIBase + 128
)

// asciiBytes is one allocation holding 0x00..0x7f. asciiGraphemes slices it
// 128 ways; substrings share the backing array, so the whole ascii table costs
// that single allocation for the life of the process.
var asciiBytes = func() string {
	b := make([]byte, 128)
	for i := range b {
		b[i] = byte(i)
	}
	return string(b)
}()

var asciiGraphemes = func() [128]string {
	var out [128]string
	for i := range out {
		out[i] = asciiBytes[i : i+1]
	}
	return out
}()

// linkKey is a cell's OSC 8 pair. Both halves travel together, so they intern
// together and a cell carries one id for the pair.
type linkKey struct {
	url    string
	params string
}

// strTable interns the strings a screen cell carries, so the buffer can hold
// pointer free values the garbage collector never has to walk. Ids are
// canonical: equal strings always get the same id, which is what lets two
// packed cells be compared as values.
//
// It never evicts, exactly like charCache, whose key set is a superset of this
// one. A process safe with that is safe with this.
type strTable struct {
	graphemes    map[string]uint32
	graphemeList []string
	links        map[linkKey]uint32
	linkList     []linkKey
}

func newStrTable() *strTable {
	return &strTable{
		graphemes: make(map[string]uint32, 256),
		links:     make(map[linkKey]uint32, 4),
	}
}

func (t *strTable) graphemeID(s string) uint32 {
	if s == "" {
		return graphemeEmpty
	}
	if len(s) == 1 && s[0] < 0x80 {
		return graphemeASCIIBase + uint32(s[0])
	}
	return t.internGrapheme(s)
}

//go:noinline
func (t *strTable) internGrapheme(s string) uint32 {
	if id, ok := t.graphemes[s]; ok {
		return id
	}
	id := graphemeDynBase + uint32(len(t.graphemeList))
	t.graphemeList = append(t.graphemeList, s)
	t.graphemes[s] = id
	return id
}

func (t *strTable) grapheme(id uint32) string {
	switch {
	case id == graphemeEmpty:
		return ""
	case id < graphemeDynBase:
		return asciiGraphemes[id-graphemeASCIIBase]
	default:
		return t.graphemeList[id-graphemeDynBase]
	}
}

// linkID interns a hyperlink pair. Id 0 is the empty pair, so a cell with no
// link never touches the map.
func (t *strTable) linkID(url string, params string) uint32 {
	if url == "" && params == "" {
		return 0
	}
	return t.internLink(url, params)
}

//go:noinline
func (t *strTable) internLink(url string, params string) uint32 {
	k := linkKey{url: url, params: params}
	if id, ok := t.links[k]; ok {
		return id
	}
	id := uint32(len(t.linkList)) + 1
	t.linkList = append(t.linkList, k)
	t.links[k] = id
	return id
}

func (t *strTable) link(id uint32) (url string, params string) {
	if id == 0 {
		return "", ""
	}
	k := t.linkList[id-1]
	return k.url, k.params
}

// size reports how many strings have been interned, for the log line next to
// the character cache.
func (t *strTable) size() (graphemes int, links int) {
	return len(t.graphemeList), len(t.linkList)
}

// graphemeSpace is the id of " ", which the primary screen treats as blank.
const graphemeSpace = graphemeASCIIBase + uint32(' ')

// flagSixel marks a cell a sixel graphic was drawn over. The low four bits of
// flags hold the [UnderlineStyle], which tops out at 5.
const flagSixel uint8 = 1 << 4

// packedCell is a [Cell] with its strings interned: 24 bytes, comparable, and
// with no pointers for the garbage collector to walk or the compiler to guard
// with a write barrier. The zero value unpacks to the zero Cell.
type packedCell struct {
	grapheme uint32
	link     uint32
	fg       Color
	bg       Color
	ul       Color
	attr     AttributeMask
	// width is [Character.Width] clamped to 0..255. Widths are never
	// meaningfully negative and advance already treats those as no advance;
	// the protocol caps explicit widths at 7, so the ceiling is unreachable.
	width uint8
	flags uint8
}

func (t *strTable) pack(c Cell) packedCell {
	w := c.Width
	if w < 0 {
		w = 0
	}
	if w > 255 {
		w = 255
	}
	flags := uint8(c.UnderlineStyle) & 0x0f
	if c.sixel {
		flags |= flagSixel
	}
	return packedCell{
		grapheme: t.graphemeID(c.Grapheme),
		link:     t.linkID(c.Hyperlink, c.HyperlinkParams),
		fg:       c.Foreground,
		bg:       c.Background,
		ul:       c.UnderlineColor,
		attr:     c.Attribute,
		width:    uint8(w),
		flags:    flags,
	}
}

func (t *strTable) unpack(p packedCell) Cell {
	url, params := t.link(p.link)
	return Cell{
		Character: Character{
			Grapheme: t.grapheme(p.grapheme),
			Width:    int(p.width),
		},
		Style: Style{
			Hyperlink:       url,
			HyperlinkParams: params,
			Foreground:      p.fg,
			Background:      p.bg,
			UnderlineColor:  p.ul,
			UnderlineStyle:  UnderlineStyle(p.flags & 0x0f),
			Attribute:       p.attr,
		},
		sixel: p.flags&flagSixel != 0,
	}
}
