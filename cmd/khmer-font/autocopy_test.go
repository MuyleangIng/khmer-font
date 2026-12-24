package main

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"khmer-font/internal/gnome"
	"khmer-font/internal/khmer"
)

func TestAutoCopySystem(t *testing.T) {
	for _, c := range [][3]string{
		{"darwin", "", "mac"},
		{"linux", "GNOME", "gnome"},
		{"linux", "ubuntu:GNOME", "gnome"},
		{"linux", "KDE", ""},
		{"linux", "", ""},
		{"windows", "", ""},
	} {
		if got := autoCopySystem(c[0], c[1]); got != c[2] {
			t.Errorf("%s %q: got %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestEditExtensions(t *testing.T) {
	for _, c := range []struct {
		list string
		on   bool
		want string
	}{
		{"@as []\n", true, "['me']"},
		{"['a', 'b']\n", true, "['a', 'b', 'me']"},
		{"['a', 'me', 'b']", true, "['a', 'b', 'me']"},
		{"['a', 'me', 'b']", false, "['a', 'b']"},
		{"['me']", false, "[]"},
	} {
		if got := editExtensions(c.list, "me", c.on); got != c.want {
			t.Errorf("%q %v: got %q, want %q", c.list, c.on, got, c.want)
		}
	}
}

func TestExtensionFiles(t *testing.T) {
	files := gnome.Files()
	if !strings.Contains(string(files["metadata.json"]), `"uuid": "`+gnome.UUID+`"`) {
		t.Error("metadata.json and UUID differ")
	}
	if len(files["extension.js"]) == 0 {
		t.Error("extension.js is empty")
	}
}

func TestAgentIsValidXML(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(string(agent("/Users/a & b <c>/khmer-font"))))
	var text strings.Builder
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if c, ok := token.(xml.CharData); ok {
			text.Write(c)
		}
	}
	if !strings.Contains(text.String(), "/Users/a & b <c>/khmer-font") {
		t.Error("the path of the program changed")
	}
}

func TestWatchClipboard(t *testing.T) {
	khmerText := "សួស្តី"
	pieces := string(khmer.Pieces([]rune(khmerText)[:1])) + string(khmer.Pieces([]rune(khmerText)[1:]))
	reads := []string{"hello", khmer.Decode(pieces), pieces, ""}
	var wrote []string
	tick := make(chan time.Time, len(reads))
	for range reads {
		tick <- time.Time{}
	}
	close(tick)
	watchClipboard(func() (string, error) {
		s := reads[0]
		reads = reads[1:]
		return s, nil
	}, func(s string) error { wrote = append(wrote, s); return nil }, tick)
	if len(wrote) != 1 || wrote[0] != khmer.Decode(pieces) {
		t.Errorf("wrote %q, want only the repaired text once", wrote)
	}
}

func TestAutoCopyOffRemovesTheExtension(t *testing.T) {
	a := &app{home: t.TempDir()}
	t.Setenv("PATH", t.TempDir()) // no gsettings: the real settings stay untouched
	if err := a.writeExtension(); err != nil {
		t.Fatal(err)
	}
	if !a.autoCopyOn() {
		t.Fatal("not on after writing the extension")
	}
	if err := a.autoCopyOff(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(filepath.Join(a.extensionDir(), "x"))); !os.IsNotExist(err) {
		t.Error("the extension folder is still there")
	}
}
