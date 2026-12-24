package main

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"runtime"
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
	pieces := string(khmer.Pieces([]rune("សួ"))) + string(khmer.Pieces([]rune("ស្តី")))
	symbol := "\U00100202" // square.and.arrow.up in Apple's SF Symbols
	steps := []struct{ app, copied, want string }{
		{"terminal", "hello", "hello"},
		{"terminal", pieces, "សួស្តី"},
		{"terminal", "", "សួស្តី"}, // nothing new was copied
		{"terminal", pieces, "សួស្តី"},
		{"browser", "", "សួស្តី"},
		{"browser", symbol, symbol},
		{"terminal", "", symbol}, // still there after going back to the terminal
		{"terminal", "x", "x"},
		{"browser", pieces, "សួស្តី"}, // copied in the terminal, then changed the app at once
		{"browser", "y", "y"},
		{"browser", pieces, pieces},
	}
	board, writes, n := "", 0, -1
	check := func() {
		if n >= 0 && board != steps[n].want {
			t.Errorf("step %d: the clipboard holds %q, want %q", n, board, steps[n].want)
		}
	}
	tick := make(chan time.Time, len(steps))
	for range steps {
		tick <- time.Time{}
	}
	close(tick)
	watchClipboard(clipboard{
		read:  func() (string, error) { return board, nil },
		write: func(s string) error { board = s; writes++; return nil },
		front: func() string { // the first call of each round
			check()
			if n++; steps[n].copied != "" {
				board = steps[n].copied
			}
			return steps[n].app
		},
		terminal: func(app string) bool { return app == "terminal" },
	}, tick)
	check()
	if writes != 3 {
		t.Errorf("wrote %d times, want 3", writes)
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

func TestTurningOnUndoesSwitchedOff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script in place of gsettings")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$@\" >> '" + calls + "'\n[ $1 = get ] && echo \"['a', '" + gnome.UUID + "']\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "gsettings"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if err := enableExtension(true); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(calls)
	if !strings.Contains(string(log), "set org.gnome.shell disabled-extensions ['a']") {
		t.Errorf("still switched off:\n%s", log)
	}
}

// What the GNOME extension, the kitty shortcut and a paste use must keep a cut letter.
func TestCutLetterIsKept(t *testing.T) {
	cut := string(khmer.Pieces([]rune("សួ"))[1:])

	var d khmer.Decoder
	if got, _ := translateInput([]byte(cut), nil, &d); string(got) != "សួ" {
		t.Errorf("paste: got %q", got)
	}

	file := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(file, []byte(cut), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = in, write
	err = decode()
	os.Stdin, os.Stdout = oldIn, oldOut
	write.Close()
	out, _ := io.ReadAll(read)
	if err != nil || string(out) != "សួ" {
		t.Errorf("decode: got %q, %v", out, err)
	}
}
