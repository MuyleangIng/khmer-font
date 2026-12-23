// Package screen keeps the screen a program believes it draws on, and draws it on the
// real terminal with Khmer replaced by ready-joined pieces.
package screen

import (
	"bytes"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"khmer-font/internal/khmer"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
)

// Cell is one column. A wide character is followed by a cell with width 0.
type Cell struct {
	text  string // empty means blank
	width uint8
	style Style
}

func blank(s Style) Cell { return Cell{width: 1, style: Style{bg: s.bg}} }

type saved struct {
	x, y   int
	style  Style
	origin bool
	g      [2]bool
	shift  int
}

// room remembers spaces that were just printed. Neovim 0.13 counts a letter group with a
// vowel sign that takes space, such as ខ្មែ, as two columns. Terminals disagree about that,
// so it prints two spaces, goes back, prints the group and sets the cursor again. It leaves
// this out when a group stands at the end of a block of data, so one clear case has to tell
// us how the program counts.
type room struct{ end, y, n int }

type grid struct {
	rows        [][]Cell
	joined      []bool // the row continues the one above it
	x, y        int
	pending     bool // the next character wraps first
	top, bottom int
	save        saved
}

// Screen is both sides: the program's grid and what the terminal shows now.
type Screen struct {
	cols, height int
	main, alt    grid
	*grid
	style          Style
	graphics       [2]bool // line drawing character set for G0 and G1
	shift          int
	wrap, originOn bool
	insert, lnm    bool
	cursorOn       bool
	editing        bool // a line editor is active (bracketed paste)
	prompted       bool // it has just started
	clusters       bool // the program counts whole letter groups (mode 2027), as Neovim does
	tabs           []bool
	last           string // last printed character, for REP
	printing       bool   // the byte before was printed text, not a command
	room           room   // the spaces just printed, see room
	roomy          bool   // the group being printed has room for two columns
	double         bool   // the program counts two columns for groups with a vowel beside them
	unsure         bool   // it looks so, but the cursor must be set next
	outside        bool   // clusters as it was outside the alternate screen
	parser

	out      bytes.Buffer       // bytes for the terminal
	Reply    func(string)       // answers to the program
	origins  []drawn            // where each terminal row came from
	shown    [][]Cell           // what the terminal shows
	laid     map[*Cell]*laidRow // rows laid out for the last picture
	sx, sy   int                // terminal cursor, -1 if unknown
	sstyle   Style
	sVisible bool

	widths string // which Khmer signs take a column: "mac" none, "linux" vowels, "windows" all
}

// New makes a screen. widths is "mac", "linux", "windows" or "" for this computer's rule.
func New(cols, rows int, widths string) *Screen {
	if widths == "" {
		widths = "linux"
		if runtime.GOOS == "darwin" {
			widths = "mac"
		}
	}
	s := &Screen{cols: cols, height: rows, wrap: true, cursorOn: true, sVisible: true, sx: -1, sy: -1, widths: widths}
	s.Reply = func(string) {}
	s.main, s.alt = newGrid(cols, rows), newGrid(cols, rows)
	s.grid = &s.main
	s.shown = newGrid(cols, rows).rows
	s.resetTabs()
	return s
}

func newRow(cols int, st Style) []Cell {
	row := make([]Cell, cols)
	for i := range row {
		row[i] = blank(st)
	}
	return row
}

func newGrid(cols, rows int) grid {
	g := grid{bottom: rows - 1, joined: make([]bool, rows)}
	for i := 0; i < rows; i++ {
		g.rows = append(g.rows, newRow(cols, Style{}))
	}
	return g
}

func (s *Screen) resetTabs() {
	s.tabs = make([]bool, s.cols)
	for i := 8; i < s.cols; i += 8 {
		s.tabs[i] = true
	}
}

