package vaxis

import "testing"

func TestGraphemeIDRoundTrips(t *testing.T) {
	tbl := newStrTable()
	for _, s := range []string{"", "a", " ", "\x00", "\x7f", "é", "👩‍👩‍👧", "ab"} {
		if got := tbl.grapheme(tbl.graphemeID(s)); got != s {
			t.Errorf("grapheme(graphemeID(%q)) = %q", s, got)
		}
	}
}

// Packed cells are compared as values, so two equal strings that got different
// ids would render as a change that is not one, forever.
func TestGraphemeIDIsCanonical(t *testing.T) {
	tbl := newStrTable()
	a := tbl.graphemeID("é")
	b := tbl.graphemeID(string([]byte{0xc3, 0xa9}))
	if a != b {
		t.Fatalf("equal strings got ids %d and %d", a, b)
	}
	if tbl.graphemeID("") == tbl.graphemeID("\x00") {
		t.Fatal("the empty string and NUL share an id")
	}
	if n, _ := tbl.size(); n != 1 {
		t.Fatalf("interned %d dynamic graphemes, want 1", n)
	}
}

// Single byte ascii is the common case and must never reach the map.
func TestASCIIGraphemesSkipTheMap(t *testing.T) {
	tbl := newStrTable()
	for i := 0; i < 128; i += 1 {
		s := string([]byte{byte(i)})
		if got := tbl.grapheme(tbl.graphemeID(s)); got != s {
			t.Fatalf("ascii %d round tripped to %q", i, got)
		}
	}
	if len(tbl.graphemes) != 0 {
		t.Fatalf("ascii interned %d map entries, want 0", len(tbl.graphemes))
	}
}

func TestLinkIDRoundTrips(t *testing.T) {
	tbl := newStrTable()
	if id := tbl.linkID("", ""); id != 0 {
		t.Fatalf("empty link got id %d, want 0", id)
	}
	id := tbl.linkID("https://example.com", "id=1")
	url, params := tbl.link(id)
	if url != "https://example.com" || params != "id=1" {
		t.Fatalf("link(%d) = %q, %q", id, url, params)
	}
	if again := tbl.linkID("https://example.com", "id=1"); again != id {
		t.Fatalf("same link got ids %d and %d", id, again)
	}
	if tbl.linkID("https://example.com", "") == id {
		t.Fatal("params are not part of the key")
	}
}
