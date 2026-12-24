package main

import (
	"errors"
	"strings"
	"testing"

	"khmer-font/internal/gnome"
)

func TestCopyState(t *testing.T) {
	fail := errors.New("no")
	system := func(all, off, info string, infoErr error) runner {
		return func(name string, args ...string) (string, error) {
			switch {
			case name == "gnome-extensions":
				return info, infoErr
			case name == "launchctl":
				return "", infoErr
			case args[len(args)-1] == "disable-user-extensions":
				return all, nil
			}
			return off, nil
		}
	}
	ok := system("false\n", "@as []\n", "  Enabled: Yes\n  State: ACTIVE\n", nil)
	for _, c := range []struct {
		system string
		on     bool
		run    runner
		want   string
	}{
		{"", true, ok, "not available"},
		{"gnome", false, ok, "off (turn on:"},
		{"gnome", true, ok, "on"},
		{"gnome", true, system("false", "[]", "  State: ENABLED\n", nil), "on"},
		{"gnome", true, system("true", "[]", "", nil), "all extensions switched off"},
		{"gnome", true, system("false", "['"+gnome.UUID+"']", "", nil), "switched off in GNOME"},
		{"gnome", true, system("false", "[]", "", fail), "log out and in"},
		{"gnome", true, system("false", "[]", "  State: ERROR\n", nil), "GNOME says ERROR"},
		{"mac", true, ok, "on"},
		{"mac", true, system("", "", "", fail), "not running"},
	} {
		got := copyState(c.system, c.on, c.run)
		if c.want == "on" && got != "on" || !strings.Contains(got, c.want) {
			t.Errorf("%s on=%v: got %q, want %q", c.system, c.on, got, c.want)
		}
	}
}
