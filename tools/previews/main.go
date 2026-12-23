// Command previews makes internal/cells/previews.bin, the samples shown in font menus.
// Usage: go run ./tools/previews
package main

import (
	"fmt"
	"os"
	"sync"

	"khmer-font/internal/cells"
	"khmer-font/internal/google"
)

func main() {
	names, err := google.List()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sources := make([]*cells.Source, len(names))
	var wait sync.WaitGroup
	limit := make(chan struct{}, 6)
	for i, name := range names {
		wait.Add(1)
		go func() {
			defer wait.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			data, _, err := google.Download(name)
			if err == nil {
				sources[i], err = cells.Open(data, 400)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "skipped", name+":", err)
			}
		}()
	}
	wait.Wait()
	var p cells.Previews
	count := 0
	for i, src := range sources {
		if src != nil {
			p.Add(names[i], src, cells.Sizes["normal"])
			count++
		}
	}
	for i, name := range names {
		if name == "Kantumruy Pro" && sources[i] != nil {
			for _, size := range []string{"small", "normal", "large"} {
				p.Add("size:"+size, sources[i], cells.Sizes[size])
			}
		}
	}
	if err := os.WriteFile("internal/cells/previews.bin", p.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(count, "fonts")
}
