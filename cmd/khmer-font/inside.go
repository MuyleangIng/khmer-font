package main

import (
	"os"
	"strconv"
)

// Programs that run inside khmer-font get two marks: insideKey names their terminal, which
// startup files can compare quickly, and insidePID is our process. Marks alone prove
// nothing: apps opened from inside, such as an editor or a restarted terminal, pass them on
// to their own new windows.
const (
	insideKey = "KHMER_FONT_ACTIVE"
	insidePID = "KHMER_FONT_PID"
)

func marks(terminal string) []string {
	return []string{insideKey + "=" + terminal, insidePID + "=" + strconv.Itoa(os.Getpid())}
}

// inside reports whether khmer-font really runs around us: it must be one of our ancestors.
func inside() bool {
	want, err := strconv.Atoi(os.Getenv(insidePID))
	if err != nil || want <= 1 {
		return false
	}
	for pid, steps := os.Getppid(), 0; pid > 1 && steps < 64; steps++ {
		if pid == want {
			return true
		}
		pid = parentOf(pid)
	}
	return false
}
