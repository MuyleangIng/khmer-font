// Package khmer turns Khmer text into ready-joined one-column pieces and back.
package khmer

import (
	_ "embed"
	"sort"
	"strings"
	"unicode/utf8"
)

//go:embed pieces.txt
var table string

// Table lists every letter group and its columns in the order of the pieces.
func Table() string { return table }

// First is the code point of the first piece. The fonts use the same numbering.
const First = 0x100000

const coeng = 0x17D2

type piece struct {
	first rune
	cols  int
}

var (
	pieces = map[string]piece{}
	extra  = map[rune]int{}
	origin []string // piece number -> its letter group, empty for later columns
)

func init() {
	next := rune(First)
	for _, line := range strings.Split(strings.TrimSuffix(table, "\n"), "\n") {
		i := strings.IndexByte(line, '\t')
		group, cols := line[:i], int(line[i+1]-'0')
		pieces[group] = piece{next, cols}
		// Charge any width beyond one column per rune to the first rune.
		if excess := cols - utf8.RuneCountInString(group); excess > 0 {
			r, _ := utf8.DecodeRuneInString(group)
			extra[r] = max(extra[r], excess)
		}
		origin = append(origin, group)
		for c := 1; c < cols; c++ {
			origin = append(origin, "")
		}
		next += rune(cols)
	}
}

// MaxColumns gives a conservative width for text in a Khmer run.
// Summing over individual runes also covers reordered groups, dropped
// separators and unknown groups split into shorter pieces.
func MaxColumns(text string) int {
	n := 0
	for _, r := range text {
		n += 1 + extra[r]
	}
	return n
}

// Is reports whether r is a Khmer character.
func Is(r rune) bool { return r >= 0x1780 && r <= 0x17FF || r >= 0x19E0 && r <= 0x19FF }

// IsMark reports whether r attaches to the letter before it.
func IsMark(r rune) bool { return r >= 0x17B4 && r <= 0x17D3 || r == 0x17DD }

func isBase(r rune) bool { return r >= 0x1780 && r <= 0x17B3 }

func ignorable(r rune) bool { return r >= 0x200B && r <= 0x200D || r == 0x17B4 || r == 0x17B5 }

// Next returns the length in runes of the letter group at the start of text.
func Next(text []rune) int {
	if len(text) == 0 {
		return 0
	}
	n := 1
	if !isBase(text[0]) {
		return n
	}
	for n < len(text) {
		switch r := text[n]; {
		case r == coeng && n+1 < len(text) && isBase(text[n+1]):
			n += 2
		case IsMark(r) || r == 0x200C || r == 0x200D:
			n++
		default:
			return n
		}
	}
	return n
}

// Pieces returns the private characters that draw one letter group, one per column.
func Pieces(group []rune) []rune {
	clean := make([]rune, 0, len(group))
	for _, r := range group {
		if !ignorable(r) {
			clean = append(clean, r)
		}
	}
	var out []rune
	for len(clean) > 0 {
		p, ok := pieces[string(clean)]
		n := len(clean)
		if !ok {
			p, ok = pieces[string(ordered(clean))]
		}
		for !ok && n > 1 { // unknown group: draw the longest known start, then the rest
			n--
			p, ok = pieces[string(clean[:n])]
		}
		if !ok {
			out = append(out, clean[0])
		}
		for c := 0; ok && c < p.cols; c++ {
			out = append(out, p.first+rune(c))
		}
		clean = clean[n:]
	}
	return out
}

// ordered sorts subscripts and marks into the usual spelling order.
func ordered(group []rune) []rune {
	type unit struct {
		rank int
		text []rune
	}
	var units []unit
	for i := 1; i < len(group); i++ {
		r := group[i]
		switch {
		case r == coeng && i+1 < len(group):
			rank := 1
			if group[i+1] == 0x179A { // coeng ro comes last
				rank = 2
			}
			units = append(units, unit{rank, group[i : i+2]})
			i++
		case r == 0x17C9 || r == 0x17CA:
			units = append(units, unit{3, group[i : i+1]})
		case r >= 0x17B6 && r <= 0x17C5:
			units = append(units, unit{4, group[i : i+1]})
		default:
			units = append(units, unit{5, group[i : i+1]})
		}
	}
	sort.SliceStable(units, func(a, b int) bool { return units[a].rank < units[b].rank })
	out := append(make([]rune, 0, len(group)), group[0])
	for _, u := range units {
		out = append(out, u.text...)
	}
	return out
}

// Inside reports whether text is a later column of a letter group.
func Inside(text string) bool {
	return IsPiece(text) && origin[int([]rune(text)[0])-First] == ""
}

// IsPiece reports whether text is one ready-made piece.
func IsPiece(text string) bool {
	if len(text) != 4 || text[0] != 0xF4 {
		return false
	}
	i := int([]rune(text)[0]) - First
	return i >= 0 && i < len(origin)
}

// Decode turns pieces back into normal Khmer and leaves other text alone. A later column of a
// wide group gives nothing. For text that a user copied or pasted, use DecodeCopied.
func Decode(s string) string {
	var b strings.Builder
	for _, r := range s {
		if i := int(r) - First; i >= 0 && i < len(origin) {
			b.WriteString(origin[i])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// DecodeCopied is Decode for copied text. A mouse selection can start on a later column of a
// wide group, and the group must not get lost.
func DecodeCopied(s string) string { return new(Decoder).Decode(s) }

// Decoder is DecodeCopied for text that arrives in parts, such as a long paste.
type Decoder struct{ next int } // 1 + the number of the previous piece, or 0

// Decode decodes the next part.
func (d *Decoder) Decode(s string) string {
	var b strings.Builder
	for _, r := range s {
		i := int(r) - First
		if i < 0 || i >= len(origin) {
			d.next = 0
			b.WriteRune(r)
			continue
		}
		start := i
		for origin[start] == "" {
			start--
		}
		if start == i || d.next != i {
			b.WriteString(origin[start])
		}
		d.next = i + 1
	}
	return b.String()
}

// Group is one letter group and the columns it takes.
type Group struct {
	Text string
	Cols int
}

// Groups lists every ready-made group in the order of their code points.
func Groups() []Group {
	var list []Group
	for _, text := range origin {
		if text != "" {
			list = append(list, Group{text, pieces[text].cols})
		}
	}
	return list
}
