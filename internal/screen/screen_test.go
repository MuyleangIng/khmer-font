package screen

import (
	"strings"
	"testing"

	"khmer-font/internal/khmer"
)

// show returns what the terminal displays, decoded, with "~" for later piece columns.
func show(s *Screen, y int) string {
	var b strings.Builder
	cells, _ := s.layout(s.rows[y])
	for _, c := range cells {
		t := khmer.Decode(c.text)
		if t == "" && c.text != "" {
			t = "~"
		} else if t == "" {
			t = " "
		}
		b.WriteString(t)
	}
	return strings.TrimRight(b.String(), " ")
}

func TestTableStaysAligned(t *testing.T) {
	s := New(60, 5, "mac")
	s.Write([]byte("name      size\x1b[2;1Hការងារ\x1b[2;11H12\x1b[3;1Hស្ត្រី\x1b[3;11H34"))
	for y := 1; y <= 2; y++ {
		_, at := s.layout(s.rows[y])
		if at[10] != 10 {
			t.Errorf("row %d: second column starts at %d, want 10: %q", y, at[10], show(s, y))
		}
	}
}

func TestBorderStaysAligned(t *testing.T) {
	s := New(60, 5, "mac")
	s.Write([]byte("│ ស្ត្រីស្ត្រី │")) // joined text is narrower than the program thinks
	_, at := s.layout(s.rows[0])
	if at[9] != 9 {
		t.Errorf("border at %d, want 9: %q", at[9], show(s, 0))
	}
}

func TestLongTextWrapsAtLetterGroups(t *testing.T) {
	for _, widths := range []string{"mac", "linux", "windows"} {
		s := New(20, 10, widths)
		text := strings.Repeat("ការអភិវឌ្ឍស្ត្រី", 6)
		s.Write([]byte(text))
		var all string
		for y := 0; y < 10; y++ {
			_, at := s.layout(s.rows[y])
			if at[20] > 20 && !isBlank(s.rows[y][19]) {
				t.Errorf("%s: row %d is %d columns wide", widths, y, at[20])
			}
			all += strings.ReplaceAll(show(s, y), "~", "")
		}
		if all != text {
			t.Errorf("%s: text changed\n got %q\nwant %q", widths, all, text)
		}
	}
}

func TestEditorKeepsItsOwnWrapping(t *testing.T) {
	s := New(10, 4, "mac")
	s.Write([]byte("\x1b[?2004h" + strings.Repeat("ក", 10) + "ខ"))
	if s.y != 1 || s.x != 1 {
		t.Errorf("cursor at %d,%d, want 1,1", s.x, s.y)
	}
}

func TestMouseColumns(t *testing.T) {
	s := New(40, 4, "mac")
	s.Write([]byte("ការ abc")) // drawn as 2+1 columns, counted as 2
	s.Flush()
	_, at := s.layout(s.rows[0])
	for x := range []int{0, 1, 2, 3, 4, 5} {
		if got, _ := s.Locate(at[x], 0); got != x {
			t.Errorf("terminal column %d is program column %d, want %d", at[x], got, x)
		}
	}
}

func TestCursorQuestionUsesProgramColumns(t *testing.T) {
	s := New(40, 4, "mac")
	var got string
	s.Reply = func(a string) { got = a }
	s.Write([]byte("ការ\x1b[6n"))
	if got != "\x1b[1;3R" {
		t.Errorf("got %q", got)
	}
}

func TestResizeKeepsText(t *testing.T) {
	text := strings.Repeat("ការអភិវឌ្ឍស្ត្រី abc ", 5)
	s := New(100, 12, "mac")
	s.Write([]byte("first\r\n" + text + "\r\n$ ls"))
	for _, cols := range []int{37, 11, 64, 20, 100} {
		s.Resize(cols, 12)
		if s.y > 0 && s.x == 0 {
			t.Errorf("width %d: cursor lost: %d,%d", cols, s.x, s.y)
		}
	}
	got := strings.Split(s.Text(), "\n")
	if joined := strings.Join(got[:4], ""); !strings.Contains(joined, "$ ls") || got[s.y] != "$ ls" || s.x != 4 {
		t.Errorf("cursor %d,%d in\n%s", s.x, s.y, s.Text())
	}
	s = New(100, 12, "mac")
	s.Write([]byte(text))
	s.Resize(30, 12)
	var all string
	for y := 0; y < 12; y++ {
		_, at := s.layout(s.rows[y])
		if at[30] > 30 && !isBlank(s.rows[y][29]) {
			t.Errorf("row %d is %d wide", y, at[30])
		}
		for _, c := range s.rows[y] {
			all += c.text
		}
	}
	if all != text {
		t.Errorf("text changed\n got %q\nwant %q", all, text)
	}
}

