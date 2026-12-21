// Package driver runs the compiler pipeline. It is the single entry point
// used by the `nex` CLI and, later, by the language server and the MCP
// server, so that every tool reports exactly what the compiler sees.
package driver

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/backend/llvm"
	"github.com/AmpedWasTaken/NEX/compiler/backend/toolchain"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/ir"
	"github.com/AmpedWasTaken/NEX/compiler/lexer"
	"github.com/AmpedWasTaken/NEX/compiler/lower"
	"github.com/AmpedWasTaken/NEX/compiler/optimize"
	"github.com/AmpedWasTaken/NEX/compiler/parser"
	"github.com/AmpedWasTaken/NEX/compiler/semantic"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	nexrt "github.com/AmpedWasTaken/NEX/runtime"
)

// Unit is one source file taken through the front end.
type Unit struct {
	File  *source.File
	Lex   lexer.Result
	AST   *ast.File
	Info  *semantic.Info
	Diags *diagnostics.Bag
}

// LoadFile reads a source file. The file name recorded in diagnostics is
// the path as given, with forward slashes.
func LoadFile(path string) (*source.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return source.NewFile(filepath.ToSlash(path), data), nil
}

// Parse lexes and parses a file without type checking.
func Parse(file *source.File) *Unit {
	u := &Unit{File: file, Diags: &diagnostics.Bag{}}
	u.Lex = lexer.Lex(file, u.Diags)
	u.AST = parser.Parse(file, u.Lex, u.Diags)
	return u
}

// Check runs the front end: lexing, parsing and semantic analysis.
func Check(file *source.File) *Unit {
	u := Parse(file)
	u.Info = semantic.Check(file, u.AST, u.Diags)
	return u
}

// Lower produces verified IR for a unit that checked without errors.
func Lower(u *Unit) (*ir.Module, error) {
	if u.Diags.HasErrors() {
		return nil, fmt.Errorf("%s has errors", u.File.Name)
	}
	return lower.Lower(u.File, u.AST, u.Info)
}

// OptOptions select the NEX IR optimizations for a build or an
// inspection command.
type OptOptions struct {
	Level    int      // 0..3; 0 runs no NEX passes
	Wrap     bool     // --overflow wrap
	Passes   []string // explicit pipeline, overriding Level's (nil: use Level)
	Disable  []string // passes to skip
	Remarks  bool     // collect remarks in the report
	Snapshot bool     // record IR before/after each changed function
}

// LowerOptimized lowers a unit and runs the optimizer on the result.
func LowerOptimized(u *Unit, o OptOptions) (*ir.Module, *optimize.Report, error) {
	m, err := Lower(u)
	if err != nil {
		return nil, nil, err
	}
	rep, err := optimize.Optimize(m, optimize.Options{
		Level: o.Level, Wrap: o.Wrap, Pipeline: o.Passes, Disable: o.Disable,
		Remarks: o.Remarks, Snapshots: o.Snapshot,
	})
	if err != nil {
		return nil, nil, err
	}
	return m, rep, nil
}

// EmitLLVM produces LLVM IR text for a unit, without NEX optimizations.
func EmitLLVM(u *Unit, opts llvm.Options) (string, error) {
	return EmitLLVMOptimized(u, opts, OptOptions{Wrap: opts.WrapOverflow})
}

// EmitLLVMOptimized produces LLVM IR text after running NEX optimizations.
func EmitLLVMOptimized(u *Unit, opts llvm.Options, o OptOptions) (string, error) {
	o.Wrap = opts.WrapOverflow
	m, _, err := LowerOptimized(u, o)
	if err != nil {
		return "", err
	}
	return llvm.Emit(m, opts)
}

// BuildOptions configure a native build.
type BuildOptions struct {
	Output    string // executable path; default: source name without extension
	OptLevel  int    // 0..3
	Triple    string // empty for the host
	Debug     bool
	KeepTemps bool // write the generated .ll next to the output
	// WrapOverflow makes integer `+`, `-`, `*` and negation wrap instead of
	// panicking (`--overflow wrap`).
	WrapOverflow bool
	// IROptLevel overrides the NEX IR optimization level (nil: OptLevel).
	// Passes and DisablePasses adjust the NEX pipeline, for experiments and
	// per-pass benchmarks.
	IROptLevel    *int
	Passes        []string
	DisablePasses []string
	// ClangOptLevel overrides the -O level passed to clang (nil: the
	// default for OptLevel, see ClangLevel).
	ClangOptLevel *int
}

