package cells

import (
	"bytes"
	"os"
	"testing"

	"khmer-font/internal/khmer"

	"github.com/go-text/typesetting/font"
)

func TestBuild(t *testing.T) {
	data, err := os.ReadFile("testdata/KantumruyPro.ttf")
	if err != nil {
		t.Skip("no test font")
	}
	src, err := Open(data, 400)
	if err != nil {
		t.Fatal(err)
	}
	out := Build(src, false, Sizes["normal"], "test")
	f, err := font.ParseTTF(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	n := rune(khmer.First)
	for _, g := range khmer.Groups() {
		for c := 0; c < g.Cols; c++ {
			id, ok := f.NominalGlyph(n)
			if !ok || f.HorizontalAdvance(id) != cell {
				t.Fatalf("%q column %d is missing or not one column wide", g.Text, c)
			}
			n++
		}
	}
	if d := os.Getenv("KEEP"); d != "" {
		os.WriteFile(d, out, 0o644)
	}
}

func TestOpenRefusesOtherFonts(t *testing.T) {
	if _, err := Open([]byte("hello"), 400); err == nil {
		t.Error("text is not a font")
	}
}
