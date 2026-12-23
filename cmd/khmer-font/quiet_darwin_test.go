package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTerminalScriptsAreValid(t *testing.T) {
	for name, script := range map[string]string{"add": addQuiet, "remove": removeQuiet} {
		out, err := exec.Command("osacompile", "-o", filepath.Join(t.TempDir(), name+".scpt"), "-e", script).CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v %s", name, err, out)
		}
	}
}

func TestTerminalIsLeftAloneElsewhere(t *testing.T) {
	a := tempApp(t)
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if a.usesTerminal() {
		t.Error("a test home must not change the real Terminal")
	}
}
