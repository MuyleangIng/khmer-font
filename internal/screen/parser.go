package screen

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type parser struct {
	state int
	buf   []byte // the sequence so far
	utf   []byte
}

const (
	ground = iota
	escape
	csi
	str // OSC, DCS, APC, PM or SOS, until ST or BEL
	strEscape
)

const maxSequence = 8 << 20 // images can be large

// Write feeds program output into the screen.
func (s *Screen) Write(data []byte) {
	for _, b := range data {
		s.feed(b)
	}
}

func (s *Screen) feed(b byte) {
	switch s.state {
	case str:
		switch {
		case b == 0x07:
			s.endString("\x07")
		case b == 0x1B:
			s.state = strEscape
		case b == 0x18 || b == 0x1A:
			s.state = ground
		case len(s.buf) < maxSequence:
			s.buf = append(s.buf, b)
		}
		return
	case strEscape:
		if b == '\\' {
			s.endString("\x1b\\")
			return
		}
		s.state = escape
		s.buf = s.buf[:0]
	}
	if s.state == ground && (b >= 0x80 || len(s.utf) > 0) {
		if len(s.utf) > 0 && b&0xC0 != 0x80 {
			s.utf = s.utf[:0]
			s.print(utf8.RuneError)
		} else {
			s.utf = append(s.utf, b)
			if utf8.FullRune(s.utf) {
				r, _ := utf8.DecodeRune(s.utf)
				s.utf = s.utf[:0]
				s.print(r)
			}
			return
		}
	}
	if b < 0x20 {
		s.control(b)
		return
	}
	switch s.state {
	case ground:
		if b != 0x7F {
			s.print(rune(b))
		}
	case escape:
		if len(s.buf) == 0 {
			switch b {
			case '[':
				s.state = csi
				return
			case ']', 'P', '_', '^', 'X':
				s.state = str
				s.buf = append(s.buf, b)
				return
			}
		}
		if b < 0x30 {
			s.buf = append(s.buf, b)
			return
		}
		s.state = ground
		s.esc(string(s.buf), b)
	case csi:
		if b >= 0x40 && b <= 0x7E {
			s.state = ground
			s.csi(string(s.buf), b)
		} else if len(s.buf) < 256 {
			s.buf = append(s.buf, b)
		}
	}
}

func (s *Screen) control(b byte) {
	s.printing = false
	if b != 0x08 && b != 0x0D && b != 0x1B {
		s.room = room{}
	}
	switch b {
	case 0x1B:
		s.state, s.buf = escape, s.buf[:0]
	case 0x18, 0x1A:
		s.state = ground
	case 0x07:
		s.out.WriteByte(b)
	case 0x08:
		if s.x > 0 {
			s.x--
		}
		s.pending = false
	case 0x09:
		s.tab(1)
	case 0x0A, 0x0B, 0x0C:
		s.lineFeed()
		if s.lnm {
			s.x = 0
		}
		s.pending = false
	case 0x0D:
		s.x, s.pending = 0, false
	case 0x0E:
		s.shift = 1
	case 0x0F:
		s.shift = 0
	}
}

func (s *Screen) tab(n int) {
	for ; n > 0 && s.x < s.cols-1; n-- {
		for s.x++; s.x < s.cols-1 && !s.tabs[s.x]; s.x++ {
		}
	}
	for ; n < 0 && s.x > 0; n++ {
		for s.x--; s.x > 0 && !s.tabs[s.x]; s.x-- {
		}
	}
}

func (s *Screen) esc(mid string, b byte) {
	if mid == "(" || mid == ")" {
		i := 0
		if mid == ")" {
			i = 1
		}
		s.graphics[i] = b == '0'
		return
	}
	if mid == "#" && b == '8' {
		for _, row := range s.rows {
			for x := range row {
				row[x] = Cell{"E", 1, Style{}}
			}
		}
		s.moveTo(0, 0)
	}
	if mid != "" {
		return
	}
	s.room = room{}
	switch b {
	case '7':
		s.saveCursor()
	case '8':
		s.restoreCursor()
	case 'D':
		s.lineFeed()
	case 'E':
		s.x = 0
		s.lineFeed()
	case 'M':
		if s.y == s.top {
			s.scrollDown(s.top, s.bottom, 1)
		} else if s.y > 0 {
			s.y--
		}
		s.pending = false
	case 'H':
		s.tabs[s.x] = true
	case '=', '>':
		s.pass("\x1b" + string(b))
	case 'c':
		s.setAlt(false, false)
		s.reset()
		s.pass("\x1bc")
		for i := range s.rows {
			s.rows[i] = newRow(s.cols, Style{})
		}
		s.moveTo(0, 0)
		s.Invalidate()
	}
}

