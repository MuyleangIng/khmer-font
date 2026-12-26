//go:build !windows

package main

import "testing"

// Removing our block must not join the lines around it, or the shell file no longer parses.
func TestRemovingTheBlockKeepsLinesApart(t *testing.T) {
	block := blockFrom + "\nexport A=1\n" + blockTo
	for _, c := range [][2]string{
		{"above\n" + block + "\nbelow\n", "above\nbelow\n"},
		{"if true; then\n  x\nfi\n" + block + "\nexport B=2\n", "if true; then\n  x\nfi\nexport B=2\n"},
		{block + "\nbelow\n", "below\n"},
		{"above\n" + block, "above\n"},
		{"above\r\n" + block + "\r\nbelow\r\n", "above\r\nbelow\r\n"},
	} {
		if got := removeStartup(c[0]); got != c[1] {
			t.Errorf("from %q: got %q, want %q", c[0], got, c[1])
		}
	}
}
