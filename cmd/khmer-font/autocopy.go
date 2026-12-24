package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"khmer-font/internal/gnome"
	"khmer-font/internal/khmer"
)

// "khmer-font copy --auto on" repairs Khmer as it is copied. A terminal puts the text on
// the clipboard itself, so khmer-font cannot do this from inside the window. On GNOME an
// extension does it, and also copies what is selected in a terminal. On a Mac a small
// background program watches the clipboard.

const agentName = "io.github.muyleanging.khmer-font.copy"

var errNoAutoCopy = errors.New("automatic copy works on GNOME and on a Mac. Here, copy and then type: khmer-font copy")

// autoCopySystem says which of the two ways this computer uses, or "".
func autoCopySystem(goos, desktop string) string {
	switch {
	case goos == "darwin":
		return "mac"
	case goos == "linux" && slices.ContainsFunc(strings.Split(desktop, ":"), func(d string) bool { return strings.EqualFold(d, "GNOME") }):
		return "gnome"
	}
	return ""
}

func (a *app) extensionDir() string {
	return filepath.Join(a.home, ".local", "share", "gnome-shell", "extensions", gnome.UUID)
}

func (a *app) agentFile() string {
	return filepath.Join(a.home, "Library", "LaunchAgents", agentName+".plist")
}

func (a *app) autoCopyOn() bool {
	for _, f := range []string{filepath.Join(a.extensionDir(), "extension.js"), a.agentFile()} {
		if _, err := os.Stat(f); err == nil {
			return true
		}
	}
	return false
}

func (a *app) copyCommand(args []string) error {
	if len(args) == 1 && args[0] == "--watch" { // started by the Mac, see agentFile
		watchClipboard(clipboard{readClipboard, writeClipboard, frontApp, isTerminalApp}, time.Tick(500*time.Millisecond))
		return nil
	}
	word := "status"
	if len(args) == 2 {
		word = args[1]
	}
	if len(args) == 0 || len(args) > 2 || args[0] != "--auto" || !slices.Contains([]string{"on", "off", "status"}, word) {
		return errors.New("use: khmer-font copy, or khmer-font copy --auto on | off | status")
	}
	system := autoCopySystem(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"))
	switch word {
	case "status":
		if a.autoCopyOn() {
			fmt.Println("Automatic copy is on.")
		} else {
			fmt.Println("Automatic copy is off. Turn it on with: khmer-font copy --auto on")
		}
		return nil
	case "off":
		if err := a.autoCopyOff(); err != nil {
			return err
		}
		fmt.Println("Automatic copy is off.")
		return nil
	}
	if system == "" {
		return errNoAutoCopy
	}
	if !a.installed() {
		return errors.New("set khmer-font up first, by typing: khmer-font")
	}
	if system == "mac" {
		if err := a.startAgent(); err != nil {
			return err
		}
		fmt.Println("Automatic copy is on. Khmer you copy is repaired within a second.")
		fmt.Println("To copy by selecting alone, turn that on in your terminal (iTerm2, kitty, Ghostty).")
		fmt.Println("macOS Terminal cannot do it: select, then press Cmd+C.")
		return nil
	}
	if err := a.writeExtension(); err != nil {
		return err
	}
	if err := enableExtension(true); err != nil {
		return fmt.Errorf("GNOME did not take the setting: %w", err)
	}
	fmt.Println("Automatic copy is on. Log out and in once, so GNOME can load it.")
	fmt.Println("Then select text in a terminal and paste it anywhere. No shortcut needed.")
	fmt.Println("Each selection in a terminal replaces what you copied before.")
	if out, err := exec.Command("gsettings", "get", "org.gnome.shell", "disable-user-extensions").Output(); err == nil && strings.TrimSpace(string(out)) == "true" {
		fmt.Println("! Extensions are switched off in GNOME. Turn them on in the Extensions app.")
	}
	return nil
}

func (a *app) autoCopyOff() error {
	if _, err := os.Stat(a.agentFile()); err == nil {
		exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), agentName)).Run()
		if err := os.Remove(a.agentFile()); err != nil {
			return err
		}
	}
	if _, err := os.Stat(a.extensionDir()); err == nil {
		if err := enableExtension(false); err != nil {
			fmt.Println("! GNOME setting not changed:", err)
		}
		if err := os.RemoveAll(a.extensionDir()); err != nil {
			return err
		}
	}
	return nil
}

// refreshAutoCopy brings an automatic copy that is on up to this version, after an update.
func (a *app) refreshAutoCopy() error {
	if _, err := os.Stat(a.agentFile()); err == nil {
		return a.startAgent()
	}
	if _, err := os.Stat(a.extensionDir()); err == nil {
		return a.writeExtension() // GNOME reads it at the next login
	}
	return nil
}