func (s *Screen) reset() {
	s.style, s.graphics, s.shift = Style{}, [2]bool{}, 0
	s.wrap, s.originOn, s.insert, s.lnm, s.cursorOn = true, false, false, false, true
	s.clusters = false
	s.top, s.bottom, s.pending = 0, s.height-1, false
	s.save = saved{}
	s.resetTabs()
}

// pass sends something the converter does not handle to the terminal unchanged.
func (s *Screen) pass(seq string) {
	s.Flush()
	s.out.WriteString(seq)
}

func (s *Screen) endString(end string) {
	s.state = ground
	body := string(s.buf)
	if link, ok := strings.CutPrefix(body, "]8;"); ok {
		if strings.HasSuffix(link, ";") {
			link = ""
		}
		s.style.link = link
		return
	}
	s.pass("\x1b" + body + end)
	if body[0] == 'P' || body[0] == '_' { // an image may have moved the cursor
		s.sx, s.sy = -1, -1
	}
}

func (s *Screen) csi(body string, final byte) {
	i := strings.IndexFunc(body, func(r rune) bool { return r >= 0x20 && r <= 0x2F })
	mid := ""
	if i >= 0 {
		body, mid = body[:i], body[i:]
	}
	mark := ""
	if body != "" && body[0] >= '<' && body[0] <= '?' {
		mark, body = body[:1], body[1:]
	}
	whole := "\x1b[" + mark + body + mid + string(final)
	args := strings.Split(body, ";")
	arg := func(i, def int) int {
		if i < len(args) {
			if n, err := strconv.Atoi(args[i]); err == nil && n > 0 {
				return min(n, 1<<16)
			}
		}
		return def
	}
	n := arg(0, 1)
	if mark+mid != "" || !strings.ContainsRune("CDGHm", rune(final)) {
		s.room = room{}
	}
	if s.unsure {
		s.unsure, s.double = false, mark+mid == "" && final == 'H'
	}
	switch mark + mid {
	case "":
	case "?$":
		if final != 'p' || !s.answerMode(body) {
			s.pass(whole)
		}
		return
	case "?":
		switch final {
		case 'h', 'l':
			for _, a := range args {
				s.privateMode(a, final == 'h')
			}
		case 'J', 'K':
			s.csi(body, final)
		case 'n':
			if body == "6" {
				s.Reply(fmt.Sprintf("\x1b[?%d;%dR", s.reportY(), s.x+1))
			} else {
				s.pass(whole)
			}
		default:
			s.pass(whole)
		}
		return
	case "!":
		if final == 'p' {
			s.reset()
		}
		s.pass(whole)
		s.sVisible, s.sstyle = true, Style{}
		s.sx = -1
		return
	default:
		s.pass(whole)
		return
	}
	switch final {
	case 'A':
		s.moveRows(-n)
	case 'B', 'e':
		s.moveRows(n)
	case 'C', 'a':
		s.x, s.pending = min(s.x+n, s.cols-1), false
	case 'D':
		s.x, s.pending = max(s.x-n, 0), false
	case 'E':
		s.moveRows(n)
		s.x = 0
	case 'F':
		s.moveRows(-n)
		s.x = 0
	case 'G', '`':
		s.x, s.pending = clamp(n-1, 0, s.cols-1), false
	case 'H', 'f':
		s.moveTo(arg(1, 1)-1, n-1)
	case 'd':
		s.moveTo(s.x, n-1)
	case 'I':
		s.tab(n)
	case 'Z':
		s.tab(-n)
	case 'g':
		if arg(0, 0) == 3 {
			clearTabs := make([]bool, s.cols)
			s.tabs = clearTabs
		} else {
			s.tabs[s.x] = false
		}
	case 'J':
		s.pending = false
		switch arg(0, 0) {
		case 0:
			s.erase(s.y, s.x, s.cols)
			for y := s.y + 1; y < s.height; y++ {
				s.erase(y, 0, s.cols)
			}
		case 1:
			for y := 0; y < s.y; y++ {
				s.erase(y, 0, s.cols)
			}
			s.erase(s.y, 0, s.x+1)
		case 2:
			for y := 0; y < s.height; y++ {
				s.erase(y, 0, s.cols)
			}
		case 3:
			s.pass(whole)
		}
	case 'K':
		s.pending = false
		switch arg(0, 0) {
		case 0:
			s.erase(s.y, s.x, s.cols)
		case 1:
			s.erase(s.y, 0, s.x+1)
		case 2:
			s.erase(s.y, 0, s.cols)
		}
	case 'X':
		s.erase(s.y, s.x, s.x+n)
		s.pending = false
	case 'P', '@':
		row := s.rows[s.y]
		n = min(n, s.cols-s.x)
		s.split(s.y, s.x)
		if final == 'P' {
			s.split(s.y, s.x+n)
			copy(row[s.x:], row[s.x+n:])
			s.erase(s.y, s.cols-n, s.cols)
		} else {
			copy(row[s.x+n:], row[s.x:])
			s.fixWide(s.y, s.cols)
			for x := s.x; x < s.x+n; x++ {
				row[x] = blank(s.style)
			}
		}
		s.pending = false
	case 'L', 'M':
		if s.y >= s.top && s.y <= s.bottom {
			if final == 'L' {
				s.scrollDown(s.y, s.bottom, n)
			} else {
				s.scrollUp(s.y, s.bottom, n, false)
			}
			s.x, s.pending = 0, false
		}
	case 'S':
		s.scrollUp(s.top, s.bottom, n, true)
	case 'T':
		s.scrollDown(s.top, s.bottom, n)
	case 'b':
		for i := 0; i < min(n, s.cols*s.height) && s.last != ""; i++ {
			for _, r := range s.last {
				s.put(string(r), s.runeWidth(r))
			}
		}
	case 'm':
		s.style.apply(body)
	case 'r':
		top, bottom := arg(0, 1)-1, min(arg(1, s.height), s.height)-1
		if top < bottom {
			s.top, s.bottom = top, bottom
			s.moveTo(0, 0)
		}
	case 's':
		if body == "" { // with numbers it sets side margins, which we do not have
			s.saveCursor()
		}
	case 'u':
		s.restoreCursor()
	case 'h', 'l':
		for _, a := range args {
			switch a {
			case "4":
				s.insert = final == 'h'
			case "20":
				s.lnm = final == 'h'
			}
		}
	case 'n':
		switch body {
		case "5":
			s.Reply("\x1b[0n")
		case "6":
			s.Reply(fmt.Sprintf("\x1b[%d;%dR", s.reportY(), s.x+1))
		}
	default:
		s.pass(whole)
	}
}

