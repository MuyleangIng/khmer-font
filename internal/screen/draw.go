package screen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"khmer-font/internal/khmer"
)

func isBlank(c Cell) bool { return c.width == 1 && (c.text == "" || c.text == " ") }

func isBorder(t string) bool {
	return t == "|" || len(t) == 3 && t[0] == 0xE2 && (t[1] == 0x94 || t[1] == 0x95)
}

// layout turns one program row into terminal cells. at[x] is the terminal column of
// program column x. Joined Khmer can be wider or narrower than the program thinks; the
// next gap of two or more spaces, or a table border, takes up the difference.
func (s *Screen) layout(row []Cell) (cells []Cell, at []int) {
	return arrange(row, true, !s.clusters)
}

// laidRow remembers the layout of one row with Khmer.
type laidRow struct {
	row, cells []Cell
	at         []int
}

// layoutAgain is layout, but takes the result from before when the row did not change, also
// when it scrolled to another place. Editors change few rows at a time.
func (s *Screen) layoutAgain(row []Cell, before map[*Cell]*laidRow) (cells []Cell, at []int) {
	if !isKhmerLine(row) {
		return s.layout(row)
	}
	old := before[&row[0]]
	if old == nil || !slices.Equal(old.row, row) {
		old = &laidRow{row: slices.Clone(row)}
		old.cells, old.at = s.layout(old.row)
	}
	s.laid[&row[0]] = old
	return old.cells, old.at
}

// arrange is layout with choices: text that runs over several rows has no columns to keep,
// and loose vowels are drawn beside the character before them. Neovim counts those itself.
func arrange(row []Cell, columns, loose bool) (cells []Cell, at []int) {
	n := len(row)
	at = make([]int, n+1)
	first := firstKhmer(row)
	if first < 0 {
		for i := range at {
			at[i] = i
		}
		return row, at
	}
	// Neovim 0.13 gives some groups two columns. The ones we draw in one column leave a
	// blank, which goes behind the word instead of into it.
	double := slices.ContainsFunc(row, func(c Cell) bool { return c.width == 2 && startsWithKhmer(c.text) })
	owed := 0
	end := n // where the trailing blanks start
	for end > 0 && isBlank(row[end-1]) {
		end--
	}
	exact := columns && slices.ContainsFunc(row, func(c Cell) bool { return khmer.IsPiece(c.text) })
	cells = append(make([]Cell, 0, n+16), row[:first]...)
	for x := 0; x < first; x++ {
		at[x] = x
	}
	for x := first; x < n; {
		c := row[x]
		if owed > 0 && !startsWithKhmer(c.text) && !khmer.IsPiece(c.text) {
			for ; owed > 0; owed-- {
				cells = append(cells, Cell{" ", 1, blank(row[x-1].style).style})
			}
		}
		switch {
		case hiddenLabel(row, x):
			for i := x; i < x+len(label); i++ {
				at[i] = len(cells)
			}
			x += len(label)
		case isMarkLabel(row, x):
			mark, _ := markLabel(row, x)
			for i := x; i < x+len(label); i++ {
				at[i] = len(cells)
			}
			style := c.style
			style.attrs &^= 1 << 7
			for _, p := range khmer.Pieces([]rune{mark}) {
				cells = append(cells, Cell{string(p), 1, style})
			}
			x += len(label)
		case startsWithKhmer(c.text):
			stop := x
			var text []rune
			var owner []int
			for ; stop < n && (startsWithKhmer(row[stop].text) || stop > x && row[stop].width == 0 && row[stop-1].width == 2); stop++ {
				for _, r := range row[stop].text {
					text, owner = append(text, r), append(owner, stop)
				}
			}
			for i := x; i < stop; i++ {
				at[i] = -1
			}
			for i := 0; i < len(text); {
				size := khmer.Next(text[i:])
				for j := i; j < i+size; j++ {
					if at[owner[j]] < 0 {
						at[owner[j]] = len(cells)
					}
				}
				pieces, from := khmer.Pieces(text[i:i+size]), len(cells)
				for _, p := range pieces {
					cells = append(cells, Cell{string(p), 1, row[owner[i]].style})
				}
				last := owner[i+size-1]
				if last+1 < stop && row[last+1].width == 0 {
					at[last+1] = max(from, len(cells)-1)
				}
				if double {
					next := stop
					if i+size < len(text) {
						next = owner[i+size]
					}
					owed += max(0, next-owner[i]-len(pieces))
				}
				if i += size; i == len(text) && exact {
					// Our Neovim plugin gave the group its columns: the pieces after the
					// first follow in cells of their own, up to the edge of the window.
					room := stop - owner[i-size]
					for ; stop < n && len(pieces) > 1 && slices.Contains(pieces[1:], []rune(row[stop].text + " ")[0]); stop++ {
						at[stop] = min(from+room, len(cells)-1)
						room++
					}
					cells = cells[:min(len(cells), from+room)]
				}
			}
			x = stop
		case isBlank(c) && x < end:
			stop := x
			for stop < end && isBlank(row[stop]) {
				stop++
			}
			from, to := len(cells), len(cells)+stop-x
			if columns && stop-x > 1 {
				to = max(from+1, stop)
			} else if columns && isBorder(row[stop].text) {
				to = max(to, stop)
			}
			for i := x; i < stop; i++ {
				at[i] = min(from+i-x, to-1)
			}
			for i := from; i < to; i++ {
				cells = append(cells, Cell{" ", 1, row[min(x+i-from, stop-1)].style})
			}
			x = stop
		default:
			if columns && isBorder(c.text) {
				for len(cells) < x {
					cells = append(cells, blank(Style{}))
				}
			}
			at[x] = len(cells)
			if base, marks := looseMarks(c.text); marks != nil && loose {
				cells = append(cells, Cell{base, c.width, c.style})
				for _, p := range khmer.Pieces(marks) {
					cells = append(cells, Cell{string(p), 1, c.style})
				}
				x++
				break
			}
			cells = append(cells, c)
			x++
		}
	}
	for ; owed > 0; owed-- {
		cells = append(cells, Cell{" ", 1, blank(row[n-1].style).style})
	}
	at[n] = len(cells)
	for len(cells) < n {
		cells = append(cells, blank(row[n-1].style))
	}
	return cells, at
}

