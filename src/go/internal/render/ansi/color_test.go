package ansi

import "testing"

// The stacked-segment palette: eight slots (the basic four, then the
// 256-color orange, violet, white and pink); past the table a segment is
// uncolored and its header is plain Bold. Color off returns the input.
func TestPaletteSlots(t *testing.T) {
	on := Colors{Enabled: true}
	cases := []struct {
		slot         int
		segment, hdr string
	}{
		{0, "\x1b[32mx\x1b[0m", "\x1b[1;32mx\x1b[0m"},
		{1, "\x1b[35mx\x1b[0m", "\x1b[1;35mx\x1b[0m"},
		{2, "\x1b[34mx\x1b[0m", "\x1b[1;34mx\x1b[0m"},
		{3, "\x1b[36mx\x1b[0m", "\x1b[1;36mx\x1b[0m"},
		{4, "\x1b[38;5;208mx\x1b[0m", "\x1b[1;38;5;208mx\x1b[0m"},
		{5, "\x1b[38;5;141mx\x1b[0m", "\x1b[1;38;5;141mx\x1b[0m"},
		{6, "\x1b[37mx\x1b[0m", "\x1b[1;37mx\x1b[0m"},
		{7, "\x1b[38;5;211mx\x1b[0m", "\x1b[1;38;5;211mx\x1b[0m"},
		{8, "x", "\x1b[1mx\x1b[0m"},
		{-1, "x", "\x1b[1mx\x1b[0m"},
	}
	for _, c := range cases {
		if got := on.palette(c.slot)("x"); got != c.segment {
			t.Errorf("palette(%d) = %q, want %q", c.slot, got, c.segment)
		}
		if got := on.paletteHeader(c.slot)("x"); got != c.hdr {
			t.Errorf("paletteHeader(%d) = %q, want %q", c.slot, got, c.hdr)
		}
		off := Colors{}
		if got := off.palette(c.slot)("x"); got != "x" {
			t.Errorf("palette(%d) with color off = %q, want %q", c.slot, got, "x")
		}
		if got := off.paletteHeader(c.slot)("x"); got != "x" {
			t.Errorf("paletteHeader(%d) with color off = %q, want %q", c.slot, got, "x")
		}
	}
}