// screenText is what the terminal shows, as normal Khmer.
func screenText(s *Screen) (all string) {
	rows, _, _ := s.picture()
	for _, r := range rows {
		for _, c := range r.cells {
			all += khmer.Decode(c.text)
		}
	}
	return strings.TrimRight(all, " ")
}

func TestLongEditedLineIsNotCut(t *testing.T) {
	text := strings.Repeat("សូមចាប់ផ្តើមវាយក្នុងប្រអប់ខាងក្រោម", 4)
	s := New(40, 12, "mac")
	s.Write([]byte("\x1b[?2004h% " + text))
	if got := screenText(s); got != "% "+text {
		t.Errorf("\n got %q\nwant %q", got, text)
	}
	rows, x, y := s.picture()
	if isBlank(rows[y].cells[x-1]) || !isBlank(rows[y].cells[x]) {
		t.Errorf("cursor at %d,%d is not at the end of the text", x, y)
	}
	s.Flush()
	if px, py := s.Locate(x-1, y); py != s.y || px != s.x-1 {
		t.Errorf("mouse at the end gives %d,%d, want %d,%d", px, py, s.x-1, s.y)
	}
}

func TestSeparatorLabelsAreHidden(t *testing.T) {
	want := "% អ្នកបានតាមតំណភ្ជាប់ទៅទំព័រ (សូម)"
	s := New(24, 8, "mac")
	s.Write([]byte("\x1b[?2004h% អ្នកបានតាម\x1b[7m<200b>\x1b[27mតំណភ្ជាប់\x1b[7m<200b>\x1b[27mទៅ<200b>ទំព័រ (សូម)"))
	if got := screenText(s); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	s = New(40, 3, "mac")
	s.Write([]byte("echo <200b> x"))
	if got := screenText(s); got != "echo <200b> x" {
		t.Errorf("plain text changed: %q", got)
	}
}

func TestEditedLineAtTheBottom(t *testing.T) {
	s := New(30, 5, "mac")
	s.Write([]byte("a\r\nb\r\nc\r\nd\r\n\x1b[?2004h% " + strings.Repeat("ការងារ", 14)))
	s.Flush()
	rows, x, y := s.picture()
	if len(rows) != 5 || y != 4 || isBlank(rows[y].cells[x-1]) {
		t.Errorf("cursor at %d,%d of %d rows", x, y, len(rows))
	}
}

func TestWindowsCountsEverySign(t *testing.T) {
	s := New(40, 4, "windows")
	s.Write([]byte("ខ្មែរ x\x1b[1;7HY"))
	if got := screenText(s); s.x != 7 || got != "ខ្មែរ Y" {
		t.Errorf("cursor %d, text %q", s.x, got)
	}
}

func TestWindowsHidesSeparators(t *testing.T) {
	s := New(40, 4, "windows")
	s.Write([]byte("តាម\u200bតំណ x"))
	if got := screenText(s); s.x != 9 || got != "តាមតំណ x" {
		t.Errorf("cursor %d, text %q", s.x, got)
	}
}

// A false negative only costs a layout. A false positive loses a wrap.
func TestFitsRowAgainstLayout(t *testing.T) {
	for _, mode := range []string{"mac", "linux", "windows"} {
		for _, text := range []string{
			"abcការ  │ ខ្មែរ | ស្ត្រី", "ខ្មែរ<200b>ការ\u200bឃ",
			"៘៘ស្រុក  │១២៣", "x界ក្ក្ក្ក្ក ក\u200dា",
			"ខ្មែរស្ត្រី\x1b[1;2Hឃ", "abc    ខ្មែរ\x1b[1;4Hការ",
		} {
			for cols := 3; cols <= 24; cols++ {
				s := New(cols, 3, mode)
				s.editing = true // keep overflowing prefixes for comparison
				s.Write([]byte(text))
				for _, row := range s.rows {
					_, at := s.layout(row)
					for end, pos := range at {
						if fitsRow(row, end) && pos > cols {
							t.Fatalf("%s %q: prefix %d reaches %d in %d columns", mode, text, end, pos, cols)
						}
					}
				}
			}
		}
	}
}

func TestWrapAtRightEdge(t *testing.T) {
	for _, mode := range []string{"mac", "linux", "windows"} {
		s := New(4, 3, mode)
		s.Write([]byte("abឃ")) // ឃ fills two columns
		if s.y != 0 || show(s, 0) != "abឃ~" {
			t.Errorf("%s: exact fit moved to next line", mode)
		}
		s = New(4, 3, mode)
		s.Write([]byte("abcឃ"))
		if s.y != 1 || show(s, 0) != "abc" || show(s, 1) != "ឃ~" {
			t.Errorf("%s: pending wrap split a wide letter", mode)
		}
		s = New(4, 3, mode)
		s.Write([]byte("abcក"))
		s.Write([]byte("ា"))
		// A spacing vowel can occupy the next program row. The terminal
		// must still show the joined group on the second visual row.
		rows, _, _ := s.picture()
		if !isBlank(rows[0].cells[3]) || khmer.Decode(rows[1].cells[0].text) != "កា" || !khmer.Inside(rows[1].cells[1].text) {
			t.Errorf("%s: split write produced %q / %q", mode, show(s, 0), show(s, 1))
		}
	}
}

