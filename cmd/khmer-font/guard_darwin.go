package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// macOS Terminal looks at the names of the processes in a window before it closes it, and
// shows the newest one in the title. It cannot see programs that run inside khmer-font, so
// it would close them without asking. The guard is a small process that stays in the
// window for that. While a program runs inside, the guard keeps a sign with the name of
// that program in the window, so the title and the question are the same as always.
const signFolder = ".sign"

type guard struct{ tell io.WriteCloser }

// startGuard runs before the inner shell, so the title shows the shell.
func startGuard() *guard {
	self, err := os.Executable()
	if err != nil {
		return nil
	}
	cmd, tell, err := inWindow(self, "guard")
	if err != nil {
		return nil
	}
	go cmd.Wait()
	return &guard{tell}
}

// inWindow starts this program under the name of the file, waiting for our words.
func inWindow(file string, args ...string) (*exec.Cmd, *os.File, error) {
	hear, tell, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer hear.Close()
	cmd := exec.Command(file, args...)
	cmd.Stdin = hear
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		tell.Close()
		return nil, nil, err
	}
	return cmd, tell, nil
}

// show names the program that runs inside, or "" at the prompt.
func (g *guard) show(program string) {
	if g != nil {
		io.WriteString(g.tell, strings.ReplaceAll(program, "\n", "")+"\n")
	}
}

// runGuard ends together with khmer-font, because its input ends then.
func runGuard(args []string) {
	if len(args) > 0 { // we are the sign, and no longer need our file
		if self, err := os.Executable(); err == nil && strings.HasPrefix(filepath.Base(filepath.Dir(self)), signFolder) {
			os.RemoveAll(filepath.Dir(self))
		}
		io.Copy(io.Discard, os.Stdin)
		return
	}
	var sign *exec.Cmd
	var hold *os.File
	take := func() {
		if sign != nil {
			hold.Close()
			sign.Process.Kill()
			sign.Wait()
			os.RemoveAll(filepath.Dir(sign.Path)) // if it had no time to do that
			sign = nil
		}
	}
	defer take()
	words := bufio.NewScanner(os.Stdin)
	for words.Scan() {
		take()
		if name := filepath.Base(words.Text()); words.Text() != "" && name != "." && name != "/" {
			sign, hold = putSign(name)
		}
	}
}

func putSign(name string) (*exec.Cmd, *os.File) {
	self, err := os.Executable()
	if err != nil {
		return nil, nil
	}
	dir, err := os.MkdirTemp(filepath.Dir(self), signFolder)
	if err != nil {
		return nil, nil
	}
	file := filepath.Join(dir, name)
	if err = os.Link(self, file); err != nil {
		os.RemoveAll(dir)
		return nil, nil
	}
	cmd, hold, err := inWindow(file, "guard", "sign")
	if err != nil {
		os.RemoveAll(dir)
		return nil, nil
	}
	return cmd, hold
}

// program names what runs in the foreground of the inner shell.
func (c unixChild) program() string {
	group, err := unix.IoctlGetInt(int(c.File.Fd()), unix.TIOCGPGRP)
	if err != nil {
		return unknownProgram
	}
	name := unknownProgram
	if p, err := unix.SysctlKinfoProc("kern.proc.pid", group); err == nil {
		if n := unix.ByteSliceToString(p.Proc.P_comm[:]); n != "" {
			name = n
		}
	}
	return name
}
