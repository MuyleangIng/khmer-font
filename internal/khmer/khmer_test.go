package khmer

import "testing"

func convert(s string) string {
	text, out := []rune(s), []rune{}
	for len(text) > 0 {
		n := Next(text)
		if Is(text[0]) {
			out = append(out, Pieces(text[:n])...)
		} else {
			out = append(out, text[:n]...)
		}
		text = text[n:]
	}
	return string(out)
}

func TestRoundTrip(t *testing.T) {
	for _, s := range []string{"ខ្មែរ ស្រុក ភ្នំពេញ ខ្ញុំ ជ្រៅ ស្ត្រី ដំណើរ ថ្ងៃ", "ls │ ១២៣។ ok", "ព្រះរាជាណាចក្រកម្ពុជា"} {
		c := convert(s)
		for _, r := range c {
			if Is(r) {
				t.Errorf("%q: %U was not converted", s, r)
			}
		}
		if Decode(c) != s {
			t.Errorf("got %q, want %q", Decode(c), s)
		}
	}
}

func TestEveryLetterDraws(t *testing.T) {
	odd := []string{"ក្ក្ក្ក្ក", "\u17d2", "\u17b6", "ស្រ្តី", "កុំ៉", "ក\u17d2"}
	for _, s := range odd {
		for _, r := range convert(s) {
			if Is(r) {
				t.Errorf("%q leaves %U unjoined", s, r)
			}
		}
	}
	// An unusual typing order still finds the ready-made group.
	if a, b := Pieces([]rune("ខុ្ញំ")), Pieces([]rune("ខ្ញុំ")); string(a) != string(b) {
		t.Errorf("typing order changed the drawing: %U and %U", a, b)
	}
}

func TestMaxColumns(t *testing.T) {
	for group, p := range pieces {
		if bound := MaxColumns(group); bound < p.cols {
			t.Errorf("%q needs %d columns, bound %d", group, p.cols, bound)
		}
	}
	for _, group := range []string{"ខុ្ញំ", "ក\u200dា", "ក្ក្ក្ក្ក", "៘៘", "ក\u17d2"} {
		if got, bound := len(Pieces([]rune(group))), MaxColumns(group); got > bound {
			t.Errorf("%q needs %d columns, bound %d", group, got, bound)
		}
	}
}

// A selection can start on a later column of a letter group: the group must not be lost.
func TestDecodeFromALaterColumn(t *testing.T) {
	const text = "សួ"
	group := Pieces([]rune(text))
	if len(group) < 2 {
		t.Fatalf("want a wide group, got %d columns", len(group))
	}
	for from := 1; from < len(group); from++ {
		cut := string(group[from:])
		if got := DecodeCopied(cut); got != text {
			t.Errorf("from column %d: got %q, want %q", from, got, text)
		}
		if got := DecodeCopied("a " + cut + " " + string(group)); got != "a "+text+" "+text {
			t.Errorf("from column %d in a line: got %q", from, got)
		}
		// A long paste arrives in parts: a group split between two must not come twice.
		var d Decoder
		if got := d.Decode(string(group[:from])) + d.Decode(cut); got != text {
			t.Errorf("split at column %d: got %q, want %q", from, got, text)
		}
	}
}
