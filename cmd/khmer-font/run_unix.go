//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func shell() []string {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/sh"
	}
	if filepath.Base(sh) == "zsh" { // without this zsh shows Khmer vowels as <17d2>
		return []string{sh, "-o", "combiningchars", "-l"}
	}
	return []string{sh, "-l"}
}

func environment(terminal string) []string {
	env := append(os.Environ(), marks(terminal)...)
	if os.Getenv("LC_ALL") == "" && os.Getenv("LC_CTYPE") == "" && os.Getenv("LANG") == "" {
		lang := "C.UTF-8"
		if runtime.GOOS == "darwin" {
			lang = "en_US.UTF-8"
		}
		env = append(env, "LANG="+lang)
	}
	return env
}

type unixChild struct {
	*os.File
	cmd *exec.Cmd
}

func startChild(args []string, cols, rows int) (child, error) {
	tty, slave, err := pty.Open()
	if err != nil {
		return nil, err
	}
	defer slave.Close()
	pty.Setsize(tty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = environment(slave.Name())
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		tty.Close()
		return nil, err
	}
	return unixChild{tty, cmd}, nil
}

func (c unixChild) Resize(cols, rows int) error {
	return pty.Setsize(c.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (c unixChild) Wait() (int, error) {
	err := c.cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return exit.ExitCode(), nil
	}
	return 0, nil
}

// folder reads /proc, so it knows the answer on Linux and returns "" elsewhere.
func (c unixChild) folder() string {
	group, err := unix.IoctlGetInt(int(c.File.Fd()), unix.TIOCGPGRP)
	if err != nil || group <= 0 {
		return ""
	}
	dir, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", group))
	if err != nil {
		return ""
	}
	return dir
}

// Hangup tells the programs inside that their window closed, as a terminal does.
func (c unixChild) Hangup() {
	syscall.Kill(-c.cmd.Process.Pid, syscall.SIGHUP)
	c.File.Close()
}

func rawTerminal() (restore func(), err error) {
	in := int(os.Stdin.Fd())
	old, err := term.MakeRaw(in)
	if err != nil {
		return nil, err
	}
	return func() { term.Restore(in, old) }, nil
}

func readKeys(buf []byte) (int, error) { return os.Stdin.Read(buf) }

// movedBehind reports the short moment in which we change groups and may not read.
func movedBehind(err error) bool {
	if errors.Is(err, syscall.EIO) || errors.Is(err, syscall.EINTR) {
		time.Sleep(5 * time.Millisecond)
		return syscall.Getppid() != 1 // the window is gone
	}
	return false
}

func watchSize(changed func()) (stop func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGWINCH)
	t := time.NewTicker(200 * time.Millisecond) // the signal does not reach us when hidden
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-c:
			case <-t.C:
			case <-done:
				return
			}
			changed()
		}
	}()
	return func() { signal.Stop(c); t.Stop(); close(done) }
}

func readClipboard() (string, error) {
	switch {
	case runtime.GOOS == "darwin":
		return filter("", "pbpaste")
	case os.Getenv("WAYLAND_DISPLAY") != "":
		return filter("", "wl-paste", "-n")
	}
	return filter("", "xclip", "-o", "-selection", "clipboard")
}

func writeClipboard(text string) (err error) {
	switch {
	case runtime.GOOS == "darwin":
		_, err = filter(text, "pbcopy")
	case os.Getenv("WAYLAND_DISPLAY") != "":
		_, err = filter(text, "wl-copy")
	default:
		_, err = filter(text, "xclip", "-selection", "clipboard")
	}
	return err
}

func consoleWidths() string { return "" } // the system decides, see screen.New

func printWidths() {}
