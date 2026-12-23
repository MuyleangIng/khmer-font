//go:build !windows

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// inFront tells what a terminal sees: is a program in front of the shell it started?
func inFront(t *testing.T, c unixChild) bool {
	t.Helper()
	group, err := unix.IoctlGetInt(int(c.File.Fd()), unix.TIOCGPGRP)
	must(t, err)
	return group != c.cmd.Process.Pid
}

func TestTerminalAsksOnlyWhenBusy(t *testing.T) {
	self, err := os.Executable()
	must(t, err)
	for name, outer := range map[string][]string{
		"startup file":      {"/bin/sh", "-c", `"$0" start; echo outer-continues; read x`, self},
		"typed by the user": {"/bin/bash", "--norc", "--noprofile", "-i"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("SHELL", "/bin/sh")
			t.Setenv("PS1", "ready> ")
			t.Setenv("TERM", "xterm-256color")
			t.Setenv("TERM_PROGRAM", "")
			t.Setenv("KHMER_FONT_TEST", "outer")
			t.Setenv("BASH_SILENCE_DEPRECATION_WARNING", "1")
			started, err := startChild(outer, 80, 24)
			must(t, err)
			c := started.(unixChild)
			defer func() { c.cmd.Process.Kill(); c.Close() }()
			seen := make(chan string, 256)
			go func() {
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
			wait := func(text string) {
				t.Helper()
				limit := time.After(15 * time.Second)
				for !strings.Contains(all, text) {
					select {
					case part := <-seen:
						all += part
					case <-limit:
						t.Fatalf("%q did not come: %q", text, all)
					}
				}
				all = ""
			}
			settle := func(want bool, when string) {
				t.Helper()
				for i := 0; i < 50 && inFront(t, c) != want; i++ {
					time.Sleep(100 * time.Millisecond)
				}
				if inFront(t, c) != want {
					t.Fatalf("%s: in front is %t", when, !want)
				}
			}
			if name == "typed by the user" {
				time.Sleep(500 * time.Millisecond)
				c.Write([]byte("'" + self + "' start; echo outer-continues\r"))
			}
			time.Sleep(700 * time.Millisecond)
			c.Write([]byte("echo in-$((40+2))\r"))
			wait("in-42")
			settle(false, "at the prompt")
			c.Write([]byte("sleep 3\r"))
			settle(true, "while a program runs")
			settle(false, "after the program")
			c.Write([]byte("echo still-$((50+1))\r"))
			wait("still-51")
			c.Write([]byte("exit\r"))
			wait("outer-continues")
		})
	}
}

// kitty and Ghostty get a mark at the prompt and another one when a program starts.
func TestMarksInASession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "ghostty")
	t.Setenv("TMUX", "")
	t.Setenv("KHMER_FONT_TEST", "outer")
	self, err := os.Executable()
	must(t, err)
	c, err := startChild([]string{self, "start"}, 80, 24)
	must(t, err)
	defer c.Close()
	go func() {
		time.Sleep(1500 * time.Millisecond)
		c.Write([]byte("sleep 1\r"))
		time.Sleep(3 * time.Second)
		c.Write([]byte("exit\r"))
	}()
	all, buf := "", make([]byte, 8192)
	for {
		n, err := c.Read(buf)
		all += string(buf[:n])
		if err != nil {
			break
		}
	}
	first, program, last := strings.Index(all, "133;A"), strings.Index(all, "133;C"), strings.LastIndex(all, "133;A")
	if first < 0 || program < first || last < program {
		t.Errorf("marks at %d, %d, %d in %q", first, program, last, all)
	}
}

func TestPromptMarks(t *testing.T) {
	env := func(pairs ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(pairs); i += 2 {
				if pairs[i] == k {
					return pairs[i+1]
				}
			}
			return ""
		}
	}
	if !promptMarks(env("TERM_PROGRAM", "ghostty")) || !promptMarks(env("KITTY_WINDOW_ID", "1")) {
		t.Error("Ghostty and kitty need marks")
	}
	if promptMarks(env("TERM_PROGRAM", "Apple_Terminal")) || promptMarks(env("KITTY_WINDOW_ID", "1", "TMUX", "x")) {
		t.Error("other terminals must not get marks")
	}
}

func TestWindowWithoutASize(t *testing.T) {
	drawn, code := sizedSession(t, 0, 0, nil, "print")
	if !strings.Contains(drawn, "abc") || strings.Contains(drawn, "panic") || code != 7 {
		t.Errorf("code %d, drawn %q", code, drawn)
	}
}
