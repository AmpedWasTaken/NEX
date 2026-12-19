// Command gendocs writes the generated reference documents. Run it from the
// repository root: go run ./scripts/gendocs
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/AmpedWasTaken/NEX/internal/docgen"
)

func main() {
	for _, f := range docgen.Files() {
		if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(f.Path, []byte(f.Content), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("wrote", f.Path)
	}
}
