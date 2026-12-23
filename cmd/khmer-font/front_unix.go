//go:build !windows

package main

import (
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

// Terminals ask before they close a window in which a program runs. GNOME Terminal, Xfce
// Terminal, Konsole and others look at which group of processes is in front: the shell they
// started, or something else. khmer-font would always look like "something else". So while
// the user is only at the prompt it joins the group of that first shell, and while a real
// program runs inside it stands in front on its own. The warning then tells the truth.
type front struct {
	shell int // group of the shell the terminal started, 0 when we cannot join it
	busy  bool
}

func newFront() *front {
	f := &front{busy: true}
	if runtime.GOOS == "darwin" && os.Getenv("TERM_PROGRAM") != "" {
		return f // the terminals of macOS look at names or prompt marks instead
	}
	if sid, err := unix.Getsid(0); err == nil && sid != os.Getpid() {
		f.shell = sid
		// Moving between groups would otherwise stop us.
		signal.Ignore(syscall.SIGTTIN, syscall.SIGTTOU)
	}
	return f
}

// show moves us in front or behind. It is called often and acts only on a change.
func (f *front) show(busy bool) {
	if f.shell == 0 || busy == f.busy {
		return
	}
	group := f.shell
	if busy {
		group = 0 // a new group of our own
	}
	if unix.Setpgid(0, group) != nil {
		f.shell = 0
		return
	}
	unix.IoctlSetPointerInt(int(os.Stdin.Fd()), unix.TIOCSPGRP, unix.Getpgrp())
	f.busy = busy
}

// busy reports whether the inner shell runs a program in the foreground.
func (c unixChild) busy() bool {
	group, err := unix.IoctlGetInt(int(c.File.Fd()), unix.TIOCGPGRP)
	return err == nil && group > 0 && group != c.cmd.Process.Pid
}
