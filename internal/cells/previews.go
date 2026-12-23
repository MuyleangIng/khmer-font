package cells

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/gob"
	"strings"
	"unicode"

	"khmer-font/internal/khmer"
)

// PreviewText is the sample every font is shown with.
const PreviewText = "ខ្មែរ ស្ត្រី ភ្នំពេញ"

// Every built font also holds this sample in other designs, so menus can show them.
const firstPreview, previewRoom = 0x10F000, 32

//go:embed previews.bin
var previewData []byte

type previewSet struct {
	Names  []string
	Glyphs [][]glyph
}

func previews() (set previewSet) {
	if z, err := gzip.NewReader(bytes.NewReader(previewData)); err == nil {
		gob.NewDecoder(z).Decode(&set)
	}
	return
}

// Names lists the fonts and sizes that have a preview.
func Names() []string { return previews().Names }

// Preview returns the characters that show the sample in one design, or "".
func Preview(name string) string {
	set := previews()
	for i, n := range set.Names {
		if strings.EqualFold(n, name) {
			var b strings.Builder
			for c := range set.Glyphs[i] {
				b.WriteRune(firstPreview + rune(i*previewRoom+c))
			}
			return b.String()
		}
	}
	return ""
}

func previewGlyphs() (glyphs []glyph, codes []rune) {
	for i, list := range previews().Glyphs {
		for c, g := range list {
			glyphs, codes = append(glyphs, g), append(codes, firstPreview+rune(i*previewRoom+c))
		}
	}
	return
}

// Previews collects samples for the preview file.
type Previews struct{ set previewSet }

func (p *Previews) Add(name string, src *Source, size float64) {
	sh, out, text := src.shaper(), []glyph{}, []rune(PreviewText)
	for len(text) > 0 {
		n := khmer.Next(text)
		if unicode.IsSpace(text[0]) {
			out = append(out, glyph{})
		} else {
			cols := len(khmer.Pieces(text[:n]))
			out = append(out, slice(sh.fit(string(text[:n]), cols, size), cols)...)
		}
		text = text[n:]
	}
	p.set.Names, p.set.Glyphs = append(p.set.Names, name), append(p.set.Glyphs, out[:min(len(out), previewRoom)])
}

func (p *Previews) Bytes() []byte {
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	gob.NewEncoder(z).Encode(p.set)
	z.Close()
	return b.Bytes()
}
