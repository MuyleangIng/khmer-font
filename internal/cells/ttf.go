package cells

import (
	"bytes"
	"encoding/binary"
	"math"
	"sort"
	"unicode/utf16"
)

// glyph is one finished outline in TrueType form.
type glyph struct {
	Data     []byte
	XMin     int16
	Box      [4]int16
	Points   int
	Contours int
	Drawn    bool
}

func be(vs ...any) []byte {
	var b bytes.Buffer
	for _, v := range vs {
		binary.Write(&b, binary.BigEndian, v)
	}
	return b.Bytes()
}

// encode writes a shape as a simple TrueType glyph.
func encode(shape []contour) glyph {
	type pt struct {
		x, y int16
		on   bool
	}
	round := func(p point, on bool) pt { return pt{int16(math.Round(p.x)), int16(math.Round(p.y)), on} }
	var pts []pt
	var ends []uint16
	for _, c := range shape {
		start := len(pts)
		for _, s := range c {
			p := round(s.a, true)
			if len(pts) == start || pts[len(pts)-1] != p {
				pts = append(pts, p)
			}
			if !s.line {
				pts = append(pts, round(s.c, false))
			}
		}
		if len(pts)-start > 1 && pts[len(pts)-1] == pts[start] {
			pts = pts[:len(pts)-1]
		}
		if len(pts)-start < 3 {
			pts = pts[:start]
			continue
		}
		ends = append(ends, uint16(len(pts)-1))
	}
	if len(pts) == 0 {
		return glyph{}
	}
	g := glyph{Points: len(pts), Contours: len(ends), Drawn: true}
	g.Box = [4]int16{math.MaxInt16, math.MaxInt16, math.MinInt16, math.MinInt16}
	var flags, xs, ys []byte
	var px, py int16
	delta := func(d int16, short, same byte, out *[]byte) byte {
		switch {
		case d == 0:
			return same
		case d > -256 && d < 256:
			if d > 0 {
				*out = append(*out, byte(d))
				return short | same
			}
			*out = append(*out, byte(-d))
			return short
		}
		*out = append(*out, byte(uint16(d)>>8), byte(d))
		return 0
	}
	for i, p := range pts {
		g.Box = [4]int16{min(g.Box[0], p.x), min(g.Box[1], p.y), max(g.Box[2], p.x), max(g.Box[3], p.y)}
		var f byte
		if p.on {
			f = 1
		}
		if i == 0 {
			f |= 0x40 // outlines may overlap
		}
		f |= delta(p.x-px, 2, 0x10, &xs)
		f |= delta(p.y-py, 4, 0x20, &ys)
		px, py = p.x, p.y
		flags = append(flags, f)
	}
	g.XMin = g.Box[0]
	g.Data = append(be(int16(len(ends)), g.Box, ends, uint16(0)), flags...)
	g.Data = append(append(g.Data, xs...), ys...)
	for len(g.Data)%4 != 0 {
		g.Data = append(g.Data, 0)
	}
	return g
}

type meta struct {
	family, style, version, source, copyright, license string
	weight                                             int
}