func (a *app) writeExtension() error {
	files := map[string][]byte{}
	for name, data := range gnome.Files() {
		files[filepath.Join(a.extensionDir(), name)] = data
	}
	return writeAll(files)
}

// enableExtension edits GNOME's list directly: "gnome-extensions enable" refuses an
// extension that the running GNOME has not seen yet.
func enableExtension(on bool) error {
	if on { // GNOME's list of switched off extensions wins over the list of those switched on
		if out, err := exec.Command("gsettings", "get", "org.gnome.shell", "disabled-extensions").Output(); err == nil && strings.Contains(string(out), "'"+gnome.UUID+"'") {
			list := editExtensions(string(out), gnome.UUID, false)
			if err := exec.Command("gsettings", "set", "org.gnome.shell", "disabled-extensions", list).Run(); err != nil {
				return err
			}
		}
	}
	out, err := exec.Command("gsettings", "get", "org.gnome.shell", "enabled-extensions").Output()
	if err != nil {
		return err
	}
	list := editExtensions(string(out), gnome.UUID, on)
	return exec.Command("gsettings", "set", "org.gnome.shell", "enabled-extensions", list).Run()
}

// editExtensions adds or removes a name in a list as gsettings prints it: ['a', 'b'] or @as [].
func editExtensions(list, name string, on bool) string {
	list = strings.TrimPrefix(strings.TrimSpace(list), "@as ")
	var items []string
	for _, item := range strings.Split(strings.Trim(list, "[]"), ",") {
		if item = strings.TrimSpace(item); item != "" && item != "'"+name+"'" {
			items = append(items, item)
		}
	}
	if on {
		items = append(items, "'"+name+"'")
	}
	return "[" + strings.Join(items, ", ") + "]"
}

func agent(program string) []byte {
	var path strings.Builder
	xml.EscapeText(&path, []byte(program))
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + agentName + `</string>
	<key>ProgramArguments</key>
	<array><string>` + path.String() + `</string><string>copy</string><string>--watch</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>ProcessType</key><string>Background</string>
</dict>
</plist>
`)
}

func (a *app) startAgent() error {
	if err := writeAll(map[string][]byte{a.agentFile(): agent(a.program())}); err != nil {
		return err
	}
	user := fmt.Sprintf("gui/%d", os.Getuid())
	exec.Command("launchctl", "bootout", user+"/"+agentName).Run() // the old one, if any
	var err error
	for range 10 { // bootout takes a moment to finish
		var out []byte
		if out, err = exec.Command("launchctl", "bootstrap", user, a.agentFile()).CombinedOutput(); err == nil {
			return nil
		}
		err = fmt.Errorf("launchctl: %w: %s", err, strings.TrimSpace(string(out)))
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// clipboard is what watchClipboard needs from the system.
type clipboard struct {
	read     func() (string, error)
	write    func(string) error
	front    func() string // the app in front, as a name for terminal
	terminal func(app string) bool
}

// watchClipboard repairs copied Khmer until tick is closed. It writes only when a terminal
// put pieces on the clipboard: Apple's SF Symbols are the same characters in other apps.
func watchClipboard(c clipboard, tick <-chan time.Time) {
	last, before := "", ""
	for range tick {
		app := c.front()
		if text, err := c.read(); err == nil && text != last {
			last = text
			// Who copies and changes the app at once is in the next app already.
			if fixed := khmer.DecodeCopied(text); fixed != text && (c.terminal(app) || c.terminal(before)) {
				if c.write(fixed) == nil {
					last = fixed
				}
			}
		}
		before = app
	}
}

// frontApp asks the Mac for the app in front. The answer is only a number for isTerminalApp.
func frontApp() string {
	out, _ := exec.Command("lsappinfo", "front").Output()
	return strings.TrimSpace(string(out))
}

func isTerminalApp(app string) bool {
	if app == "" {
		return false
	}
	out, _ := exec.Command("lsappinfo", "info", "-only", "bundleid", app).Output()
	_, id, _ := strings.Cut(strings.TrimSpace(string(out)), "=")
	return slices.Contains(terminalApps, strings.Trim(id, `"`))
}

// terminalApps are terminals, and editors with a terminal inside.
var terminalApps = []string{
	"com.apple.Terminal", "com.googlecode.iterm2", "net.kovidgoyal.kitty", "com.mitchellh.ghostty",
	"com.github.wez.wezterm", "org.alacritty", "dev.warp.Warp-Stable", "co.zeit.hyper", "org.tabby",
	"com.microsoft.VSCode", "com.microsoft.VSCodeInsiders", "com.vscodium", "com.todesktop.230313mzl4w4u92",
	"com.google.antigravity", "dev.zed.Zed",
}
