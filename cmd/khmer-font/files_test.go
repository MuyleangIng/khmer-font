package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVSCodeSettings(t *testing.T) {
	for _, s := range []string{"", "{}", "{\n}\n", "{\n    \"a\": 1\n}\n", "{\n  \"terminal.integrated.fontFamily\": \"Fira Code\",\n  \"b\": 2\n}\n"} {
		got, err := addVSCodeFont(s)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(got), &v); err != nil {
			t.Fatalf("%q became bad JSON %q: %v", s, got, err)
		}
		if f, _ := v["terminal.integrated.fontFamily"].(string); !strings.HasSuffix(f, ", 'Khmer Cells'") {
			t.Errorf("font is %q", f)
		}
		if again, _ := addVSCodeFont(got); again != got {
			t.Error("a second setup changed the file again")
		}
	}
	if _, err := addVSCodeFont("[1]"); err == nil {
		t.Error("a strange file must be left alone")
	}
}

// VS Code allows comments, one line files and a byte order mark in its settings.
func TestVSCodeSettingsWithComments(t *testing.T) {
	for _, s := range []string{
		"// mine\n{\n  \"a\": 1\n}\n",
		"/* mine */ {\n}\n",
		"\ufeff{\n  \"a\": 1\n}\n",
		"\ufeff",
		"{\n  // \"terminal.integrated.fontFamily\": \"Old\",\n  \"a\": \"http://x\"\n}\n",
		"{\n  /* \"terminal.integrated.fontFamily\": \"Old\", */\n  \"terminal.integrated.fontFamily\": \"Fira Code\"\n}\n",
		"{\"a\": \"/*\", \"terminal.integrated.fontFamily\": \"Fira Code\"}",
		"{ // nothing yet\n}\n",
	} {
		got, err := addVSCodeFont(s)
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(withoutComments(got)), &v); err != nil {
			t.Errorf("%q became bad JSON %q: %v", s, got, err)
			continue
		}
		font, _ := v["terminal.integrated.fontFamily"].(string)
		if !strings.HasSuffix(font, ", 'Khmer Cells'") {
			t.Errorf("%q: the font in use is %q", s, font)
		}
		if strings.Contains(got, "Old', 'Khmer") || strings.Contains(got, "Old, 'Khmer") {
			t.Errorf("%q: changed a comment: %q", s, got)
		}
		if again, _ := addVSCodeFont(got); again != got {
			t.Errorf("%q: a second setup changed the file again", s)
		}
	}
}
