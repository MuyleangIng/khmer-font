package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"khmer-font/internal/cells"
)

const family = cells.Family

var vscodeKey = regexp.MustCompile(`(?m)^(\s*"terminal\.integrated\.fontFamily"\s*:\s*")((?:[^"\\]|\\.)*)(")`)

// vscodeDefault is what VS Code uses when nothing is set.
var vscodeDefault = map[string]string{
	"darwin":  "Menlo, Monaco, 'Courier New', monospace",
	"windows": "Consolas, 'Courier New', monospace",
	"linux":   "'Droid Sans Mono', monospace",
}[runtime.GOOS]

func addVSCodeFont(s string) (string, error) {
	if m := vscodeKey.FindStringSubmatchIndex(s); m != nil {
		value := s[m[4]:m[5]]
		if strings.Contains(value, family) {
			return s, nil
		}
		if strings.TrimSpace(value) == "" {
			value = vscodeDefault
		}
		return s[:m[4]] + value + ", '" + family + "'" + s[m[5]:], nil
	}
	if strings.Contains(s, "terminal.integrated.fontFamily") {
		return s, errors.New("its settings file has an unusual form")
	}
	line := fmt.Sprintf("\n    \"terminal.integrated.fontFamily\": \"%s, '%s'\"", vscodeDefault, family)
	if strings.TrimSpace(s) == "" {
		return "{" + line + "\n}\n", nil
	}
	open := strings.IndexByte(s, '{')
	if open < 0 || strings.TrimSpace(s[:open]) != "" {
		return s, errors.New("its settings file has an unusual form")
	}
	if strings.TrimSpace(s[open+1:]) != "}" {
		line += ","
	}
	return s[:open+1] + line + s[open+1:], nil
}

func removeVSCodeFont(s string) (string, error) {
	return strings.Replace(s, ", '"+family+"'", "", 1), nil
}

// editFile changes a settings file and keeps a copy of the first version beside it.
func editFile(path string, change func(string) (string, error)) (bool, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := os.FileMode(0o644)
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	missing := err != nil
	next, err := change(string(old))
	if err != nil || next == string(old) {
		return false, err
	}
	if !missing {
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
		backup := path + ".before-khmer-font"
		if _, err := os.Stat(backup); os.IsNotExist(err) {
			if err := os.WriteFile(backup, old, mode); err != nil {
				return false, err
			}
		}
	}
	return true, replaceFile(path, []byte(next), mode)
}

func replaceFile(path string, data []byte, mode os.FileMode) error {
	temp := path + ".new"
	if err := os.WriteFile(temp, data, mode); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
