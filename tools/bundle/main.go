// Command bundle makes internal/bundle/fonts.zip and internal/cells/previews.bin from the
// newest Google Fonts and the Khmer OS fonts.
// Usage: go run ./tools/bundle KHMEROS_FOLDER
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"khmer-font/internal/bundle"
	"khmer-font/internal/cells"
	"khmer-font/internal/google"
	"khmer-font/internal/web"
)

// popular fonts come first in the menu, in this order.
var popular = []string{"Kantumruy Pro", "Siemreap", "Noto Sans Khmer", "Khmer OS System", "Battambang", "Khmer OS", "Hanuman", "Moul"}

// The other Khmer OS fonts are the same designs as Siemreap, Battambang, ... on Google Fonts.
var khmerOS = map[string]string{"Khmer OS": "KhmerOS.ttf", "Khmer OS System": "KhmerOSsys.ttf", "Khmer OS Muol": "KhmerOSmuol.ttf", "Khmer OS Muol Light": "KhmerOSmuollight.ttf"}

type font struct {
	bundle.Font
	regular, bold, license []byte
	err                    error
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func license(name string) ([]byte, error) {
	slug := strings.ReplaceAll(strings.ToLower(name), " ", "")
	req, _ := http.NewRequest("GET", "https://raw.githubusercontent.com/google/fonts/main/ofl/"+slug+"/OFL.txt", nil)
	res, err := web.Get(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("no open font license found (%s)", res.Status)
	}
	return io.ReadAll(res.Body)
}

func main() {
	if len(os.Args) != 2 {
		check(fmt.Errorf("usage: bundle KHMEROS_FOLDER"))
	}
	names, err := google.List()
	check(err)
	var fonts []*font
	for _, n := range names {
		fonts = append(fonts, &font{Font: bundle.Font{Name: n, Source: "Google Fonts"}})
	}
	var wait sync.WaitGroup
	limit := make(chan struct{}, 6)
	for _, f := range fonts {
		wait.Add(1)
		go func() {
			defer wait.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			if f.license, f.err = license(f.Name); f.err == nil {
				f.regular, f.bold, f.err = google.Download(f.Name)
			}
		}()
	}
	wait.Wait()
	lgpl, err := os.ReadFile("internal/bundle/LICENSE-KhmerOS")
	check(err)
	for name, file := range khmerOS {
		data, err := os.ReadFile(filepath.Join(os.Args[1], file))
		check(err)
		fonts = append(fonts, &font{Font: bundle.Font{Name: name, Source: "Khmer OS"}, regular: data, bold: data, license: lgpl})
	}
	rank := func(f *font) int {
		if i := slices.Index(popular, f.Name); i >= 0 {
			return i
		}
		return len(popular)
	}
	slices.SortFunc(fonts, func(a, b *font) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})

	var out bytes.Buffer
	z := zip.NewWriter(&out)
	add := func(name string, data []byte) {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		check(err)
		_, err = w.Write(data)
		check(err)
	}
	var index []bundle.Font
	var p cells.Previews
	slug := regexp.MustCompile(`[^a-z]+`)
	total := 0
	for _, f := range fonts {
		var src *cells.Source
		if f.err == nil {
			src, f.err = cells.Open(f.regular, 400)
		}
		if f.err == nil && len(f.regular) > 1<<20 {
			// Too big to carry along. It keeps its preview and is downloaded when chosen.
			p.Add(f.Name, src, cells.Sizes["normal"])
			f.err = fmt.Errorf("%d KB is too big, stays a download", len(f.regular)>>10)
		}
		if f.err != nil {
			fmt.Println("left out", f.Name+":", f.err)
			continue
		}
		base := slug.ReplaceAllString(strings.ToLower(f.Name), "-")
		f.Popular, f.Regular, f.Bold, f.License = rank(f) < len(popular), base+"-regular.ttf", base+"-bold.ttf", base+"-license.txt"
		add(f.Regular, f.regular)
		if bytes.Equal(f.regular, f.bold) {
			f.Bold = f.Regular
		} else {
			add(f.Bold, f.bold)
		}
		if f.Source == "Khmer OS" {
			f.License = "khmer-os-license.txt"
		} else {
			add(f.License, f.license)
		}
		total += len(f.regular) + len(f.bold)
		index = append(index, f.Font)
		p.Add(f.Name, src, cells.Sizes["normal"])
		if f.Name == popular[0] {
			for _, size := range []string{"small", "normal", "large"} {
				p.Add("size:"+size, src, cells.Sizes[size])
			}
		}
	}
	add("khmer-os-license.txt", lgpl)
	list, _ := json.MarshalIndent(index, "", " ")
	add("index.json", list)
	check(z.Close())
	check(os.WriteFile("internal/bundle/fonts.zip", out.Bytes(), 0o644))
	check(os.WriteFile("internal/cells/previews.bin", p.Bytes(), 0o644))
	fmt.Printf("%d fonts, %d KB of files, %d KB zipped\n", len(index), total/1024, out.Len()/1024)
}