// writeTTF makes the font file. codes[i] is the character of glyphs[i+2], in rising
// order; glyph 0 is .notdef and glyph 1 is the space.
func writeTTF(glyphs []glyph, codes []rune, m meta) []byte {
	all := append([]glyph{{}, {}}, glyphs...)
	var glyf bytes.Buffer
	loca := make([]uint32, 0, len(all)+1)
	hmtx := make([]byte, 0, len(all)*4)
	var maxPoints, maxContours int
	fontBox := [4]int16{}
	for _, g := range all {
		loca = append(loca, uint32(glyf.Len()))
		glyf.Write(g.Data)
		hmtx = append(hmtx, be(uint16(cell), g.XMin)...)
		maxPoints, maxContours = max(maxPoints, g.Points), max(maxContours, g.Contours)
		if g.Drawn {
			fontBox = [4]int16{min(fontBox[0], g.Box[0]), min(fontBox[1], g.Box[1]), max(fontBox[2], g.Box[2]), max(fontBox[3], g.Box[3])}
		}
	}
	loca = append(loca, uint32(glyf.Len()))

	groups := [][3]uint32{{32, 32, 1}}
	for i, c := range codes {
		last := &groups[len(groups)-1]
		if id := uint32(i + 2); uint32(c) == last[1]+1 && id == last[2]+last[1]-last[0]+1 {
			last[1]++
		} else {
			groups = append(groups, [3]uint32{uint32(c), uint32(c), id})
		}
	}
	full := be(uint16(12), uint16(0), uint32(16+12*len(groups)), uint32(0), uint32(len(groups)), groups)
	basic := be(uint16(4), uint16(32), uint16(0), uint16(4), uint16(4), uint16(1), uint16(0),
		uint16(32), uint16(0xFFFF), uint16(0), uint16(32), uint16(0xFFFF), int16(1-32), int16(1), uint16(0), uint16(0))
	const head0 = 4 + 3*8
	cmap := be(uint16(0), uint16(3),
		uint16(0), uint16(4), uint32(head0+len(basic)),
		uint16(3), uint16(1), uint32(head0),
		uint16(3), uint16(10), uint32(head0+len(basic)))
	cmap = append(append(cmap, basic...), full...)

	bold := m.style == "Bold"
	mac, selection := uint16(0), uint16(0x40)
	if bold {
		mac, selection = 1, 0x20
	}
	os2 := be(uint16(4), int16(cell), uint16(m.weight), uint16(5), uint16(0),
		[10]int16{650, 600, 0, 75, 650, 600, 0, 350, 50, 300}, int16(0),
		[10]byte{2, 0, 5, 9, 0, 0, 0, 0, 0, 0}, [4]uint32{0, 1 << 28, 0, 0}, []byte("KHMR"),
		selection, uint16(32), uint16(0xFFFF), int16(ascent), int16(descent), int16(0), uint16(ascent), uint16(-descent),
		[2]uint32{1, 0}, int16(547), int16(729), uint16(0), uint16(32), uint16(1))
	tables := map[string][]byte{
		"OS/2": os2, "cmap": cmap, "glyf": glyf.Bytes(), "hmtx": hmtx, "loca": be(loca), "name": nameTable(m),
		"head": be(uint32(0x10000), uint32(0x10000), uint32(0), uint32(0x5F0F3CF5), uint16(3), uint16(1000),
			int64(3818448000), int64(3818448000), fontBox, mac, uint16(8), int16(2), int16(1), int16(0)),
		"hhea": be(uint32(0x10000), int16(ascent), int16(descent), int16(0), uint16(cell), fontBox[0], fontBox[0], fontBox[2],
			int16(1), int16(0), int16(0), [4]int16{}, int16(0), uint16(len(all))),
		"maxp": be(uint32(0x10000), uint16(len(all)), uint16(maxPoints), uint16(maxContours), uint16(0), uint16(0), uint16(2), [8]uint16{}),
		"post": be(uint32(0x30000), uint32(0), int16(-100), int16(50), uint32(1), [4]uint32{}),
	}
	return assemble(tables)
}

func nameTable(m meta) []byte {
	names := map[uint16]string{0: m.copyright, 1: m.family, 2: m.style, 3: m.family + " " + m.style + " " + m.version + " " + m.source,
		4: m.family + " " + m.style, 5: "Version " + m.version, 6: "KhmerCells-" + m.style, 10: "Terminal pieces made from " + m.source, 13: m.license}
	var ids []int
	for id, s := range names {
		if s != "" {
			ids = append(ids, int(id))
		}
	}
	sort.Ints(ids)
	var records, text []byte
	for _, id := range ids {
		s := be(utf16.Encode([]rune(names[uint16(id)])))
		records = append(records, be(uint16(3), uint16(1), uint16(0x409), uint16(id), uint16(len(s)), uint16(len(text)))...)
		text = append(text, s...)
	}
	return append(append(be(uint16(0), uint16(len(ids)), uint16(6+len(records))), records...), text...)
}

func assemble(tables map[string][]byte) []byte {
	var tags []string
	for t := range tables {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	n := len(tags)
	power := int(math.Log2(float64(n)))
	out := be(uint32(0x10000), uint16(n), uint16(16<<power), uint16(power), uint16(n*16-16<<power))
	sum := func(b []byte) (s uint32) {
		for i := 0; i < len(b); i += 4 {
			var word [4]byte
			copy(word[:], b[i:])
			s += binary.BigEndian.Uint32(word[:])
		}
		return
	}
	at, headAt := 12+16*n, 0
	var body []byte
	for _, t := range tags {
		b := tables[t]
		out = append(append(out, t...), be(sum(b), uint32(at+len(body)), uint32(len(b)))...)
		if t == "head" {
			headAt = at + len(body)
		}
		body = append(body, b...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	out = append(out, body...)
	binary.BigEndian.PutUint32(out[headAt+8:], 0xB1B0AFBA-sum(out))
	return out
}
