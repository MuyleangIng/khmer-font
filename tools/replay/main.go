// Command replay sends recorded program output through the converter, for tests.
// Usage: replay COLS ROWS WIDTHS FILE... writes FILE.out next to each file.
package main

import (
	"hash/fnv"
	"math/rand"
	"os"
	"strconv"

	"khmer-font/internal/screen"
)

func main() {
	cols, _ := strconv.Atoi(os.Args[1])
	rows, _ := strconv.Atoi(os.Args[2])
	for _, name := range os.Args[4:] {
		data, err := os.ReadFile(name)
		if err != nil {
			panic(err)
		}
		h := fnv.New64()
		h.Write(data)
		random := rand.New(rand.NewSource(int64(h.Sum64())))
		s := screen.New(cols, rows, os.Args[3])
		var out []byte
		for len(data) > 0 { // draw at random moments, as in real use
			n := min(len(data), 1+random.Intn(200))
			s.Write(data[:n])
			s.Flush()
			out = append(out, s.Take()...)
			data = data[n:]
		}
		os.WriteFile(name+".out", out, 0o644)
	}
}
