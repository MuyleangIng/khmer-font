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
	// neovimPID repeats insidePID when this version understands the pieces that our Neovim
	// plugin adds. A window keeps the khmer-font it was opened with, also after an update.
	neovimPID = "KHMER_FONT_NVIM"
)

func marks(terminal string) []string {
	pid := strconv.Itoa(os.Getpid())
	return []string{insideKey + "=" + terminal, insidePID + "=" + pid, neovimPID + "=" + pid}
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