// Resize changes the size, wraps long lines again and forces a full redraw.
func (s *Screen) Resize(cols, rows int) {
	if cols != s.cols {
		s.rewrap(&s.main, cols)
	}
	for _, g := range []*grid{&s.main, &s.alt} {
		if extra := g.y - rows + 1; extra > 0 { // keep the cursor's row
			g.rows, g.joined, g.y = g.rows[extra:], g.joined[extra:], g.y-extra
		}
		for len(g.rows) < rows {
			g.rows, g.joined = append(g.rows, newRow(cols, Style{})), append(g.joined, false)
		}
		g.rows, g.joined = g.rows[:rows:rows], g.joined[:rows:rows]
		for i, row := range g.rows {
			for len(row) < cols {
				row = append(row, blank(Style{}))
			}
			g.rows[i] = row[:cols:cols]
			g.fixWide(i, cols)
		}
		g.top, g.bottom, g.pending = 0, rows-1, false
		g.x = min(g.x, cols-1)
	}
	s.cols, s.height = cols, rows
	s.resetTabs()
	s.Invalidate()
}

// rewrap joins the rows of each long line and cuts them for the new width.
func (s *Screen) rewrap(g *grid, cols int) {
	last := len(g.rows) - 1 // ignore the empty rows below the text
	for last > g.y && !g.joined[last] && !slices.ContainsFunc(g.rows[last], func(c Cell) bool { return c.text != "" }) {
		last--
	}
	var rows [][]Cell
	var joined []bool
	x, y := 0, 0
	for i := 0; i <= last; {
		var line []Cell
		cursor := -1
		for first := i; i <= last && (i == first || g.joined[i]); i++ {
			end := len(g.rows[i])
			for end > 0 && g.rows[i][end-1] == (Cell{width: 1}) && !(i == g.y && end <= g.x) {
				end--
			}
			if i == g.y {
				cursor = len(line) + g.x
			}
			line = append(line, g.rows[i][:end]...)
		}
		for first := true; first || len(line) > 0; first = false {
			n := s.fit(line, cols)
			if cursor >= 0 && (cursor < n || n == len(line)) {
				x, y = min(cursor, cols-1), len(rows)
				cursor = -1
			}
			cursor -= min(n, max(cursor, 0))
			rows, joined = append(rows, slices.Clone(line[:n])), append(joined, !first)
			line = line[n:]
		}
	}
	g.rows, g.joined, g.x, g.y = rows, joined, x, y
}

// fit returns how many cells of line go on one row of the new width.
func (s *Screen) fit(line []Cell, cols int) int {
	n := min(len(line), cols)
	if n == 0 {
		return 0
	}
	_, at := s.layout(line[:n])
	for n > 1 && at[n] > cols {
		n--
	}
	if n == len(line) {
		return n
	}
	for cut := n; cut > 0; cut-- { // do not cut a letter group or a wide character
		if line[cut].width != 0 && !continues(line[cut-1].text, line[cut].text) {
			return cut
		}
	}
	return n
}

// continues reports whether b belongs to the letter group that ends with a.
func continues(a, b string) bool {
	return startsWithKhmer(a) && startsWithKhmer(b) && (strings.HasSuffix(a, "\u17d2") || khmer.IsMark([]rune(b)[0]))
}

// fixWide removes half of a wide character cut at the right edge.
func (g *grid) fixWide(y, cols int) {
	if cols > 0 && g.rows[y][cols-1].width == 2 {
		g.rows[y][cols-1] = blank(Style{})
	}
}

// Invalidate forgets what the terminal shows, so everything is drawn again.
func (s *Screen) Invalidate() {
	s.shown = make([][]Cell, s.height)
	for i := range s.shown {
		s.shown[i] = make([]Cell, s.cols) // width 0 never equals a real cell
	}
	s.sx, s.sy = -1, -1
	s.out.WriteString("\x1b[r\x1b[0m")
	s.sstyle = Style{}
}

// others does not depend on the language of the computer, like most terminals.
var others = &runewidth.Condition{StrictEmojiNeutral: true}

func (s *Screen) runeWidth(r rune) int {
	if khmer.Is(r) {
		if !khmer.IsMark(r) {
			return 1
		}
		if s.clusters {
			return 0
		}
		spacing := r == 0x17B6 || r >= 0x17BE && r <= 0x17C5 || r == 0x17C7 || r == 0x17C8
		if s.widths == "windows" || s.widths == "linux" && spacing {
			return 1
		}
		return 0
	}
	if r < 0x300 || s.widths == "windows" && r >= 0x200B && r <= 0x200D {
		return 1
	}
	return others.RuneWidth(r)
}

