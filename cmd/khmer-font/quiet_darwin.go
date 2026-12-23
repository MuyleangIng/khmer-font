package main

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"
)

// Terminal asks before it closes a window in which programs run, and khmer-font always
// runs. Each Terminal profile has a list of programs that may be closed without asking
// (Settings > Profiles > Shell). We add khmer-font and the user's shell there. Terminal
// still asks when anything else is running, see guard_darwin.go.
const addQuiet = `on run argv
	set shellName to item 1 of argv
	set changed to {}
	tell application "Terminal"
		repeat with s in settings sets
			set oldList to clean commands of s
			copy oldList to newList
			if newList does not contain "khmer-font" then set end of newList to "khmer-font"
			if newList does not contain shellName then
				set end of newList to shellName
				set end of changed to name of s
			end if
			if newList is not oldList then set clean commands of s to newList
		end repeat
	end tell
	set AppleScript's text item delimiters to linefeed
	return changed as text
end run`

const removeQuiet = `on run argv
	set shellName to item 1 of argv
	tell application "Terminal"
		repeat with s in settings sets
			set oldList to clean commands of s
			set newList to {}
			set ours to argv contains ("profile:" & (name of s))
			repeat with c in oldList
				set c to contents of c
				if c is not "khmer-font" and not (ours and c is shellName) then set end of newList to c
			end repeat
			if newList is not oldList then set clean commands of s to newList
		end repeat
	end tell
end run`

// usesTerminal is false in tests, on servers and in other terminal programs.
func (a *app) usesTerminal() bool {
	u, err := user.Current()
	return err == nil && u.HomeDir == a.home && os.Getenv("TERM_PROGRAM") == "Apple_Terminal" && os.Getenv("SSH_CONNECTION") == ""
}

func appleScript(script string, args ...string) (string, error) {
	limit, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(limit, "osascript", append([]string{"-e", script}, args...)...).Output()
	return strings.TrimRight(string(out), "\n"), err
}

// closeQuietly lets Terminal close windows without a warning about khmer-font.
func (a *app) closeQuietly() error {
	if !a.usesTerminal() {
		return nil
	}
	name := filepath.Base(os.Getenv("SHELL"))
	changed, err := appleScript(addQuiet, name)
	if err != nil {
		return err
	}
	if changed != "" { // remember where we added the shell, to undo only that
		a.QuietShell = name
		a.QuietProfiles = append(a.QuietProfiles, strings.Split(changed, "\n")...)
	}
	return nil
}

func (a *app) undoCloseQuietly() error {
	if !a.usesTerminal() {
		return nil
	}
	args := []string{a.QuietShell}
	for _, p := range a.QuietProfiles {
		args = append(args, "profile:"+p)
	}
	_, err := appleScript(removeQuiet, args...)
	return err
}
