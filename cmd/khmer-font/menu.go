package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

var errStopped = errors.New("stopped")

// item is one line of a menu. sample is drawn after the name.
type item struct{ name, sample string }

// menu lets the user pick a line with the arrow keys. Typing letters searches.
func menu(title string, items []item, start int) (int, error) {
	in := int(os.Stdin.Fd())
	old, err := term.MakeRaw(in)
	if err != nil {
		return 0, errors.New("this menu needs a terminal window")
	}
	defer term.Restore(in, old)
	_, height, err := term.GetSize(in)
	if err != nil {
		height = 24
	}
	room := min(len(items), max(3, height-5))
	wide := 0
	for _, it := range items {
		wide = max(wide, utf8.RuneCountInString(it.name))
	}
	fmt.Printf("\x1b[1m%s\x1b[0m\r\n\x1b[?25l", title)
	defer fmt.Print("\x1b[?25h")
	query, pick, top := "", start, 0
	buf := make([]byte, 64)
	for {
		var found []int
		for i, it := range items {
			if strings.Contains(strings.ToLower(it.name), strings.ToLower(query)) {
				found = append(found, i)
			}
		}
		pick = max(0, min(pick, len(found)-1))
		top = max(pick-room+1, min(top, pick))
		for row := 0; row < room; row++ {
			fmt.Print("\r\x1b[K")
			if i := top + row; i < len(found) {
				it := items[found[i]]
				gap := strings.Repeat(" ", wide-utf8.RuneCountInString(it.name)+3)
				if i == pick {
					fmt.Printf("\x1b[1;36m> %s\x1b[0m%s%s", it.name, gap, it.sample)
				} else {
					fmt.Printf("  %s%s%s", it.name, gap, it.sample)
				}
			}
			fmt.Print("\r\n")
		}
		hint := "↑ ↓ move   Enter choose   Esc stop"
		if len(items) > 6 {
			hint += "   type to search"
		}
		if query != "" {
			hint = fmt.Sprintf("search: %s   (%d found)", query, len(found))
		}
		fmt.Printf("\r\x1b[K\x1b[2m%s\x1b[0m", hint)
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return 0, err
		}
		switch key := string(buf[:n]); key {
		case "\x1b[A", "\x1bOA":
			pick--
		case "\x1b[B", "\x1bOB":
			pick++
		case "\x1b[5~":
			pick -= room
		case "\x1b[6~":
			pick += room
		case "\r", "\n":
			if len(found) > 0 {
				// Replace the list with one line that shows the choice.
				fmt.Printf("\r\x1b[%dA\x1b[J\x1b[1;32m✓\x1b[0m %s \x1b[1;36m%s\x1b[0m\r\n", room+1, title, items[found[pick]].name)
				return found[pick], nil
			}
		case "\x7f", "\b":
			if query != "" {
				_, size := utf8.DecodeLastRuneInString(query)
				query, pick = query[:len(query)-size], 0
			}
		case "\x03", "\x1b":
			fmt.Print("\r\x1b[K")
			return 0, errStopped
		default:
			if key[0] >= ' ' && key[0] != 0x7f && len(items) > 6 {
				query, pick = query+key, 0
			}
		}
		fmt.Printf("\r\x1b[%dA", room)
	}
}

func choose(title string, start int, names ...string) (int, error) {
	items := make([]item, len(names))
	for i, n := range names {
		items[i].name = n
	}
	return menu(title, items, start)
}
