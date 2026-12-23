package main

import (
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	for _, c := range []struct{ env, system, name string }{
		{"TERM_PROGRAM=Apple_Terminal", "darwin", "Terminal"},
		{"TERM_PROGRAM=vscode", "windows", "VS Code"},
		{"TERM_PROGRAM=iTerm.app", "darwin", "iTerm2"},
		{"TERM_PROGRAM=tmux", "linux", "tmux and your terminal"},
		{"WT_SESSION=1", "windows", "Windows Terminal"},
		{"VTE_VERSION=7600", "linux", "your terminal"},
		{"KITTY_WINDOW_ID=1", "linux", "kitty"},
		{"SSH_CONNECTION=x", "linux", "the terminal on your own computer"},
		{"XTERM_VERSION=XTerm(398)", "linux", "with another terminal"},
		{"TERM=linux", "linux", "with another terminal"},
		{"", "windows", "your terminal"},
		{"", "linux", "your terminal"},
	} {
		key, value, _ := strings.Cut(c.env, "=")
		g := detect(func(k string) string {
			if k == key {
				return value
			}
			return ""
		}, c.system)
		if g.name != c.name || len(g.steps) < 2 {
			t.Errorf("%q on %s: %+v", c.env, c.system, g)
		}
		if all := strings.Join(g.steps, " "); c.system != "darwin" && strings.Contains(all, "Cmd+Q") {
			t.Errorf("%q on %s shows a Mac key", c.env, c.system)
		}
	}
}