const label = "<200b>"

// hiddenLabel reports whether zsh wrote a label for an invisible Khmer word separator at x.
// Web pages put these between words; the character stays in the text but is not drawn.
func hiddenLabel(row []Cell, x int) bool {
	if row[x].text != "<" || x+len(label) > len(row) {
		return false
	}
	for i := 1; i < len(label); i++ {
		t := row[x+i].text
		if len(t) != 1 || t[0] != label[i] && !(i == 4 && (t == "c" || t == "d")) {
			return false
		}
	}
	next := x + len(label)
	return x > 0 && startsWithKhmer(row[x-1].text) || next < len(row) && startsWithKhmer(row[next].text) ||
		x > 0 && row[x-1].text == ">" && next < len(row)
}

// markLabel reports whether zsh wrote a label such as <17b6> at x. It does that for a Khmer
// vowel or sign without a letter before it. zsh prints its labels in reverse colors, so the
// same text typed by the user stays as it is.
func markLabel(row []Cell, x int) (mark rune, ok bool) {
	if row[x].text != "<" || x+len(label) > len(row) || row[x+len(label)-1].text != ">" {
		return 0, false
	}
	hex := ""
	for _, c := range row[x : x+len(label)] {
		if c.style.attrs&(1<<7) == 0 {
			return 0, false
		}
		hex += c.text
	}
	n, err := strconv.ParseUint(strings.Trim(hex, "<>"), 16, 32)
	return rune(n), err == nil && khmer.IsMark(rune(n))
}

func isMarkLabel(row []Cell, x int) bool {
	_, ok := markLabel(row, x)
	return ok
}

// looseMarks splits a cell such as " ា", a vowel behind something that is no Khmer letter.
func looseMarks(text string) (base string, marks []rune) {
	if len(text) < 4 || startsWithKhmer(text) {
		return text, nil
	}
	i := strings.IndexFunc(text, khmer.IsMark)
	if i <= 0 {
		return text, nil
	}
	return text[:i], []rune(text[i:])
}

// firstKhmer returns the first cell that is not drawn as the program sent it, or -1.
func firstKhmer(row []Cell) int {
	for x, c := range row {
		if startsWithKhmer(c.text) {
			return x
		}
		if _, marks := looseMarks(c.text); marks != nil {
			return x
		}
		if c.text == "<" {
			if _, ok := markLabel(row, x); ok {
				return x
			}
		}
	}
	return -1
}

// isKhmerLine reports whether drawing the row can change its width.
func isKhmerLine(row []Cell) bool { return firstKhmer(row) >= 0 }

// drawn is one terminal row and the program cells it came from.
type drawn struct {
	cells []Cell
	y     int   // first program row of the line
	from  int   // first laid out cell of this row
	at    []int // laid out position of each program cell of the line
	start []int // where each program row starts in at
}

