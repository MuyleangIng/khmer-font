package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"khmer-font/internal/screen"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestChangePath(t *testing.T) {
	for _, old := range []string{"", `C:\a`, `C:\a;%USERPROFILE%\b;`} {
		on := changePath(old, `C:\k`, true)
		if !strings.Contains(on, `C:\k`) || changePath(on, `c:\K`, true) != on {
			t.Errorf("%q became %q", old, on)
		}
		if off := changePath(on, `C:\k`, false); off != old {
			t.Errorf("%q came back as %q", old, off)
		}
	}
}

func TestTerminalAddOn(t *testing.T) {
	var v struct{ Profiles []profile }
	must(t, json.Unmarshal(terminalAddOn(`C:\a b\khmer-font.exe`, true), &v))
	if len(v.Profiles) != 4 || !strings.Contains(v.Profiles[1].CommandLine, "powershell.exe") {
		t.Errorf("%+v", v)
	}
}

func userPath(t *testing.T) string {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	must(t, err)
	defer key.Close()
	path, _, _ := key.GetStringValue("Path")
	return path
}

// TestInstallUpdateUninstall changes the real user settings, so it only runs on GitHub's
// throw-away computers.
func TestInstallUpdateUninstall(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("changes this computer")
	}
	before := userPath(t)
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "Local"))
	t.Setenv("APPDATA", filepath.Join(home, "Roaming"))
	must(t, os.MkdirAll(filepath.Dir(vscodeSettings(home)), 0o755))
	a, err := open()
	must(t, err)
	font := read(t, "../../internal/cells/testdata/KantumruyPro.ttf")
	r, b := a.files(defaultFont, false)
	must(t, writeAll(map[string][]byte{r: font, b: font}))
	a.On = true
	must(t, a.setup(false, readyText))
	key, err := registry.OpenKey(registry.CURRENT_USER, fontKey, registry.QUERY_VALUE)
	must(t, err)
	defer key.Close()
	path, _, err := key.GetStringValue(fontValue("Regular"))
	must(t, err)
	if _, err := os.Stat(path); err != nil {
		t.Error("the font is registered but missing")
	}
	must(t, a.size("large"))
	if next, _, _ := key.GetStringValue(fontValue("Regular")); next == path {
		t.Error("the size did not change the font")
	}
	if !strings.Contains(userPath(t), "khmer-font") {
		t.Error("PATH was not set")
	}

	program := read(t, a.program()) // the "new version" is this test program, which only prints
	program = append(program, 0)
	sum := fmt.Sprintf("%x", sha256.Sum256(program))
	packed := new(bytes.Buffer)
	z := gzip.NewWriter(packed)
	z.Write(program)
	z.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/checksums.txt" {
			fmt.Fprintf(w, "version 9.9.0\n%s  %s\n", sum, programFile())
			return
		}
		w.Write(packed.Bytes())
	}))
	defer server.Close()
	t.Setenv("KHMER_FONT_DOWNLOADS", server.URL)
	t.Setenv("KHMER_FONT_TEST", "program")
	must(t, a.update())
	if len(read(t, a.program())) != len(program) {
		t.Error("the program was not replaced")
	}

	must(t, a.uninstall(false))
	if _, _, err := key.GetStringValue(fontValue("Regular")); err == nil {
		t.Error("the font is still registered")
	}
	if _, err := os.Stat(fragment(home)); err == nil || a.installed() {
		t.Error("files were left behind")
	}
	if after := userPath(t); after != before {
		t.Errorf("PATH was %q and is now %q", before, after)
	}
}

func TestClipboard(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("changes the clipboard")
	}
	must(t, writeClipboard("ខ្មែរ 😀"))
	if got, err := readClipboard(); err != nil || got != "ខ្មែរ 😀" {
		t.Errorf("%q %v", got, err)
	}
}

// measure lets the console count some Khmer and compares it with our own count.
func measure() {
	rule := measureWidths(windows.Handle(os.Stdout.Fd()))
	var results []string
	for _, text := range []string{"កា", "កិ", "ក្រ", "ខ្មែរ", "ស្ត្រី", "កះ", "ក\u200b"} {
		s := screen.New(80, 5, rule)
		var ours string
		s.Reply = func(a string) { ours = a }
		s.Write([]byte(text + "\x1b[6n"))
		results = append(results, fmt.Sprintf("%+q ours %s windows %d", text, strings.Trim(ours, "\x1b[1;R"), cursorAfter(windows.Handle(os.Stdout.Fd()), text)+1))
	}
	fmt.Printf("rule=%s\r\n%s\r\n", rule, strings.Join(results, "\r\n"))
}

func TestMeasureKhmer(t *testing.T) {
	drawn, _ := session(t, nil, "measure")
	t.Logf("%q", drawn)
	if !strings.Contains(drawn, "rule=") {
		t.Fatal("nothing was measured")
	}
	found := regexp.MustCompile(`ours (\d+) windows (\d+)`).FindAllStringSubmatch(drawn, -1)
	if len(found) < 5 {
		t.Errorf("only %d results", len(found))
	}
	for _, m := range found {
		if m[1] != m[2] {
			t.Errorf("we count to column %s, Windows to %s", m[1], m[2])
		}
	}
}

func TestWidthsAreRemembered(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("KHMER_FONT_TEST", "converter")
	first := consoleWidths()
	if first != "windows" && first != "linux" && first != "mac" {
		t.Fatalf("rule %q", first)
	}
	files, _ := filepath.Glob(filepath.Join(dataDir(""), "widths-*"))
	if len(files) != 1 || string(read(t, files[0])) != first {
		t.Errorf("not remembered: %v", files)
	}
	t.Log("rule on this computer:", first)
}
