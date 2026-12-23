package main

import (
	"io"
	"testing"
	"time"
)

func TestFollowsTheFolderOfTheShell(t *testing.T) {
	started, err := startChild([]string{"/bin/sh"}, 80, 24)
	must(t, err)
	c := started.(unixChild)
	defer func() { c.cmd.Process.Kill(); c.Close() }()
	go io.Copy(io.Discard, c)
	_, err = c.Write([]byte("cd /usr\n"))
	must(t, err)
	for limit := time.Now().Add(10 * time.Second); c.folder() != "/usr"; {
		if time.Now().After(limit) {
			t.Fatalf("folder is %q, want /usr", c.folder())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
