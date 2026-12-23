package screen

import (
	"fmt"
	"strings"
	"testing"
)

// One frame of an editor in a large window that scrolls by one line.
func BenchmarkEditorFrame(b *testing.B) {
	for name, text := range map[string]string{"khmer": "ការអភិវឌ្ឍស្ត្រី កម្ពុជា ", "latin": "const value = compute(a, b); "} {
		b.Run(name, func(b *testing.B) {
			s := New(240, 70, "mac")
			s.Write([]byte("\x1b[?1049h\x1b[?2027h"))
			line := strings.Repeat(text, 7)
			var frames [2][]byte
			for f := range frames {
				var all strings.Builder
				for y := range 70 {
					fmt.Fprintf(&all, "\x1b[%d;1H\x1b[38;2;120;90;200m%4d \x1b[38;2;90;200;120m%s\x1b[K", y+1, y+f, line)
				}
				frames[f] = []byte(all.String())
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				s.Write(frames[i%2])
				s.Flush()
				s.Take()
			}
		})
	}
}

// A key press changes one row; the others stay.
func BenchmarkEditorKey(b *testing.B) {
	s := New(240, 70, "mac")
	s.Write([]byte("\x1b[?1049h\x1b[?2027h"))
	for y := range 70 {
		s.Write(fmt.Appendf(nil, "\x1b[%d;1H%s", y+1, strings.Repeat("ការអភិវឌ្ឍស្ត្រី កម្ពុជា ", 7)))
	}
	s.Flush()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		s.Write(fmt.Appendf(nil, "\x1b[35;20H%d", i%10))
		s.Flush()
		s.Take()
	}
}