// ascii holds every one-letter text, so that printing does not need new memory.
var ascii = func() string {
	var b [0x80]byte
	for i := range b {
		b[i] = byte(i)
	}
	return string(b[:])
}()

func (s *Screen) print(r rune) {
	if s.graphics[s.shift] && r >= 0x60 && r <= 0x7E {
		r = []rune("◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·")[r-0x60]
	}
	w := s.runeWidth(r)
	if s.clusters && r >= 0x1F1E6 && r <= 0x1F1FF { // half of a flag
		w = 2
	}
	together := s.printing // a program sends one letter group without anything in between
	s.printing = true
	if !together {
		s.roomy = s.room.n >= 2 && s.room.y == s.y && s.room.end == s.x+2 && !s.pending
	}
	if r != ' ' {
		s.room = room{}
	} else if s.room.n > 0 && s.room.y == s.y && s.room.end == s.x && !s.pending {
		s.room.n, s.room.end = s.room.n+1, s.x+1
	} else {
		s.room = room{s.x + 1, s.y, 1}
	}
	if w == 0 || together && s.clusters && r >= 0x300 && s.sameCluster(r) {
		s.combine(r)
		return
	}
	text := ""
	if r < 0x80 {
		text = ascii[r : r+1]
	} else {
		text = string(r)
	}
	if s.unsure { // more text without setting the cursor: the spaces were there by chance
		s.unsure = false
		if x := s.before(); x >= 0 && s.rows[s.y][x].width == 2 {
			s.rows[s.y][x].width, s.rows[s.y][x+1] = 1, blank(s.style)
			s.x, s.pending = x+1, false
		}
	}
	s.put(text, w)
	s.last = text
	if khmer.Is(r) {
		s.wrapByLook()
	}
}

// before returns the column of the character before the cursor, or -1.
func (s *Screen) before() int {
	x := s.x - 1
	if s.pending {
		x = s.x
	}
	if x >= 0 && s.rows[s.y][x].width == 0 {
		x--
	}
	return x
}

const stackers = "\u17d2\u094d\u09cd\u0acd\u0b4d\u0c4d\u0d4d\u1039\u1a60"

var stacked = []*unicode.RangeTable{unicode.Khmer, unicode.Devanagari, unicode.Bengali, unicode.Gujarati, unicode.Oriya, unicode.Telugu, unicode.Malayalam, unicode.Myanmar, unicode.Tai_Tham}

// sameCluster reports whether r belongs to the character before the cursor by the rules of
// Unicode, for example the second letter of a Khmer stack or the second half of a flag.
func (s *Screen) sameCluster(r rune) bool {
	x := s.before()
	if x < 0 {
		return false
	}
	text := s.rows[s.y][x].text
	if text == "" || len(text) == 1 && r != 0x200D || len(text)+utf8.RuneLen(r) > 31 { // Neovim's limit
		return false
	}
	// Signs that stack the next letter, since Unicode 15.1 and 16.
	if last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(text, "\u200d")); strings.ContainsRune(stackers, last) {
		stacks := func(r rune) bool { return unicode.In(r, stacked...) && unicode.IsLetter(r) }
		first, _ := utf8.DecodeRuneInString(text) // Neovim 0.13 stacks also under other characters
		return stacks(r) && (stacks(first) || s.double)
	}
	if khmer.Is(r) {
		return false
	}
	if last, _ := utf8.DecodeLastRuneInString(text); r < 0x1F1E6 || r > 0x1F1FF { // flags are pairs, count from the start
		if one := graphemes.FromString(string(last) + string(r)); one.Next() && len(one.Value()) > utf8.RuneLen(last) {
			return true
		}
	}
	all := graphemes.FromString(text + string(r))
	return all.Next() && len(all.Value()) > len(text)
}

// takesSpace reports whether a mark is drawn beside its letter, so that Neovim 0.13 counts
// one more column for it.
func takesSpace(r rune) bool {
	return unicode.Is(unicode.Mc, r) || r == 0x0E33 || r == 0x0EB3 || r == 0xFF9E || r == 0xFF9F
}

