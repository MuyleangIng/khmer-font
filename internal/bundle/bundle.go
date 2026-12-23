// Package bundle holds free Khmer fonts, so choosing one needs no internet.
package bundle

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"io"
	"strings"
)

//go:embed fonts.zip
var data []byte

// Font describes one font in the bundle.
type Font struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	Popular bool   `json:"popular,omitempty"`
	Regular string `json:"regular"`
	Bold    string `json:"bold"`
	License string `json:"license"`
}

func file(name string) []byte {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	f, err := z.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return b
}

// List returns all fonts, the most popular first.
func List() (list []Font) {
	json.Unmarshal(file("index.json"), &list)
	return
}

// Get returns the files of a font, or nil when it is not in the bundle.
func Get(name string) (regular, bold []byte) {
	for _, f := range List() {
		if strings.EqualFold(f.Name, name) {
			return file(f.Regular), file(f.Bold)
		}
	}
	return nil, nil
}

// License returns the license text of a font.
func License(f Font) string { return string(file(f.License)) }
