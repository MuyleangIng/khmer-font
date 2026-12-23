//go:build !windows

package main

import "testing"

func TestStartupIsReversible(t *testing.T) {
	old := "export A=1\nalias x=y\n"
	on := addStartup(old, "/a b/khmer-font", true)
	if addStartup(on, "/a b/khmer-font", true) != on {
		t.Error("the block was added twice")
	}
	if removeStartup(on) != old {
		t.Errorf("reset left %q", removeStartup(on))
	}
}

func TestFishStartupIsReversible(t *testing.T) {
	old := "set x 1\n"
	on := addFishStartup(old, "/a/khmer-font", true)
	if addFishStartup(on, "/a/khmer-font", true) != on || removeStartup(on) != old {
		t.Errorf("fish block is not reversible: %q", on)
	}
}
