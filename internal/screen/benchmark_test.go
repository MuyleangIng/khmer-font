package screen

import (
	"strings"
	"testing"
)

// Each line occupies 72 columns under the mac width rule. Pin the rule so
// the same input wraps the same way on every benchmark host.
func BenchmarkScreen(b *testing.B) {
	for _, tc := range []struct{ name, line string }{
		{"ASCII", strings.Repeat("hello ", 12)},
		{"Mixed", strings.Repeat("log: ខ្មែរ ", 8)},
		{"Khmer", strings.Repeat("ខ្មែរ ", 18)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			const rows = 40
			line := tc.line + "\r\n"
			page := strings.Repeat(line, rows-1)
			// Alternate the leading character on every row so each repaint
			// changes the whole screen without scrolling the last row.
			repaint := func(mark string) string {
				return "\x1b[H" + strings.Repeat(mark+line, rows-1) + mark + tc.line
			}
			alt := "\x1b[?1049h" + repaint("a")
			b.Run("Echo", func(b *testing.B) {
				// Change only the prompt on the last row.
				benchmarkFrames(b, 120, page, "\ra", "\rb")
			})
			b.Run("Unchanged", func(b *testing.B) {
				benchmarkFrames(b, 120, page, "", "")
			})
			// The main screen checks visual wrapping as Khmer arrives.
			// The alternate screen skips this check for the same input.
			row := "\x1b[20;1H"
			b.Run("MainRow", func(b *testing.B) {
				benchmarkFrames(b, 120, repaint("a"), row+"b"+tc.line, row+"a"+tc.line)
			})
			b.Run("EditorRow", func(b *testing.B) {
				benchmarkFrames(b, 120, alt, row+"b"+tc.line, row+"a"+tc.line)
			})
			b.Run("EditorPage", func(b *testing.B) {
				benchmarkFrames(b, 120, alt, repaint("b"), repaint("a"))
			})
			b.Run("Scroll1000", func(b *testing.B) {
				logs := strings.Repeat(line, 1000)
				benchmarkFrames(b, 120, page, logs, logs)
			})
		})
	}
}

// Exercise real wraps across stacked letters, word separators and punctuation.
func BenchmarkNarrowWrap(b *testing.B) {
	line := "ការអភិវឌ្ឍស្ត្រី៖ សូមចាប់ផ្តើមវាយ\u200bក្នុងប្រអប់ខាងក្រោម។ | លេខ ១២៣\r\n"
	logs := strings.Repeat(line, 100)
	benchmarkFrames(b, 24, logs, logs, logs)
}

// Measure one batch of program output through the emulator, excluding
// setup, the PTY, the flush timer and the terminal's own rendering.
func benchmarkFrames(b *testing.B, cols int, initial, first, second string) {
	s := New(cols, 40, "mac")
	s.Write([]byte(initial))
	s.Flush()
	s.Take()
	frames := [2][]byte{[]byte(first), []byte(second)}
	b.ReportAllocs()
	b.SetBytes(int64(len(first)))
	for i := 0; b.Loop(); i++ {
		s.Write(frames[i%2])
		s.Flush()
		s.Take()
	}
}
