package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	programName = "khmer-font.exe"
	fontKey     = `Software\Microsoft\Windows NT\CurrentVersion\Fonts`
)

func localDir(home string) string {
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		return dir
	}
	return filepath.Join(home, "AppData", "Local")
}

func dataDir(home string) string { return filepath.Join(localDir(home), "khmer-font") }

func vscodeSettings(home string) string {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		dir = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(dir, "Code", "User", "settings.json")
}

// start opens a shell with joined Khmer. If that fails the plain shell opens instead, so a
// window never stays closed because of us.
func start(args []string) (int, error) {
	code, err := run(args)
	if err == nil {
		return code, nil
	}
	fmt.Fprintln(os.Stderr, "khmer-font:", err)
	if len(args) == 0 {
		args = shell()
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

var (
	gdi32       = windows.NewLazySystemDLL("gdi32.dll")
	addFont     = gdi32.NewProc("AddFontResourceW")
	removeFont  = gdi32.NewProc("RemoveFontResourceW")
	sendMessage = user32.NewProc("SendMessageTimeoutW")
)

// tell informs open programs about a change.
func tell(message uintptr, about string) {
	const broadcast, abortIfHung = 0xFFFF, 2
	var text uintptr
	if about != "" {
		p, _ := windows.UTF16PtrFromString(about)
		text = uintptr(unsafe.Pointer(p))
	}
	sendMessage.Call(broadcast, message, 0, text, abortIfHung, 500, 0)
}

const fontChange, settingChange = 0x001D, 0x001A

func fontDir(home string) string {
	return filepath.Join(localDir(home), "Microsoft", "Windows", "Fonts")
}

func fontValue(style string) string {
	if style == "Bold" {
		return family + " Bold (TrueType)"
	}
	return family + " (TrueType)"
}

// installFonts installs for this user only, so no administrator is needed. Windows locks
// fonts in use, so every build gets its own file name and old files go when they can.
func installFonts(home string, fonts map[string][]byte) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, fontKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	var keep []string
	for style, data := range fonts {
		path := filepath.Join(fontDir(home), fmt.Sprintf("KhmerCells-%s-%08x.ttf", style, crc32.ChecksumIEEE(data)))
		keep = append(keep, path)
		if _, err := os.Stat(path); err != nil {
			if err := writeAll(map[string][]byte{path: data}); err != nil {
				return err
			}
		}
		if old, _, err := key.GetStringValue(fontValue(style)); err == nil && old != path {
			callPath(removeFont, old)
		}
		if err := key.SetStringValue(fontValue(style), path); err != nil {
			return err
		}
		callPath(addFont, path)
	}
	cleanFonts(home, keep)
	tell(fontChange, "")
	return nil
}

func callPath(proc *windows.LazyProc, path string) {
	if p, err := windows.UTF16PtrFromString(path); err == nil {
		proc.Call(uintptr(unsafe.Pointer(p)))
	}
}

func cleanFonts(home string, keep []string) {
	files, _ := filepath.Glob(filepath.Join(fontDir(home), "KhmerCells-*.ttf"))
	for _, f := range files {
		if !slices.Contains(keep, f) {
			os.Remove(f) // may still be open in a terminal
		}
	}
}

func removeFonts(home string) error {
	if key, err := registry.OpenKey(registry.CURRENT_USER, fontKey, registry.SET_VALUE|registry.QUERY_VALUE); err == nil {
		defer key.Close()
		for _, style := range []string{"Regular", "Bold"} {
			if path, _, err := key.GetStringValue(fontValue(style)); err == nil {
				callPath(removeFont, path)
				key.DeleteValue(fontValue(style))
			}
		}
	}
	cleanFonts(home, nil)
	tell(fontChange, "")
	return nil
}

// replaceProgram moves the running program aside, because Windows cannot overwrite it.
func replaceProgram(path string, data []byte) error {
	next := path + ".new"
	if err := os.WriteFile(next, data, 0o755); err != nil {
		return err
	}
	if err := removeProgram(path); err != nil {
		return err
	}
	return os.Rename(next, path)
}

func removeProgram(path string) error {
	if err := os.Remove(path); err == nil || os.IsNotExist(err) {
		return nil
	}
	temp, err := os.MkdirTemp("", "khmer-font-old") // Windows clears this folder itself
	if err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(temp, programName))
}

// fragment is the add-on file Windows Terminal reads. The user's own settings file is
// never changed.
func fragment(home string) string {
	return filepath.Join(localDir(home), "Microsoft", "Windows Terminal", "Fragments", "khmer-font", "khmer-font.json")
}

type profile struct {
	Updates     string            `json:"updates,omitempty"`
	GUID        string            `json:"guid,omitempty"`
	Name        string            `json:"name,omitempty"`
	CommandLine string            `json:"commandline,omitempty"`
	Font        map[string]string `json:"font"`
}

func terminalAddOn(program string, on bool) []byte {
	font := map[string]string{"face": "Cascadia Mono, " + family}
	quoted := `"` + program + `" start `
	list := []profile{{GUID: "{7b1d4f3a-52c8-4e0b-9d0e-6b686d657230}", Name: "Khmer", CommandLine: strings.TrimSpace(quoted), Font: font}}
	for _, p := range []struct{ guid, command string }{
		{"{61c54bbd-c2c6-5271-96e7-009a87ff44bf}", `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe`},
		{"{0caa0dad-35be-5f56-a8ff-afceeeaa6101}", `%SystemRoot%\System32\cmd.exe`},
		{"{574e775e-4f2a-5b96-ac1e-a2962a402336}", "pwsh.exe"},
	} {
		u := profile{Updates: p.guid, Font: font}
		if on {
			u.CommandLine = quoted + p.command
		}
		list = append(list, u)
	}
	data, _ := json.MarshalIndent(map[string]any{"profiles": list}, "", "  ")
	return data
}

func startsAlready(home string) bool {
	data, _ := os.ReadFile(fragment(home))
	return strings.Count(string(data), "commandline") > 1
}

func setStartup(home, program string, on bool) (bool, error) {
	if err := editPath(filepath.Dir(program), true); err != nil {
		return on, err
	}
	return on, writeAll(map[string][]byte{fragment(home): terminalAddOn(program, on)})
}

func clearStartup(home, program string) error {
	if err := os.RemoveAll(filepath.Dir(fragment(home))); err != nil {
		return err
	}
	return editPath(filepath.Dir(program), false)
}

// editPath adds or removes one folder in the user's PATH and keeps the rest as it is.
func editPath(dir string, add bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	old, kind, err := key.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	next := changePath(old, dir, add)
	if next == old {
		return nil
	}
	if kind == registry.SZ {
		err = key.SetStringValue("Path", next)
	} else {
		err = key.SetExpandStringValue("Path", next)
	}
	tell(settingChange, "Environment")
	return err
}

func changePath(old, dir string, add bool) string {
	var parts []string
	found := false
	for _, p := range strings.Split(old, ";") {
		if strings.EqualFold(strings.TrimRight(p, `\`), dir) {
			found = true
			if !add {
				continue
			}
		}
		parts = append(parts, p)
	}
	if add && !found {
		if old == "" {
			return dir
		}
		if strings.HasSuffix(old, ";") { // keep the ending, so removing gives back the same text
			return old + dir + ";"
		}
		return old + ";" + dir
	}
	return strings.Join(parts, ";")
}
