// Package nvim holds the plugin that tells Neovim how wide joined Khmer is.
package nvim

import (
	_ "embed"
	"path/filepath"
	"strings"
)

//go:embed khmer-font.lua
var source string

// Plugin returns the plugin. table is where khmer.Table is stored.
func Plugin(table string) []byte {
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(filepath.Clean(table))
	return []byte(strings.Replace(source, "@TABLE@", quoted, 1))
}