// combine adds a mark to the character before the cursor.
func (s *Screen) combine(r rune) {
	x := s.before()
	if x < 0 || s.rows[s.y][x].text == "" {
		if khmer.Is(r) {
			s.put(string(r), 1)
		}
		return
	}
	if len(s.rows[s.y][x].text) < 64 {
		s.rows[s.y][x].text += string(r)
	}
	base := s.rows[s.y][x].text
	wide := r == 0xFE0F && base >= "\u2000" || takesSpace(r) && (s.roomy || s.double && khmer.Is(r) && startsWithKhmer(base) && len(base) < 31)
	if wide && s.clusters && x+1 == s.x && s.rows[s.y][x].width == 1 {
		s.unsure = s.roomy && !s.double && r != 0xFE0F
		s.split(s.y, x+2)
		s.rows[s.y][x].width, s.rows[s.y][x+1] = 2, Cell{style: s.style}
		if s.x++; s.x >= s.cols {
			s.x, s.pending = s.cols-1, true
		}
	}
	if khmer.Is(r) {
		s.wrapByLook()
	}
}

func (s *Screen) put(text string, w int) {
	if w > s.cols {
		return
	}
	if s.pending && s.wrap || w == 2 && s.x == s.cols-1 && s.wrap {
		s.x = 0
		s.lineFeed()
		s.joined[s.y] = true
	}
	s.pending = false
	if w == 2 && s.x == s.cols-1 {
		s.x--
	}
	row := s.rows[s.y]
	if s.insert {
		s.split(s.y, s.x)
		copy(row[s.x+w:], row[s.x:])
		s.fixWide(s.y, s.cols)
	}
	s.split(s.y, s.x)
	s.split(s.y, s.x+w)
	row[s.x] = Cell{text, uint8(w), s.style}
	if w == 2 {
		row[s.x+1] = Cell{style: s.style}
	}
	s.x += w
	if s.x >= s.cols {
		s.x, s.pending = s.cols-1, true
	}
}

// split blanks a wide character that column x would cut in half.
func (g *grid) split(y, x int) {
	row := g.rows[y]
	if x > 0 && x < len(row) && row[x].width == 0 {
		row[x-1], row[x] = blank(row[x-1].style), blank(row[x].style)
	}
}

// fitsRow proves that a prefix fits without shaping it. Every cell already
// has one column reserved. Gaps and borders can restore that alignment but
// never add more than the extra width of the preceding Khmer runs.
func fitsRow(row []Cell, end int) bool {
	spare := len(row) - end
	for _, c := range row[:end] {
		if startsWithKhmer(c.text) {
			spare -= khmer.MaxColumns(c.text) - 1
			if spare < 0 {
				return false
			}
		}
	}
	return true
}

// wrapByLook moves the last letter group to the next line when joined Khmer needs more
// room than the program thinks. Only for plain output: editors place text themselves.
func (s *Screen) wrapByLook() {
	if s.editing || s.grid == &s.alt || !s.wrap {
		return
	}
	end := s.x
	if s.pending {
		end = s.cols
	}
	row := s.rows[s.y]
	if fitsRow(row, end) {
		return
	}
	if _, at := s.layout(row); at[end] <= s.cols {
		return
	}
	start := end // back to the start of the last letter group
	for start > 0 && startsWithKhmer(row[start-1].text) {
		start--
	}
	var text []rune
	var owner []int
	for x := start; x < end; x++ {
		for _, r := range row[x].text {
			text, owner = append(text, r), append(owner, x)
		}
	}
	at := 0
	for at < len(text) {
		n := khmer.Next(text[at:])
		if at+n >= len(text) {
			break
		}
		at += n
	}
	if at >= len(owner) || owner[at] == 0 {
		return
	}
	from := owner[at]
	moved := append([]Cell(nil), row[from:end]...)
	for x := from; x < end; x++ {
		row[x] = blank(Style{})
	}
	s.x, s.pending = 0, false
	s.lineFeed()
	s.joined[s.y] = true
	copy(s.rows[s.y], moved)
	s.x = len(moved)
	if s.x >= s.cols {
		s.x, s.pending = s.cols-1, true
	}
}

// startsWithKhmer includes the invisible separators, which have their own cell on Windows.
func startsWithKhmer(t string) bool {
	return len(t) >= 3 && t[0] == 0xE2 && t[1] == 0x80 && t[2] >= 0x8B && t[2] <= 0x8D || len(t) >= 3 && t[0] == 0xE1 && (t[1] == 0x9E || t[1] == 0x9F || t[1] == 0xA7)
}

