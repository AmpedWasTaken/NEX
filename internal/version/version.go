// Package version holds the NEX compiler and language versions.
package version

const (
	// Compiler is the version of this compiler.
	Compiler = "0.1.0"
	// Language is the version of the NEX language this compiler implements.
	// Every reference document states the language version it describes.
	Language = "0.1"
	// Edition is the default language edition.
	Edition = "2026"
	// JSONSchema is the version of the machine-readable output formats
	// (diagnostics, AST, IR, symbols). It changes when a field is removed or
	// changes meaning; adding fields does not change it.
	JSONSchema = 1
)