// The bytes Neovim 0.13 sends for groups it counts as two columns.
func TestTwoColumnGroups(t *testing.T) {
	s := New(40, 4, "mac")
	s.Write([]byte("\x1b[?1049h\x1b[?2027h\"  \b\bខ្មែ\x1b[1;4Hរ   \b\bវា\x1b[1;8Hន\" x"))
	if a, b, c := s.rows[0][1], s.rows[0][2], s.rows[0][3]; a.text != "ខ្មែ" || a.width != 2 || b.width != 0 || c.text != "រ" {
		t.Errorf("cells are %+v %+v %+v", a, b, c)
	}
	if got, want := screenText(s), "\"ខ្មែរ វាន \" x"; got != want { // the spare column of វា stands behind the word
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	if _, at := s.layout(s.rows[0]); at[8] != 8 || at[10] != 10 {
		t.Errorf("columns moved: %v", at[:12])
	}
	// Now we know how it counts, also when it sends a group without the spaces.
	s.Write([]byte("\x1b[2;1Hខ្មែរ"))
	if s.x != 3 || s.rows[1][0].width != 2 {
		t.Errorf("cursor %d, want 3", s.x)
	}
	// Neovim 0.12 sends the same text with a real space.
	s = New(40, 4, "mac")
	s.Write([]byte("\x1b[?1049h\x1b[?2027hខ្មែ x"))
	if s.rows[0][0].width != 1 || s.rows[0][1].text != " " || s.x != 3 {
		t.Errorf("a real space was taken for half of a group, cursor %d", s.x)
	}
	s.Write([]byte("\x1b[2;1H  \b\bខ្មែ x")) // spaces by chance: the text goes on without setting the cursor
	if s.rows[1][0].width != 1 || s.x != 3 || s.double {
		t.Errorf("cell %+v, cursor %d, want 3", s.rows[1][0], s.x)
	}
}

func TestGroupsAreForgottenAfterTheEditor(t *testing.T) {
	s := New(40, 4, "mac")
	s.Write([]byte("\x1b[?1049h\x1b[?2027h\x1b[?1049lស្ត្រី"))
	if s.clusters || s.x != 3 {
		t.Errorf("clusters %t, cursor %d, want 3", s.clusters, s.x)
	}
}

// Nothing stacks under punctuation or Latin letters, as in Unicode and Neovim 0.12.
func TestStacksOnlyUnderLetters(t *testing.T) {
	s := New(40, 4, "mac")
	s.Write([]byte("\x1b[?2027h។\u17d2កេc\u17d2កស\u17d2ត"))
	for x, want := range []string{"។\u17d2", "កេ", "c\u17d2", "ក", "ស\u17d2ត"} {
		if got := s.rows[0][x].text; got != want {
			t.Errorf("column %d is %q, want %q", x, got, want)
		}
	}
}

// zsh writes <17b6> for a vowel without a letter. We draw the vowel.
func TestVowelWithoutALetter(t *testing.T) {
	for _, before := range []string{"% ", "% ls "} {
		s := New(60, 4, "mac")
		s.Write([]byte("\x1b[?2004h" + before + strings.Repeat("\x1b[7m<17b6>\x1b[27m", 3) + "ឆា\x1b[7m<17d2>\x1b[27m"))
		if got, want := screenText(s), before+"ាាាឆា\u17d2"; got != want {
			t.Errorf("drawn as %q, want %q", got, want)
		}
		s.Flush()
		rows, x, y := s.picture()
		if isBlank(rows[y].cells[x-1]) || !isBlank(rows[y].cells[x]) {
			t.Errorf("the cursor is at %d, not behind the text", x)
		}
	}
	s := New(60, 4, "mac")
	s.Write([]byte("echo <17b6> \x1b[7m<1234>\x1b[27m"))
	if got := screenText(s); got != "echo <17b6> <1234>" {
		t.Errorf("other text changed: %q", got)
	}
}

func TestVowelBehindASpace(t *testing.T) {
	s := New(60, 4, "mac")
	s.Write([]byte("not found: ៀខ្មែរ! xា"))
	if got := screenText(s); got != "not found: ៀខ្មែរ! xា" {
		t.Errorf("drawn as %q", got)
	}
	s.Flush()
	for _, r := range string(s.Take()) {
		if khmer.Is(r) {
			t.Fatalf("%U reached the terminal unjoined", r)
		}
	}
}
