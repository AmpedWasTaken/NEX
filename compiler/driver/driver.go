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
	// VerifyEach verifies the IR after every pass (the inspection
	// commands); otherwise only the optimizer's input and output are
	// verified unless NEX_VERIFY_EACH is set.
	VerifyEach bool
	// Summaries computes per-function summaries in the report.
	Summaries bool
}

func (o OptOptions) options() optimize.Options {
	return optimize.Options{
		Level: o.Level, Wrap: o.Wrap, Pipeline: o.Passes, Disable: o.Disable,
		Remarks: o.Remarks, Snapshots: o.Snapshot,
		VerifyEnds:    !o.VerifyEach && os.Getenv("NEX_VERIFY_EACH") == "",
		SkipSummaries: !o.Summaries,
	}
}

// LowerOptimized lowers a unit and runs the optimizer on the result.
func LowerOptimized(u *Unit, o OptOptions) (*ir.Module, *optimize.Report, error) {
	m, err := Lower(u)
	if err != nil {
		return nil, nil, err
	}
	rep, err := optimize.Optimize(m, o.options())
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
	// EmitOptimizedIR writes the optimized NEX IR next to the output
	// (`<output without extension>.nexir`).
	EmitOptimizedIR bool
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
	Timings  Timings       `json:"timings"`
	Stats    BuildStats    `json:"stats"`
	// OptimizedIR is where the optimized NEX IR was written, if asked.
	OptimizedIR string `json:"optimized_ir,omitempty"`
}

// Timings break a build down into its stages, in milliseconds. The front
// end (parsing and checking) runs before Build; the CLI measures it.
type Timings struct {
	// FrontEndMS is lexing, parsing and checking (set by the caller).
	FrontEndMS float64      `json:"front_end_ms"`
	LowerMS    float64      `json:"lower_ms"`
	OptimizeMS float64      `json:"optimize_ms"`
	Passes     []PassTiming `json:"passes"`
	EmitMS     float64      `json:"emit_llvm_ms"`
	// RuntimeMS is the time to find (or, the first time, compile) the
	// cached runtime object.
	RuntimeMS     float64 `json:"runtime_ms"`
	RuntimeCached bool    `json:"runtime_cached"`
	// ClangMS covers clang's optimization, code generation and linking.
	ClangMS float64 `json:"clang_ms"`
	TotalMS float64 `json:"total_ms"`
}

// PassTiming is one run of one NEX optimization pass.
type PassTiming struct {
	Pass    string  `json:"pass"`
	MS      float64 `json:"ms"`
	Changes int     `json:"changes"`
}

// BuildStats describe the program at the stages of a build.
type BuildStats struct {
	Before          optimize.ModuleStats `json:"ir_before"`
	After           optimize.ModuleStats `json:"ir_after"`
	LLVMBytes       int                  `json:"llvm_ir_bytes"`
	ExecutableBytes int64                `json:"executable_bytes"`
}

func msSince(t time.Time) float64 { return float64(time.Since(t).Microseconds()) / 1000 }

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
	var tm Timings
	t := time.Now()
	m, err := Lower(u)
	if err != nil {
		return nil, err
	}
	tm.LowerMS = msSince(t)
	t = time.Now()
	orep, err := optimize.Optimize(m, OptOptions{Level: irLevel, Wrap: o.WrapOverflow, Passes: o.Passes, Disable: o.DisablePasses}.options())
	if err != nil {
		return nil, err
	}
	tm.OptimizeMS = msSince(t)
	tm.Passes = []PassTiming{}
	for _, p := range orep.Passes {
		tm.Passes = append(tm.Passes, PassTiming{Pass: p.Pass, MS: float64(p.Micros) / 1000, Changes: p.Changes})
	}
	t = time.Now()
	text, err := llvm.Emit(m, llvm.Options{Triple: o.Triple, WrapOverflow: o.WrapOverflow})
	if err != nil {
		return nil, err
	}
	tm.EmitMS = msSince(t)
	stats := BuildStats{Before: orep.Before, After: orep.After, LLVMBytes: len(text)}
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
	t = time.Now()
	if obj, cached, err := clang.CachedRuntimeObject(nexrt.Source, o.Triple, o.Debug); err == nil {
		rtPath, tm.RuntimeCached = obj, cached
	} else if err := os.WriteFile(rtPath, []byte(nexrt.Source), 0o644); err != nil {
		return nil, err
	}
	tm.RuntimeMS = msSince(t)
	base := strings.TrimSuffix(o.Output, filepath.Ext(o.Output))
	if o.KeepTemps {
		_ = os.WriteFile(base+".ll", []byte(text), 0o644)
	}
	var irPath string
	if o.EmitOptimizedIR {
		var b strings.Builder
		ir.WriteText(&b, m)
		irPath = base + ".nexir"
		if err := os.WriteFile(irPath, []byte(b.String()), 0o644); err != nil {
			return nil, err
		}
	}
	t = time.Now()
	err = clang.Build(toolchain.BuildOptions{
		LLFile: llPath, RuntimeFile: rtPath, Output: o.Output,
		OptLevel: clangLevel, Triple: o.Triple, Debug: o.Debug,
	})
	if err != nil {
		u.Diags.Report("NEX-E-BUILD-002", nil, source.Span{}, "native code generation failed: %v", err)
		return nil, err
	}
	tm.ClangMS = msSince(t)
	d := time.Since(start)
	tm.TotalMS = float64(d.Microseconds()) / 1000
	if fi, err := os.Stat(o.Output); err == nil {
		stats.ExecutableBytes = fi.Size()
	}
	overflow := "panic"
	if o.WrapOverflow {
		overflow = "wrap"
	}
	return &BuildResult{Output: o.Output, Clang: clang.Version, OptLevel: o.OptLevel, Overflow: overflow, Triple: o.Triple,
		Duration: d, Millis: d.Milliseconds(), Timings: tm, Stats: stats, OptimizedIR: irPath}, nil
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
