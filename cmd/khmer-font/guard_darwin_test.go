package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// What macOS Terminal would see in the window: only the shell, the guard, and a sign with
// the name of the program that runs. This uses a session of its own, not the Terminal app.
func TestTerminalSeesTheShell(t *testing.T) {
	home := t.TempDir()
	program := filepath.Join(home, "khmer-font")
	if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Skipf("cannot build: %s", out)
	}
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	t.Setenv("SSH_CONNECTION", "")
	started, err := startChild([]string{"/bin/bash", "-c", `unset KHMER_FONT_PID; "$0" start; read x`, program}, 80, 24)
	must(t, err)
	c := started.(unixChild)
	closed := false
	defer func() {
		if !closed {
			c.Close()
		}
	}()
	ready := make(chan bool, 1)
	go func() {
		buf, shown := make([]byte, 4096), ""
		for {
			n, err := c.Read(buf)
			if err != nil {
				return
			}
			if shown += string(buf[:n]); strings.Contains(shown, "$") {
				select {
				case ready <- true:
				default:
				}
			}
		}
	}()
	window := func() string {
		out, _ := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(c.cmd.Process.Pid)).Output()
		list, _ := exec.Command("ps", "-t", strings.TrimSpace(string(out)), "-o", "stat=,ucomm=").Output()
		var names []string
		for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
			if f := strings.Fields(line); len(f) == 2 && !strings.HasPrefix(f[0], "Z") {
				names = append(names, f[1])
			}
		}
		return strings.Join(names, " ")
	}
	expect := func(want string) {
		t.Helper()
		got := ""
		for i := 0; i < 60; i++ {
			if got = window(); got == want {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("the window shows %q, want %q", got, want)
	}
	expect("bash khmer-font")
	select { // a slow computer needs a moment until the shell can read what is typed
	case <-ready:
	case <-time.After(30 * time.Second):
		t.Fatal("the shell shows no prompt")
	}
	c.Write([]byte("sleep 3\r"))
	expect("bash khmer-font sleep")
	expect("bash khmer-font")
	c.Write([]byte("sleep 2; yes >/dev/null\r")) // the second one starts without a prompt between
	expect("bash khmer-font sleep")
	expect("bash khmer-font yes")
	c.Write([]byte("\x03"))
	expect("bash khmer-font")
	c.Write([]byte("sleep 60\r"))
	expect("bash khmer-font sleep")
	c.Hangup() // the window is closed
	closed = true
	for i := 0; ; i++ {
		out, _ := exec.Command("pgrep", "-f", home).Output()
		if len(out) == 0 {
			break
		}
		if i > 50 {
			t.Fatalf("still running after the window closed: %s", out)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if left, _ := filepath.Glob(filepath.Join(home, signFolder+"*")); len(left) > 0 {
		t.Errorf("files left behind: %v", left)
	}
	os.Remove(program)
}