// line joins a long line that starts at row y and lays it out. It returns the row after it.
func (s *Screen) line(y int) (cells []Cell, at, start []int, next int) {
	next = y + 1
	khmerLine := isKhmerLine(s.rows[y])
	for next < s.height && s.joined[next] {
		khmerLine = khmerLine || isKhmerLine(s.rows[next])
		next++
	}
	if !khmerLine {
		next = y + 1
	}
	if next == y+1 {
		cells, at = arrange(s.rows[y], true, !s.clusters)
		return cells, at, []int{0}, next
	}
	var all []Cell
	for i := y; i < next; i++ {
		start = append(start, len(all))
		row := s.rows[i]
		end := len(row)
		for i < next-1 && end > 0 && row[end-1].text == "" && row[end-1].width == 1 && !(i == s.y && end <= s.x) {
			end--
		}
		all = append(all, row[:end]...)
	}
	cells, at = arrange(all, false, !s.clusters)
	return cells, at, start, next
}

// cut splits laid out cells into terminal rows without cutting a letter group.
func (s *Screen) cut(cells []Cell) (starts []int) {
	starts = []int{0}
	end := len(cells)
	for end > 0 && (isBlank(cells[end-1]) || isBorder(cells[end-1].text) && end > s.cols) {
		end--
	}
	for from := 0; end-from > s.cols; {
		to := from + s.cols
		for to > from+1 && (cells[to].width == 0 || khmer.Inside(cells[to].text)) {
			to--
		}
		starts = append(starts, to)
		from = to
	}
	return starts
}

func (s *Screen) row(cells []Cell, from, to int) []Cell {
	to = min(to, from+s.cols)
	part := cells[from:to:to]
	for len(part) < s.cols {
		part = append(part, blank(Style{}))
	}
	if part[s.cols-1].width == 2 {
		part = slices.Clone(part)
		part[s.cols-1] = blank(Style{})
	}
	return part
}

// picture works out all terminal rows and the cursor. On the main screen long Khmer lines
// may need more or fewer rows than the program thinks, so the rows below them move.
func (s *Screen) picture() (rows []drawn, cx, cy int) {
	if s.grid == &s.alt {
		before := s.laid
		s.laid = make(map[*Cell]*laidRow, s.height)
		for y, r := range s.rows {
			cells, at := s.layoutAgain(r, before)
			cursor := 0
			if y == s.y {
				cursor = at[s.x]
			}
			part, shown := s.visible(cells, cursor)
			if y == s.y {
				cx = shown
			}
			rows = append(rows, drawn{part, y, cursor - shown, at, []int{0}})
		}
		return rows, cx, s.y
	}
	for y := 0; y < s.height; {
		cells, at, start, next := s.line(y)
		cuts := s.cut(cells)
		for i, from := range cuts {
			to := len(cells)
			if i+1 < len(cuts) {
				to = cuts[i+1]
			}
			if s.y >= y && s.y < next {
				if c := at[start[s.y-y]+s.x]; c >= from {
					cx, cy = min(c-from, s.cols-1), len(rows)
				}
			}
			rows = append(rows, drawn{s.row(cells, from, to), y, from, at, start})
		}
		y = next
	}
	used := len(rows)
	for used > cy+1 && !slices.ContainsFunc(rows[used-1].cells, func(c Cell) bool { return !isBlank(c) || c.style != (Style{}) }) {
		used--
	}
	skip := 0
	if used > s.height {
		skip = min(used-s.height, cy)
	}
	rows, cy = rows[skip:min(len(rows), skip+s.height)], cy-skip
	for len(rows) < s.height {
		rows = append(rows, drawn{cells: newRow(s.cols, Style{}), y: -1})
	}
	return rows, cx, cy
}

// visible cuts a laid out row to the terminal width. The cursor's row slides sideways
// when needed so the cursor stays on screen.
func (s *Screen) visible(cells []Cell, cursor int) ([]Cell, int) {
	skip := 0
	if cursor >= s.cols {
		skip = cursor - s.cols + 1
	}
	part := cells[skip : skip+s.cols]
	if skip > 0 && part[0].width == 0 || part[s.cols-1].width == 2 {
		part = slices.Clone(part)
		if part[0].width == 0 {
			part[0] = blank(Style{})
		}
		if part[s.cols-1].width == 2 {
			part[s.cols-1] = blank(Style{})
		}
	}
	return part, cursor - skip
}

