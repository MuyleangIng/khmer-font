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
