//go:build !windows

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

// startWindow opens a shell as a terminal does, with the startup file that setup writes,
// types the lines, and returns everything the terminal got.
func startWindow(t *testing.T, program string, env []string, lines ...string) string {
	t.Helper()
	home := t.TempDir()
	rc := filepath.Join(home, "rc")
	must(t, os.WriteFile(rc, []byte(addStartup("PS1='ready> '\n", program, true)), 0o600))
	must(t, os.WriteFile(filepath.Join(home, ".bash_profile"), []byte("PS1='ready> '\n"), 0o600))
	for _, m := range append([]string{"HOME=" + home, "SHELL=/bin/bash", "TERM=xterm-256color", "TERM_PROGRAM=", "BASH_SILENCE_DEPRECATION_WARNING=1"}, env...) {
		name, value, _ := strings.Cut(m, "=")
		t.Setenv(name, value)
	}
	// startChild adds marks of its own, so env takes them away or replaces them again.
	script := `unset KHMER_FONT_ACTIVE KHMER_FONT_PID; `
	for _, m := range env {
		script += "export '" + m + "'; "
	}
	started, err := startChild([]string{"/bin/bash", "-c", script + `exec /bin/bash --rcfile "$0" -i`, rc}, 80, 24)
	must(t, err)
	c := started.(unixChild)
	defer func() { c.cmd.Process.Kill(); c.Close() }()
	seen := make(chan string, 256)
	go func() {
		defer close(seen)
		buf := make([]byte, 4096)
		for {
			n, err := c.Read(buf)
			seen <- string(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	all := ""
	for _, line := range append([]string{""}, append(lines, "echo the-$((10+1))-end", "exit")...) {
		if line != "" {
			c.Write([]byte(line + "\r"))
		}
		for limit, open := time.After(1500*time.Millisecond), true; open; {
			select {
			case part, ok := <-seen:
				all += part
				open = ok
			case <-limit:
				open = false
			}
		}
	}
	if !strings.Contains(all, "the-11-end") {
		t.Fatalf("the shell did not work: %q", all)
	}
	return all
}

func TestStartsInTheRightWindows(t *testing.T) {
	program := filepath.Join(t.TempDir(), "khmer-font")
	if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Skipf("cannot build: %s", out)
	}
	joined := func(s string) bool { return strings.ContainsRune(s, 0x10044F) } // first piece of ខ្មែ
	say := "echo ខ្មែរ"
	for name, env := range map[string][]string{
		"new window":                          nil,
		"mark of version 0.3.1":               {"KHMER_FONT_ACTIVE=1"},
		"mark of a window that is gone":       {"KHMER_FONT_ACTIVE=/dev/ttys999", "KHMER_FONT_PID=999999"},
		"mark of another window that is open": {"KHMER_FONT_ACTIVE=/dev/ttys999", "KHMER_FONT_PID=" + strconv.Itoa(os.Getppid()+1000000)},
	} {
		t.Run(name, func(t *testing.T) {
			if all := startWindow(t, program, env, say); !joined(all) {
				t.Errorf("Khmer is not joined: %q", all)
			}
		})
	}
	t.Run("a shell inside a shell", func(t *testing.T) {
		all := startWindow(t, program, nil, "'"+program+"' status | grep here", "bash --rcfile $HOME/rc -i", "'"+program+"' run; echo code-$?", say)
		if !strings.Contains(all, "true") || !strings.Contains(all, "already on") || !joined(all) {
			t.Errorf("%q", all)
		}
	})
}