// ClangLevel is the clang -O level used for a NEX optimization level.
// Measured on the benchmark suite (docs/compiler/optimization.md), clang's
// -O3 gives no speedup over -O2 on NEX code, so NEX -O3 uses clang -O2 and
// spends its extra effort in NEX passes instead.
func ClangLevel(level int) int {
	if level >= 3 {
		return 2
	}
	return level
}

// BuildResult describes a finished build.
type BuildResult struct {
	Output   string        `json:"output"`
	Clang    string        `json:"clang"`
	OptLevel int           `json:"optimization"`
	Overflow string        `json:"overflow"`
	Triple   string        `json:"target,omitempty"`
	Duration time.Duration `json:"-"`
	Millis   int64         `json:"duration_ms"`
}

// DefaultOutput returns the default executable name for a source file.
func DefaultOutput(srcPath string) string {
	out := strings.TrimSuffix(srcPath, filepath.Ext(srcPath))
	if isWindowsTarget("") {
		out += ".exe"
	}
	return out
}

func isWindowsTarget(triple string) bool {
	if triple != "" {
		return strings.Contains(triple, "windows")
	}
	return os.PathSeparator == '\\'
}

// Build compiles a checked unit into an executable. Problems are reported as
// diagnostics in u.Diags; the returned error is non-nil if the build failed.
func Build(u *Unit, o BuildOptions) (*BuildResult, error) {
	start := time.Now()
	if u.Diags.HasErrors() {
		return nil, fmt.Errorf("%s has errors", u.File.Name)
	}
	if !semantic.CheckMain(u.File, u.Info, u.Diags) {
		return nil, fmt.Errorf("no main function")
	}
	if o.OptLevel < 0 || o.OptLevel > 3 {
		return nil, fmt.Errorf("optimization level must be 0..3, got %d", o.OptLevel)
	}
	irLevel := o.OptLevel
	if o.IROptLevel != nil {
		irLevel = *o.IROptLevel
	}
	clangLevel := ClangLevel(o.OptLevel)
	if o.ClangOptLevel != nil {
		clangLevel = *o.ClangOptLevel
	}
	text, err := EmitLLVMOptimized(u, llvm.Options{Triple: o.Triple, WrapOverflow: o.WrapOverflow},
		OptOptions{Level: irLevel, Passes: o.Passes, Disable: o.DisablePasses})
	if err != nil {
		return nil, err
	}
	clang, err := toolchain.Find()
	if err != nil {
		u.Diags.Report("NEX-E-BUILD-001", nil, source.Span{}, "clang was not found; it is needed to produce native executables").
			WithHelp("install LLVM 15 or newer and put clang on PATH, or set NEX_CLANG to the full path of clang").
			WithHelp("`nex check` and `nex llvm` work without clang")
		return nil, err
	}
	if o.Output == "" {
		o.Output = DefaultOutput(u.File.Name)
	}
	dir, err := os.MkdirTemp("", "nex-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	llPath := filepath.Join(dir, "module.ll")
	rtPath := filepath.Join(dir, nexrt.FileName)
	if err := os.WriteFile(llPath, []byte(text), 0o644); err != nil {
		return nil, err
	}
	// Link the cached, precompiled runtime; fall back to compiling its
	// source with the program if the cache cannot be used.
	if obj, err := clang.RuntimeObject(nexrt.Source, o.Triple, o.Debug); err == nil {
		rtPath = obj
	} else if err := os.WriteFile(rtPath, []byte(nexrt.Source), 0o644); err != nil {
		return nil, err
	}
	if o.KeepTemps {
		base := strings.TrimSuffix(o.Output, filepath.Ext(o.Output))
		_ = os.WriteFile(base+".ll", []byte(text), 0o644)
	}
	err = clang.Build(toolchain.BuildOptions{
		LLFile: llPath, RuntimeFile: rtPath, Output: o.Output,
		OptLevel: clangLevel, Triple: o.Triple, Debug: o.Debug,
	})
	if err != nil {
		u.Diags.Report("NEX-E-BUILD-002", nil, source.Span{}, "native code generation failed: %v", err)
		return nil, err
	}
	d := time.Since(start)
	overflow := "panic"
	if o.WrapOverflow {
		overflow = "wrap"
	}
	return &BuildResult{Output: o.Output, Clang: clang.Version, OptLevel: o.OptLevel, Overflow: overflow, Triple: o.Triple, Duration: d, Millis: d.Milliseconds()}, nil
}

// CollectFiles expands a path into NEX source files: a file is returned as
// is; a directory is searched recursively for *.nex files.
func CollectFiles(path string) ([]string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return []string{path}, nil
	}
	var files []string
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != path && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".nex") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}
