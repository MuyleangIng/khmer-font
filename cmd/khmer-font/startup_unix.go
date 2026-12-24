//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	blockFrom = "# >>> khmer-font >>>"
	blockTo   = "# <<< khmer-font <<<"
)

const programName = "khmer-font"

func dataDir(home string) string { return filepath.Join(home, ".local", "share", "khmer-font") }

// start is used by the startup file: success means the inner shell ran and ended.
func start(args []string) (int, error) {
	if cannotDraw(os.Getenv) != "" || inside() {
		return 1, nil // quietly continue with the normal shell
	}
	if _, err := run(args); err != nil {
		return 1, err
	}
	return 0, nil
}

func fontDir(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Fonts")
	}
	return filepath.Join(home, ".local", "share", "fonts")
}

func vscodeSettings(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "Code", "User", "settings.json")
	}
	return filepath.Join(home, ".config", "Code", "User", "settings.json")
}

func fontFile(home, style string) string {
	return filepath.Join(fontDir(home), "KhmerCells-"+style+".ttf")
}

func installFonts(home string, fonts map[string][]byte) error {
	files := map[string][]byte{}
	for style, data := range fonts {
		files[fontFile(home, style)] = data
	}
	defer refreshFonts()
	return writeAll(files)
}

func removeFonts(home string) error {
	for _, style := range []string{"Regular", "Bold"} {
		if err := os.Remove(fontFile(home, style)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	refreshFonts()
	return nil
}

func refreshFonts() {
	if runtime.GOOS != "darwin" {
		exec.Command("fc-cache", "-f").Run()
	}
}

func replaceProgram(path string, data []byte) error { return replaceFile(path, data, 0o755) }

func removeProgram(string) error { return nil } // a running program can simply be deleted

func startsAlready(home string) bool {
	data, _ := os.ReadFile(startupFile(home))
	return strings.Contains(string(data), "khmer-font' start")
}

func setStartup(home, program string, on bool) (bool, error) {
	rc := startupFile(home)
	if rc == "" {
		fmt.Printf("! Your shell is not zsh, bash or fish. Start it yourself with: %s run\n", program)
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(rc), 0o755); err != nil {
		return on, err
	}
	add := addStartup
	if filepath.Base(rc) == "config.fish" {
		add = addFishStartup
	}
	_, err := editFile(rc, func(s string) (string, error) { return add(s, program, on), nil })
	return on, err
}

func clearStartup(home, _ string) error {
	rc := startupFile(home)
	if _, err := os.Stat(rc); err != nil {
		return nil
	}
	_, err := editFile(rc, func(s string) (string, error) { return removeStartup(s), nil })
	return err
}

// startupFile returns the file the user's shell reads, or "" for shells we do not know.
func startupFile(home string) string {
	switch filepath.Base(os.Getenv("SHELL")) {
	case "zsh":
		if dir := os.Getenv("ZDOTDIR"); dir != "" {
			return filepath.Join(dir, ".zshrc")
		}
		return filepath.Join(home, ".zshrc")
	case "bash":
		if runtime.GOOS == "darwin" { // Terminal opens login shells
			return filepath.Join(home, ".bash_profile")
		}
		return filepath.Join(home, ".bashrc")
	case "fish":
		return filepath.Join(home, ".config", "fish", "config.fish")
	}
	return ""
}

var startup = regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(blockFrom) + `.*?^` + regexp.QuoteMeta(blockTo) + `\r?\n?`)

func removeStartup(s string) string { return startup.ReplaceAllString(s, "") }

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func addFishStartup(s, program string, on bool) string {
	block := blockFrom + "\nset -gx PATH $PATH " + quote(filepath.Dir(program)) + "\n"
	if on {
		block += `if status is-interactive; and test -t 0; and test -t 1; and test "$KHMER_FONT_ACTIVE" != (tty); and test -x ` + quote(program) +
			"\n  " + quote(program) + " start; and exit; or stty sane\nend\n"
	}
	return block + blockTo + "\n" + removeStartup(s)
}

// addStartup puts our block first, so the outer shell does not load everything twice.
// It makes the khmer-font command available and, when on is set, joins Khmer in every new
// window. If the converter cannot start, the normal shell continues.
func addStartup(s, program string, on bool) string {
	block := blockFrom + "\nexport PATH=\"$PATH\":" + quote(filepath.Dir(program)) + "\n"
	if on {
		block += `if [ -t 0 ] && [ -t 1 ] && [ "$KHMER_FONT_ACTIVE" != "$(tty)" ] && [ -z "$ZSH_EXECUTION_STRING$BASH_EXECUTION_STRING" ] && [ -x ` + quote(program) + " ]; then\n" +
			"  case $- in *i*) " + quote(program) + " start && exit; stty sane ;; esac\nfi\n"
	}
	return block + blockTo + "\n" + removeStartup(s)
}
