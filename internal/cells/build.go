// Package cells turns any Khmer font into the terminal font "Khmer Cells", in which every
// Khmer letter group is ready-made and cut into glyphs of exactly one column.
package cells

import (
	"bytes"
	"errors"
	"math"
	"runtime"
	"sync"

	"khmer-font/internal/khmer"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/harfbuzz"
	"github.com/go-text/typesetting/language"
)

// Family is the name terminals know the font by. It never changes, so switching to
// another design needs no change in the terminal's settings.
const Family = "Khmer Cells"

const (
	cell            = 600
	ascent, descent = 928, -236 // like Menlo, so the line height stays the same
	top, bottom     = 935, -325 // letters may reach a little into the next line
	raise           = 40
	bleed           = 5   // overlap that hides the seam between two columns
	overhang        = 160 // room for ink outside the first and last column
	letterHeight    = 594 // height of a plain consonant in the design all fonts are matched to
)

// Sizes are the letter sizes a user can choose, relative to the terminal's text.
var Sizes = map[string]float64{"small": 0.80, "normal": 0.93, "large": 1.06}

// Source is an opened Khmer font.
type Source struct {
	font  *font.Font
	vars  []font.Variation
	scale float64 // font units to the common design size
	Name  string
	info  font.Description
}

// Open reads a TrueType or OpenType font and checks that it can write Khmer.
func Open(data []byte, weight int) (*Source, error) {
	faces, err := font.ParseTTC(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("this is not a TTF or OTF font")
	}
	f := faces[0]
	s := &Source{font: f.Font, info: f.Font.Describe()}
	s.Name = s.info.Family
	s.vars = []font.Variation{{Tag: ot.MustNewTag("wght"), Value: float32(weight)}}
	for r := rune(0x1780); r <= 0x17A2; r++ {
		if _, ok := f.NominalGlyph(r); !ok && r != 0x179D && r != 0x179E {
			return nil, errors.New("this font has no Khmer letters")
		}
	}
	sh := s.shaper()
	parts, _ := sh.shape("ក្ក")
	if len(parts) == 0 {
		return nil, errors.New("this font has no Khmer letters")
	}
	plain, _ := sh.shape("ក")
	b, ok := bounds(joinParts(plain))
	if !ok || b.y1 <= 0 {
		return nil, errors.New("this font has no usable letter outlines")
	}
	s.scale = letterHeight / b.y1
	return s, nil
}

type shaper struct {
	face  *font.Face
	hb    *harfbuzz.Font
	cache map[font.GID][]contour
	scale float64
}

func (s *Source) shaper() *shaper {
	face := font.NewFace(s.font)
	face.SetVariations(s.vars)
	scale := s.scale
	if scale == 0 {
		scale = 1
	}
	return &shaper{face, harfbuzz.NewFont(face), map[font.GID][]contour{}, scale}
}

func (s *shaper) outline(id font.GID) []contour {
	if o, ok := s.cache[id]; ok {
		return o
	}
	var shape []contour
	var c contour
	var at, first point
	finish := func() {
		if len(c) > 0 {
			if at != first {
				c = append(c, straight(at, first))
			}
			shape = append(shape, c)
		}
		c = nil
	}
	if o, ok := s.face.GlyphDataOutline(id); ok {
		for _, seg := range o.Segments {
			p := func(i int) point { return point{float64(seg.Args[i].X), float64(seg.Args[i].Y)} }
			switch seg.Op {
			case ot.SegmentOpMoveTo:
				finish()
				at, first = p(0), p(0)
			case ot.SegmentOpLineTo:
				if p(0) != at {
					c = append(c, straight(at, p(0)))
				}
				at = p(0)
			case ot.SegmentOpQuadTo:
				c = append(c, curve{at, p(0), p(1), false})
				at = p(1)
			case ot.SegmentOpCubeTo:
				c = append(c, cubic(at, p(0), p(1), p(2))...)
				at = p(2)
			}
		}
		finish()
	}
	s.cache[id] = shape
	return shape
}

// shape returns the glyphs of one letter group in place, and its width.
func (s *shaper) shape(text string) (parts [][]contour, width float64) {
	buf := harfbuzz.NewBuffer()
	buf.Props = harfbuzz.SegmentProperties{Language: language.NewLanguage("km"), Script: language.Khmer, Direction: harfbuzz.LeftToRight}
	runes := []rune(text)
	buf.AddRunes(runes, 0, len(runes))
	buf.Shape(s.hb, nil)
	x := 0.0
	for i, g := range buf.Info {
		p := buf.Pos[i]
		dx, dy := x+float64(p.XOffset), float64(p.YOffset)
		if o := s.outline(g.Glyph); len(o) > 0 {
			parts = append(parts, transform(o, func(q point) point { return point{(q.x + dx) * s.scale, (q.y + dy) * s.scale} }))
		}
		x += float64(p.XAdvance)
	}
	return parts, x * s.scale
}