func (s *Screen) lineFeed() {
	if s.y == s.bottom {
		s.scrollUp(s.top, s.bottom, 1, true)
	} else if s.y < s.height-1 {
		s.y++
	}
}

// scrollUp moves rows up. On the main screen, rows leaving the top go to the real
// terminal's own scrollback, so scrolling with the mouse keeps working.
func (s *Screen) scrollUp(top, bottom, n int, keep bool) {
	n = min(n, bottom-top+1)
	keep = keep && top == 0 && s.grid == &s.main
	for ; n > 0; n-- {
		if keep {
			s.scrollTerminal(bottom)
		}
		copy(s.rows[top:bottom+1], s.rows[top+1:bottom+1])
		copy(s.joined[top:bottom+1], s.joined[top+1:bottom+1])
		s.rows[bottom], s.joined[bottom] = newRow(s.cols, s.style), false
	}
}

func (s *Screen) scrollDown(top, bottom, n int) {
	n = min(n, bottom-top+1)
	for ; n > 0; n-- {
		copy(s.rows[top+1:bottom+1], s.rows[top:bottom])
		copy(s.joined[top+1:bottom+1], s.joined[top:bottom])
		s.rows[top], s.joined[top] = newRow(s.cols, s.style), false
	}
}

func (s *Screen) erase(y, from, to int) {
	from, to = max(from, 0), min(to, s.cols)
	if from >= to {
		return
	}
	s.split(y, from)
	s.split(y, to)
	for x := from; x < to; x++ {
		s.rows[y][x] = blank(s.style)
	}
	if from == 0 {
		s.joined[y] = false
	}
	if to == s.cols && y+1 < s.height {
		s.joined[y+1] = false
	}
}

func (s *Screen) moveTo(x, y int) {
	top, bottom := 0, s.height-1
	if s.originOn {
		top, bottom = s.top, s.bottom
		y += top
	}
	s.x, s.y, s.pending = clamp(x, 0, s.cols-1), clamp(y, top, bottom), false
}

func (s *Screen) moveRows(n int) {
	top, bottom := 0, s.height-1
	if s.y >= s.top {
		top = s.top
	}
	if s.y <= s.bottom {
		bottom = s.bottom
	}
	if n < 0 {
		bottom = s.y
	} else {
		top = s.y
	}
	s.y, s.pending = clamp(s.y+n, min(top, s.y), max(bottom, s.y)), false
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func (s *Screen) saveCursor() {
	s.save = saved{s.x, s.y, s.style, s.originOn, s.graphics, s.shift}
}

func (s *Screen) restoreCursor() {
	v := s.save
	s.x, s.y, s.pending = min(v.x, s.cols-1), min(v.y, s.height-1), false
	s.style, s.originOn, s.graphics, s.shift = v.style, v.origin, v.g, v.shift
}

func (s *Screen) setAlt(on, clear bool) {
	if on == (s.grid == &s.alt) {
		return
	}
	s.Flush()
	x, y, style := s.x, s.y, s.style
	if on {
		s.outside = s.clusters
		s.grid = &s.alt
		s.out.WriteString("\x1b[?1049h")
	} else {
		s.clusters, s.double, s.unsure = s.outside, false, false
		s.grid = &s.main
		s.out.WriteString("\x1b[?1049l")
	}
	s.x, s.y, s.pending = min(x, s.cols-1), min(y, s.height-1), false
	if clear {
		for i := range s.rows {
			s.rows[i] = newRow(s.cols, style)
		}
	}
	s.Invalidate()
}

// PromptShown reports once that a shell has just shown its prompt.
func (s *Screen) PromptShown() bool {
	p := s.prompted
	s.prompted = false
	return p
}

// Text returns the program's screen as plain text, for tests.
func (s *Screen) Text() string {
	var b strings.Builder
	for _, row := range s.rows {
		var line strings.Builder
		for _, c := range row {
			if c.width == 0 {
				continue
			}
			if c.text == "" {
				line.WriteByte(' ')
			}
			line.WriteString(c.text)
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
	return b.String()
}
