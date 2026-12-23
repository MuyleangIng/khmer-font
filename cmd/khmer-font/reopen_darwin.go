package main

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"syscall"
)

var bundleID = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// canReopen reports whether we can restart the program this window belongs to.
func canReopen() bool {
	id := os.Getenv("__CFBundleIdentifier") // macOS sets it to the app that opened the window
	return bundleID.MatchString(id) && os.Getenv("SSH_CONNECTION") == "" && os.Getenv("TMUX") == ""
}

// reopen asks the app to quit, like Cmd+Q, and opens it again. The app still asks about
// unsaved work, and when the user says no there, nothing happens.
func reopen() error {
	if !canReopen() {
		return errors.New("cannot restart this program")
	}
	return reopenApp(os.Getenv("__CFBundleIdentifier"))
}

func reopenApp(id string) error {
	script := `
osascript -e "tell application id \"$1\" to quit" >/dev/null 2>&1 &
i=0
while [ $i -lt 240 ]; do
  sleep 0.5
  if [ "$(osascript -e "application id \"$1\" is running" 2>/dev/null)" = false ]; then
    sleep 0.5
    exec env -i HOME="$HOME" USER="$USER" LOGNAME="$LOGNAME" PATH=/usr/bin:/bin:/usr/sbin:/sbin open -b "$1"
  fi
  i=$((i + 1))
done`
	cmd := exec.Command("/bin/sh", "-c", script, "sh", id)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // outlives this window
	return cmd.Start()
}
