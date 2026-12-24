package gnome

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestExtensionEnds runs the extension in Node with a small stand-in for GNOME.
// Writing to the clipboard tells the extension about it again, which must come to an end.
func TestExtensionEnds(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	code := regexp.MustCompile(`(?m)^import .*$`).ReplaceAllString(string(extension), "")
	code = strings.Replace(code, "export default class KhmerCopy extends Extension", "class KhmerCopy", 1)
	stand, err := os.ReadFile("testdata/gnome.js")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "test.js")
	if err := os.WriteFile(file, []byte(strings.Replace(string(stand), "// EXTENSION", code, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("node", file).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
