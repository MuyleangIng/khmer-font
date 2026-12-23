package main

import "testing"

func TestCanReopen(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("TMUX", "")
	for id, want := range map[string]bool{"com.apple.Terminal": true, "": false, `x" to beep`: false} {
		t.Setenv("__CFBundleIdentifier", id)
		if canReopen() != want {
			t.Errorf("%q: %t", id, canReopen())
		}
	}
	t.Setenv("__CFBundleIdentifier", "com.apple.Terminal")
	t.Setenv("SSH_CONNECTION", "1")
	if canReopen() {
		t.Error("a server cannot restart the user's terminal")
	}
}