// answerMode answers which private modes exist when the converter and not the terminal
// decides. The terminal may know more modes than we do, and programs would use them.
func (s *Screen) answerMode(mode string) bool {
	state := 0 // unknown
	switch mode {
	case "3", "69", "2048", "9001":
	case "2027":
		state = 2 // off
		if s.clusters {
			state = 1
		}
	default:
		return false
	}
	s.Reply(fmt.Sprintf("\x1b[?%s;%d$y", mode, state))
	return true
}

func (s *Screen) reportY() int {
	if s.originOn {
		return s.y - s.top + 1
	}
	return s.y + 1
}

func (s *Screen) privateMode(mode string, on bool) {
	switch mode {
	case "6":
		s.originOn = on
		s.moveTo(0, 0)
	case "7":
		s.wrap = on
	case "25":
		s.cursorOn = on
	case "47", "1047":
		s.setAlt(on, on)
	case "1048":
		if on {
			s.saveCursor()
		} else {
			s.restoreCursor()
		}
	case "1049":
		if on {
			s.saveCursor()
			s.setAlt(true, true)
		} else {
			s.setAlt(false, false)
			s.restoreCursor()
		}
	case "3", "69": // column modes would change the size behind our back
	case "9001": // Windows key records, which would hide pasted text from us
	case "2027":
		s.clusters = on
	case "2048": // we tell the program about a new size ourselves, after we changed ours
	default: // 2026 marks a whole frame: passing it on draws it at once
		if mode == "2004" {
			s.editing = on
			s.prompted = on
		}
		c := "l"
		if on {
			c = "h"
		}
		s.pass("\x1b[?" + mode + c)
	}
}