func joinParts(parts [][]contour) (all []contour) {
	for _, p := range parts {
		all = append(all, p...)
	}
	return
}

// spread joins parts whose ink touches and returns the separate blocks from left to right.
func spread(parts [][]contour) (blocks [][]contour, boxes []box) {
	for _, p := range parts {
		b, ok := bounds(p)
		if !ok {
			continue
		}
		block := p
		for i := 0; i < len(blocks); {
			if o := boxes[i]; b.x0 < o.x1+15 && o.x0 < b.x1+15 {
				block = append(append([]contour(nil), blocks[i]...), block...)
				b = box{math.Min(b.x0, o.x0), math.Min(b.y0, o.y0), math.Max(b.x1, o.x1), math.Max(b.y1, o.y1)}
				blocks, boxes = append(blocks[:i], blocks[i+1:]...), append(boxes[:i], boxes[i+1:]...)
				i = 0
			} else {
				i++
			}
		}
		at := len(blocks)
		for at > 0 && boxes[at-1].x0 > b.x0 {
			at--
		}
		blocks = append(blocks[:at], append([][]contour{block}, blocks[at:]...)...)
		boxes = append(boxes[:at], append([]box{b}, boxes[at:]...)...)
	}
	return
}

// fit draws one letter group into a number of columns.
func (s *shaper) fit(text string, cols int, size float64) []contour {
	parts, width := s.shape(text)
	blocks, boxes := spread(parts)
	if len(blocks) == 0 {
		return nil
	}
	left, right := math.Min(0, boxes[0].x0), width
	for _, b := range boxes {
		right = math.Max(right, b.x1)
	}
	room := float64(cols * cell)
	// Wide enough to fill the columns, but never so wide that letters look stretched.
	sx := math.Min(room/(right-left), size*1.36)
	slack := (room - (right-left)*sx) / float64(len(blocks))
	low, high := 0.0, 0.0
	for _, b := range boxes {
		low, high = math.Min(low, b.y0), math.Max(high, b.y1)
	}
	up, down := size, size
	if high*up > top-raise {
		up = (top - raise) / high
	}
	if low*down < bottom-raise {
		down = (bottom - raise) / low
	}
	var out []contour
	for i, b := range blocks {
		dx := slack/2 + float64(i)*slack - left*sx
		out = append(out, transform(b, func(p point) point {
			if p.y > 0 {
				return point{p.x*sx + dx, p.y*up + raise}
			}
			return point{p.x*sx + dx, p.y*down + raise}
		})...)
	}
	return out
}

// slice cuts a drawing into one glyph per column.
func slice(shape []contour, cols int) []glyph {
	out := make([]glyph, cols)
	for col := range out {
		a, b := float64(col*cell-bleed), float64((col+1)*cell+bleed)
		if col == 0 {
			a = -overhang
		}
		if col == cols-1 {
			b = float64(cols*cell + overhang)
		}
		part := clip(clip(shape, a, true), b, false)
		out[col] = encode(transform(part, func(p point) point { return point{p.x - float64(col*cell), p.y} }))
	}
	return out
}

// Build makes one font file. size is a value of Sizes.
func Build(src *Source, bold bool, size float64, version string) []byte {
	groups := khmer.Groups()
	first := make([]int, len(groups)+1)
	for i, g := range groups {
		first[i+1] = first[i] + g.Cols
	}
	glyphs := make([]glyph, first[len(groups)])
	workers := max(1, runtime.NumCPU()-1)
	var wait sync.WaitGroup
	for w := 0; w < workers; w++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			sh := src.shaper()
			for i := w; i < len(groups); i += workers {
				copy(glyphs[first[i]:], slice(sh.fit(groups[i].Text, groups[i].Cols, size), groups[i].Cols))
			}
		}()
	}
	wait.Wait()
	codes := make([]rune, len(glyphs))
	for i := range codes {
		codes[i] = khmer.First + rune(i)
	}
	extra, extraCodes := previewGlyphs()
	glyphs, codes = append(glyphs, extra...), append(codes, extraCodes...)
	m := meta{family: Family, style: "Regular", version: version, source: src.Name, weight: 400,
		license: "Made from " + src.Name + " for use in terminals. The license of " + src.Name + " applies."}
	if bold {
		m.style, m.weight = "Bold", 700
	}
	return writeTTF(glyphs, codes, m)
}
