// Package gnome holds the GNOME Shell extension that copies what is selected in a terminal.
package gnome

import _ "embed"

// UUID is the name GNOME knows the extension by.
const UUID = "khmer-font-copy@muyleanging.github.io"

//go:embed extension.js
var extension []byte

//go:embed metadata.json
var metadata []byte

// Files are the files of the extension, by name.
func Files() map[string][]byte {
	return map[string][]byte{"extension.js": extension, "metadata.json": metadata}
}
