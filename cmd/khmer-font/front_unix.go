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
//
// macOS Terminal shows the program in front in the title of the window. There we leave the
// window's list of processes, so the title looks as it does without khmer-font. A guard
// stays behind for the warning.
type front struct {
	shell  int // group of the shell the terminal started, 0 when we cannot join it
	busy   bool
	hidden bool
	guard  *guard
}

// newFront finds out where we are. begin must follow once the inner shell runs.
func newFront() *front {
	f := &front{busy: true}
	sid, err := unix.Getsid(0)
	if err != nil || sid == os.Getpid() {
		return f
	}
	if runtime.GOOS == "darwin" && os.Getenv("TERM_PROGRAM") != "" {
		// Terminal starts "login", which starts the shell. Other terminals of macOS look at
		// names or prompt marks, so nothing is needed there.
		parent := os.Getppid()
		group, err := unix.Getpgid(parent)
		if other, e := unix.Getsid(parent); err != nil || e != nil || other != sid || os.Getenv("TERM_PROGRAM") != "Apple_Terminal" {
			return f
		}
		f.shell, f.hidden, f.guard = group, true, startGuard()
	} else {
		f.shell = sid
	}
	return f
}

func (f *front) begin() {
	if f.shell == 0 {
		return
	}
	signal.Ignore(syscall.SIGTTIN, syscall.SIGTTOU) // moving between groups would stop us
	if f.hidden {
		f.busy = false
		if f.join(f.shell) { // leave the window's list of processes
			unix.Setsid()
		}
	}
}

// show moves us in front or behind. It is called often and acts only on a change.
func (f *front) show(busy bool, program func() string) {
	if f.shell == 0 || busy == f.busy {
		return
	}
	f.busy = busy
	if f.hidden {
		name := ""
		if busy {
			name = program()
		}
		f.guard.show(name)
		return
	}
	group := f.shell
	if busy {
		group = 0 // a new group of our own
	}
	f.join(group)
}

func (f *front) join(group int) bool {
	if unix.Setpgid(0, group) != nil {
		f.shell = 0
		return false
	}
	unix.IoctlSetPointerInt(int(os.Stdin.Fd()), unix.TIOCSPGRP, unix.Getpgrp())
	return true
}

// busy reports whether the inner shell runs a program in the foreground.
func (c unixChild) busy() bool {
	group, err := unix.IoctlGetInt(int(c.File.Fd()), unix.TIOCGPGRP)
	return err == nil && group > 0 && group != c.cmd.Process.Pid
}