func (s *Screen) drawRow(y int, cells []Cell) {
	old := s.shown[y]
	from, to := 0, s.cols
	for from < to && same(old[from], cells[from]) {
		from++
	}
	for to > from && same(old[to-1], cells[to-1]) {
		to--
	}
	if from == to {
		return
	}
	for from > 0 && (cells[from].width == 0 || old[from].width == 0 && old[from-1].width == 2) {
		from--
	}
	clear := s.cols // erase the rest of the line at once when it is empty
	for clear > from && cells[clear-1] == (Cell{width: 1}) {
		clear--
	}
	for x := from; x < min(to, clear); x++ {
		c := cells[x]
		if c.width == 0 {
			continue
		}
		s.place(x, y)
		s.setStyle(c.style)
		if c.width == 2 && s.runeWidth(firstRune(c.text)) == 1 { // the terminal may think it is narrow
			s.out.WriteString("  ")
			s.sx = -1
			s.place(x, y)
		}
		text := c.text
		if text == "" {
			text = " "
		}
		s.out.WriteString(text)
		s.sx += int(c.width)
		if len(text) > 1 && text[0] != 0xF4 && !startsWithKhmer(text) || s.sx >= s.cols {
			s.sx = -1 // terminals can disagree about this width, so set the column again
		}
	}
	if clear < to {
		s.place(clear, y)
		s.setStyle(Style{})
		s.out.WriteString("\x1b[K")
	}
	copy(old, cells)
}

func firstRune(text string) rune {
	r, _ := utf8.DecodeRuneInString(text)
	return r
}

func same(a, b Cell) bool {
	if a.width == 1 && b.width == 1 && a.style == b.style && isBlank(a) && isBlank(b) {
		return true
	}
	return a == b
}

func (s *Screen) place(x, y int) {
	if s.sy != y || s.sx != x {
		fmt.Fprintf(&s.out, "\x1b[%d;%dH", y+1, x+1)
		s.sx, s.sy = x, y
	}
}

func (s *Screen) setStyle(st Style) {
	if st == s.sstyle {
		return
	}
	if st.link != s.sstyle.link {
		link := st.link
		if link == "" {
			link = ";"
		}
		s.out.WriteString("\x1b]8;" + link + "\x1b\\")
	}
	a, b := st, s.sstyle
	a.link, b.link = "", ""
	if a != b {
		s.out.WriteString(st.sgr())
	}
	s.sstyle = st
}

// scrollTerminal scrolls the real terminal by one row, after making sure the row that
// leaves the screen is drawn.
func (s *Screen) scrollTerminal(bottom int) {
	s.hide()
	cells, at, start, _ := s.line(0)
	if len(start) > 1 {
		cells = cells[:at[start[1]]]
	}
	starts := s.cut(cells)
	for i, from := range starts {
		to := len(cells)
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		s.drawRow(0, s.row(cells, from, to))
		s.pushRow(bottom)
	}
}

// pushRow scrolls the real terminal by one row.
func (s *Screen) pushRow(bottom int) {
	s.setStyle(Style{})
	if bottom < s.height-1 {
		fmt.Fprintf(&s.out, "\x1b[1;%dr", bottom+1)
		s.sx = -1
	}
	s.place(0, bottom)
	s.out.WriteString("\n")
	if bottom < s.height-1 {
		s.out.WriteString("\x1b[r")
		s.sx = -1
	}
	first := s.shown[0]
	copy(s.shown[:bottom+1], s.shown[1:bottom+1])
	for i := range first {
		first[i] = blank(Style{})
	}
	s.shown[bottom] = first
}

func (s *Screen) hide() {
	if s.sVisible {
		s.out.WriteString("\x1b[?25l")
		s.sVisible = false
	}
}

// Flush brings the terminal up to date with the program's screen.
func (s *Screen) Flush() {
	rows, x, y := s.picture()
	s.origins = rows
	for i, r := range rows {
		if !slices.EqualFunc(s.shown[i], r.cells, same) {
			s.hide()
			s.drawRow(i, r.cells)
		}
	}
	s.place(x, y)
	s.setStyle(Style{})
	if s.cursorOn && !s.sVisible {
		s.out.WriteString("\x1b[?25h")
		s.sVisible = true
	} else if !s.cursorOn {
		s.hide()
	}
}

// Take returns and clears the bytes waiting for the terminal.
func (s *Screen) Take() []byte {
	b := slices.Clone(s.out.Bytes())
	s.out.Reset()
	return b
}

// Locate maps a terminal position back to the program's position, for the mouse.
func (s *Screen) Locate(x, y int) (int, int) {
	if y < 0 || y >= len(s.origins) || s.origins[y].y < 0 {
		return x, y
	}
	r := s.origins[y]
	target, last := r.from+x, len(r.start)-1
	for i := len(r.at) - 2; i >= 0; i-- {
		if r.at[i] <= target {
			for last > 0 && r.start[last] > i {
				last--
			}
			return min(i-r.start[last], s.cols-1), r.y + last
		}
	}
	return 0, r.y
}
