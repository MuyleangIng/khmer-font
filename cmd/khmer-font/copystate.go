package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"khmer-font/internal/gnome"
)

// runner runs a program and returns what it printed, so tests can stand in for the system.
type runner func(name string, args ...string) (string, error)

func output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C") // the words are read below
	out, err := cmd.Output()
	return string(out), err
}

const turnOnCopy = "khmer-font copy --auto on"

// copyState says whether automatic copy works, and if not, what to do about it.
func copyState(system string, on bool, run runner) string {
	switch {
	case system == "":
		return "not available on this system"
	case !on:
		return "off (turn on: " + turnOnCopy + ")"
	case system == "mac":
		if _, err := run("launchctl", "print", fmt.Sprintf("gui/%d/%s", os.Getuid(), agentName)); err != nil {
			return "on, but its program is not running (run: " + turnOnCopy + ")"
		}
		return "on"
	}
	if out, err := run("gsettings", "get", "org.gnome.shell", "disable-user-extensions"); err == nil && strings.TrimSpace(out) == "true" {
		return "on, but GNOME has all extensions switched off (see the Extensions app)"
	}
	if out, err := run("gsettings", "get", "org.gnome.shell", "disabled-extensions"); err == nil && strings.Contains(out, "'"+gnome.UUID+"'") {
		return "on, but switched off in GNOME (run: " + turnOnCopy + ")"
	}
	out, err := run("gnome-extensions", "info", gnome.UUID)
	if err != nil {
		return "on, but GNOME has not loaded it yet (log out and in)"
	}
	for _, line := range strings.Split(out, "\n") {
		state, found := strings.CutPrefix(strings.TrimSpace(line), "State: ")
		if found && state != "ACTIVE" && state != "ENABLED" { // GNOME 45 says ENABLED
			return "on, but not running: GNOME says " + state + " (log out and in)"
		}
	}
	return "on"
}

// offerAutoCopy asks once during setup, on the systems that can do it. A "no", or Esc,
// changes nothing, and a failure does not stop the setup.
func (a *app) offerAutoCopy() {
	system := autoCopySystem(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"))
	if system == "" || a.autoCopyOn() {
		return
	}
	title := "Copy by selecting text in a terminal? Each selection replaces what you copied before."
	if system == "mac" {
		title = "Repair Khmer by itself when you copy it from a terminal?"
	}
	if i, err := choose(title, 0, "No", "Yes"); err != nil || i != 1 {
		return
	}
	if err := a.copyCommand([]string{"--auto", "on"}); err != nil {
		fmt.Printf("! Automatic copy was not turned on: %v\n", err)
	}
}
