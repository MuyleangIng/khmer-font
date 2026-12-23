package screen

import (
	"strconv"
	"strings"
)

// Style is everything SGR and hyperlinks can set on a cell. Colors keep their SGR text.
type Style struct {
	fg, bg, ul string // for example "31" or "38;2;1;2;3"
	attrs      uint16 // bit n is SGR attribute n (1..9)
	under      string // underline style, for example "4:3"
	over       bool
	link       string // the whole OSC 8 parameter text
}

func (s Style) sgr() string {
	var b strings.Builder
	b.WriteString("\x1b[0")
	for n := 1; n <= 9; n++ {
		if s.attrs&(1<<n) != 0 {
			b.WriteByte(';')
			b.WriteString(strconv.Itoa(n))
		}
	}
	for _, p := range []string{s.under, s.fg, s.bg, s.ul} {
		if p != "" {
			b.WriteByte(';')
			b.WriteString(p)
		}
	}
	if s.over {
		b.WriteString(";53")
	}
	b.WriteByte('m')
	return b.String()
}

// apply updates the style from the parameters of one SGR sequence.
func (s *Style) apply(params string) {
	if params == "" {
		params = "0"
	}
	list := strings.Split(params, ";")
	for i := 0; i < len(list); i++ {
		p := list[i]
		main, sub, hasSub := strings.Cut(p, ":")
		n, _ := strconv.Atoi(main)
		switch {
		case n == 0:
			*s = Style{link: s.link}
		case n == 4:
			switch {
			case hasSub && sub == "0":
				s.under = ""
			default:
				s.under = p
			}
		case n == 21:
			s.under = "21"
		case n == 24:
			s.under = ""
		case n >= 1 && n <= 9:
			s.attrs |= 1 << n
		case n == 22:
			s.attrs &^= 1<<1 | 1<<2
		case n == 25:
			s.attrs &^= 1<<5 | 1<<6
		case n == 23 || n >= 27 && n <= 29:
			s.attrs &^= 1 << (n - 20)
		case n == 39:
			s.fg = ""
		case n == 49:
			s.bg = ""
		case n == 59:
			s.ul = ""
		case n == 53:
			s.over = true
		case n == 55:
			s.over = false
		case n == 38 || n == 48 || n == 58:
			text := p
			if !hasSub {
				end := i
				if i+1 < len(list) && list[i+1] == "5" {
					end = i + 2
				} else if i+1 < len(list) && list[i+1] == "2" {
					end = i + 4
				}
				if end == i || end >= len(list) {
					return
				}
				text = strings.Join(list[i:end+1], ";")
				i = end
			}
			switch n {
			case 38:
				s.fg = text
			case 48:
				s.bg = text
			default:
				s.ul = text
			}
		case n >= 30 && n <= 37 || n >= 90 && n <= 97:
			s.fg = p
		case n >= 40 && n <= 47 || n >= 100 && n <= 107:
			s.bg = p
		}
	}
}
