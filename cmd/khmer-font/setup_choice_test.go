package main

import (
	"errors"
	"testing"
)

func TestEscKeepsTheChoice(t *testing.T) {
	for _, now := range []bool{false, true} {
		if got, err := joinChoice(0, errStopped, now); err != nil || got != now {
			t.Errorf("Esc with %v: got %v, %v", now, got, err)
		}
	}
	if got, _ := joinChoice(0, nil, false); !got {
		t.Error("Yes did not turn it on")
	}
	if got, _ := joinChoice(1, nil, true); got {
		t.Error("No did not turn it off")
	}
	if _, err := joinChoice(0, errors.New("x"), false); err == nil {
		t.Error("an error was lost")
	}
}
