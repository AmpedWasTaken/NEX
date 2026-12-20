// Package toolchain locates clang and uses it to compile generated LLVM IR
// and the NEX runtime into a native executable.
//
// Lookup order for clang:
//  1. the NEX_CLANG environment variable (full path to a clang executable);
//  2. `clang` on PATH;
//  3. the default LLVM install location for the platform.
package toolchain

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNotFound means no clang was found.
var ErrNotFound = errors.New("clang not found")

// Clang is a located clang executable.
type Clang struct {
	Path    string
	Version string // first line of `clang --version`
}

// Find locates clang.
func Find() (*Clang, error) {
	var candidates []string
	if p := os.Getenv("NEX_CLANG"); p != "" {
		candidates = append(candidates, p)
	} else {
		if p, err := exec.LookPath("clang"); err == nil {
			candidates = append(candidates, p)
		}
		switch runtime.GOOS {
		case "windows":
			for _, env := range []string{"ProgramFiles", "ProgramW6432"} {
				if dir := os.Getenv(env); dir != "" {
					candidates = append(candidates, filepath.Join(dir, "LLVM", "bin", "clang.exe"))
				}
			}
		case "darwin":
			candidates = append(candidates, "/opt/homebrew/opt/llvm/bin/clang", "/usr/local/opt/llvm/bin/clang")
		default:
			candidates = append(candidates, "/usr/bin/clang", "/usr/local/bin/clang")
		}
	}
	for _, c := range candidates {
		st, err := os.Stat(c)
		if err != nil || st.IsDir() {
			continue
		}
		if v, ok := cachedVersion(c, st); ok {
			return &Clang{Path: c, Version: v}, nil
		}
		out, err := exec.Command(c, "--version").Output()
		if err != nil {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		v := strings.TrimSpace(first)
		storeVersion(c, st, v)
		return &Clang{Path: c, Version: v}, nil
	}
	return nil, ErrNotFound
}

// BuildOptions describe one native build.
type BuildOptions struct {
	LLFile      string // generated LLVM IR
	RuntimeFile string // runtime C source
	Output      string // executable path
	OptLevel    int    // 0..3
	Triple      string // empty for the host default
	Debug       bool   // pass -g (debug info for the runtime only, for now)
}

// Args returns the clang command-line arguments for a build.
func (c *Clang) Args(o BuildOptions) []string {
	args := []string{
		fmt.Sprintf("-O%d", o.OptLevel),
		"-Wno-override-module",
	}
	if o.Triple != "" {
		args = append(args, "--target="+o.Triple)
	}
	if o.Debug {
		args = append(args, "-g")
	}
	args = append(args, o.LLFile, o.RuntimeFile, "-o", o.Output)
	if runtime.GOOS != "windows" && (o.Triple == "" || !strings.Contains(o.Triple, "windows")) {
		args = append(args, "-lm")
	}
	return args
}

// Build compiles and links. On failure the error includes clang's output.
func (c *Clang) Build(o BuildOptions) error {
	cmd := exec.Command(c.Path, c.Args(o)...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %v\n%s", filepath.Base(c.Path), strings.Join(c.Args(o), " "), err, strings.TrimSpace(out.String()))
	}
	return nil
}
