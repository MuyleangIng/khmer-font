//go:build !windows

package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const oldRC = "alias hi=\"echo hi\"\n"

// tempApp works in an empty home folder and never touches the real one.
func tempApp(t *testing.T) *app {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("ZDOTDIR", "")
	t.Setenv("XDG_DATA_HOME", "")
	must(t, os.MkdirAll(filepath.Join(home, ".config", "nvim"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".zshrc"), []byte(oldRC), 0o600))
	must(t, os.MkdirAll(filepath.Dir(vscodeSettings(home)), 0o755))
	must(t, os.WriteFile(vscodeSettings(home), []byte("{\n    \"editor.fontSize\": 13\n}\n"), 0o644))
	a, err := open()
	must(t, err)
	if a.home != home {
		t.Fatal("not in the temporary home")
	}
	font := read(t, "../../internal/cells/testdata/KantumruyPro.ttf")
	for _, name := range []string{defaultFont, "Battambang"} { // already downloaded, so no internet is needed
		r, b := a.files(name, false)
		must(t, writeAll(map[string][]byte{r: font, b: font}))
	}
	must(t, a.setup(false, readyText))
	return a
}

func TestChooseFontSizeAndOwnFile(t *testing.T) {
	a := tempApp(t)
	installed := fontFile(a.home, "Regular")
	normal := read(t, installed)
	must(t, a.size("large"))
	if bytes.Equal(normal, read(t, installed)) {
		t.Error("the size did not change the font")
	}
	must(t, a.font("battambang"))
	if a.size("huge") == nil {
		t.Error("an unknown size must be refused")
	}
	mine := filepath.Join(a.home, "mine.ttf")
	must(t, os.WriteFile(mine, read(t, "../../internal/cells/testdata/KantumruyPro.ttf"), 0o644))
	must(t, a.add([]string{mine}))
	must(t, os.Remove(mine)) // we keep our own copy
	again, err := open()
	must(t, err)
	if !again.Own || again.Size != "large" || len(again.own()) != 1 {
		t.Errorf("choices were not kept: %+v", again.config)
	}
	must(t, again.size("small"))
	must(t, os.WriteFile(mine, []byte("not a font"), 0o644))
	if again.add([]string{mine}) == nil || !again.Own {
		t.Error("a bad file must be refused and change nothing")
	}
}

func TestOnOffAndUninstall(t *testing.T) {
	a := tempApp(t)
	rc := filepath.Join(a.home, ".zshrc")
	if s := string(read(t, neovimPlugin(a.home))); !strings.Contains(s, a.path("widths.txt")) {
		t.Error("the Neovim plugin does not know its table")
	}
	read(t, a.path("widths.txt"))
	must(t, a.toggle(true))
	if s := string(read(t, rc)); !strings.Contains(s, " start && exit") || !strings.HasSuffix(s, oldRC) {
		t.Errorf("on wrote %q", s)
	}
	must(t, a.toggle(false))
	if s := string(read(t, rc)); strings.Contains(s, " start && exit") || !strings.Contains(s, "PATH") {
		t.Errorf("off wrote %q", s)
	}
	must(t, a.uninstall(false))
	if s := string(read(t, rc)); s != oldRC {
		t.Errorf("uninstall left %q", s)
	}
	if info, _ := os.Stat(rc); info.Mode().Perm() != 0o600 {
		t.Error("file permissions changed")
	}
	if strings.Contains(string(read(t, vscodeSettings(a.home))), family) {
		t.Error("VS Code still has the font")
	}
	if _, err := os.Stat(neovimPlugin(a.home)); err == nil {
		t.Error("the Neovim plugin was left behind")
	}
	if list, _ := filepath.Glob(filepath.Join(fontDir(a.home), "KhmerCells*")); len(list) > 0 || a.installed() {
		t.Error("files were left behind")
	}
}

func TestSetupWithLockedSettings(t *testing.T) {
	a := tempApp(t)
	locked := filepath.Join(a.home, "locked")
	must(t, os.Mkdir(locked, 0o500))
	t.Setenv("ZDOTDIR", locked)
	if os.WriteFile(filepath.Join(locked, "x"), nil, 0o600) == nil {
		t.Skip("this user can write everywhere")
	}
	a.On = true
	must(t, a.setup(false, readyText))
	if a.On {
		t.Error("it cannot start by itself")
	}
}

func TestUpdate(t *testing.T) {
	a := tempApp(t)
	program := []byte("#!/bin/sh\necho \"$@\" > \"$HOME/ran\"\n")
	sum := fmt.Sprintf("%x", sha256.Sum256(program))
	packed := new(bytes.Buffer)
	z := gzip.NewWriter(packed)
	z.Write(program)
	z.Close()
	list := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/checksums.txt" && list != "":
			fmt.Fprint(w, list)
		case r.URL.Path == "/"+programFile()+".gz":
			w.Write(packed.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("KHMER_FONT_DOWNLOADS", server.URL)
	before := read(t, a.program())
	same := func() bool { return bytes.Equal(before, read(t, a.program())) }

	if a.update() == nil || !same() {
		t.Error("nothing is published, so update must stop")
	}
	was := version
	version = "0.4.1"
	defer func() { version = was }()
	list = "version 0.4.1\n" + sum + "  " + programFile() + "\n"
	if must(t, a.update()); !same() {
		t.Error("the newest version was replaced")
	}
	list = "version 0.4.0\n" + sum + "  " + programFile() + "\n"
	if must(t, a.update()); !same() {
		t.Error("the update went back to an older version")
	}
	list = "version 9.9.0\n" + strings.Repeat("0", 64) + "  " + programFile() + "\n"
	if a.update() == nil || !same() {
		t.Error("a damaged download must be refused")
	}
	list = "version 9.9.0\n" + sum + "  " + programFile() + "\n"
	must(t, a.update())
	if !bytes.Equal(program, read(t, a.program())) || string(read(t, filepath.Join(a.home, "ran"))) != "setup --updated\n" {
		t.Error("the new version was not installed and started")
	}
	t.Setenv("KHMER_FONT_DOWNLOADS", "http://example.com")
	if a.update() == nil {
		t.Error("unsafe addresses must be refused")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.4.1", "0.4.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.99.99", true}, {"0.4.1", "0.4.1", false}, {"0.4.0", "0.4.1", false}, {"0.4.1", "dev", true}, {"", "0.4.1", false}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%q, %q) is %t", c.a, c.b, !c.want)
		}
	}
}
