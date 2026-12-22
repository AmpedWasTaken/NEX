// Command nex is the NEX compiler and tool driver.
//
// Exit status: 0 on success, 1 when the program has errors, 2 for usage
// errors and tool failures. `nex run` exits with the program's own status
// (101 after a panic).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/backend/llvm"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/ir"
	"github.com/AmpedWasTaken/NEX/compiler/semantic"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/internal/version"
)

const usage = `nex — the NEX compiler, version %s (language %s)

Usage: nex <command> [arguments]

Build commands:
  build <file.nex>        compile to a native executable (-o out, -O 0..3, --release, --target)
  run <file.nex> [-- args] build to a temporary directory and run
  check <path>...         type-check files or directories without building (--brief: one line each)
  fix <path>...           apply the compiler's safe fixes (--all: also review-needed ones, --dry-run)
  fmt <path>...           format files in the canonical layout (--check, --stdout)

Introspection (all support --json):
  explain <code>          explain a diagnostic code; --list lists all codes
  tokens <file.nex>       show the token stream
  ast <file.nex>          show the syntax tree
  ir <file.nex>           show NEX IR (--func name for one function)
  llvm <file.nex>         show generated LLVM IR (-o file.ll to write it)
  symbols <path>          list top-level symbols with types and locations
  type <file:line:col>    show the type of the expression at a position

For AI agents:
  context <path>...       compact project summary for a model's context window
  mcp                     serve the compiler as Model Context Protocol tools over stdio

Other:
  version                 print version information

Planned and not yet implemented: new, init, add, remove, update, install,
test, doc, clean, api. See ROADMAP.md.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintf(stdout, usage, version.Compiler, version.Language)
		return 0
	}
	cmd, rest := args[0], args[1:]
	c := &cli{stdout: stdout, stderr: stderr}
	switch cmd {
	case "version", "--version":
		return c.version(rest)
	case "check":
		return c.check(rest)
	case "build":
		return c.build(rest)
	case "run":
		return c.runCmd(rest)
	case "explain":
		return c.explain(rest)
	case "tokens":
		return c.tokens(rest)
	case "ast":
		return c.ast(rest)
	case "ir":
		return c.ir(rest)
	case "llvm":
		return c.llvm(rest)
	case "symbols":
		return c.symbols(rest)
	case "type":
		return c.typeAt(rest)
	case "fix":
		return c.fix(rest)
	case "fmt":
		return c.fmtCmd(rest)
	case "context":
		return c.contextCmd(rest)
	case "mcp":
		return c.mcp(rest)
	case "new", "init", "add", "remove", "update", "install", "test", "doc", "clean", "api":
		fmt.Fprintf(stderr, "nex %s: not yet implemented in version %s (see ROADMAP.md)\n", cmd, version.Compiler)
		return 2
	}
	fmt.Fprintf(stderr, "nex: unknown command %q; run `nex help`\n", cmd)
	return 2
}

type cli struct {
	stdout, stderr io.Writer
}

// parseFlags parses flags that may appear before, between or after
// positional arguments. Arguments after "--" are returned in extra.
func parseFlags(fs *flag.FlagSet, args []string) (pos, extra []string, err error) {
	for i, a := range args {
		if a == "--" {
			extra = args[i+1:]
			args = args[:i]
			break
		}
	}
	for {
		if err := fs.Parse(args); err != nil {
			return nil, nil, err
		}
		if fs.NArg() == 0 {
			return pos, extra, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("nex "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func (c *cli) writeJSON(v any) {
	enc := json.NewEncoder(c.stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (c *cli) printDiags(diags []*diagnostics.Diagnostic) {
	for _, d := range diags {
		d.WriteText(c.stderr)
	}
}

func jsonDiags(diags []*diagnostics.Diagnostic) []diagnostics.JSONDiagnostic {
	out := []diagnostics.JSONDiagnostic{}
	for _, d := range diags {
		out = append(out, d.ToJSON())
	}
	return out
}

type summary struct {
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
	Files    int `json:"files"`
}

func header() map[string]any {
	return map[string]any{
		"nex_version":      version.Compiler,
		"language_version": version.Language,
		"schema":           version.JSONSchema,
	}
}

func (c *cli) version(args []string) int {
	fs := newFlags("version", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	if _, _, err := parseFlags(fs, args); err != nil {
		return 2
	}
	if *asJSON {
		h := header()
		h["edition"] = version.Edition
		c.writeJSON(h)
		return 0
	}
	fmt.Fprintf(c.stdout, "nex %s (language %s, edition %s)\n", version.Compiler, version.Language, version.Edition)
	return 0
}

// loadOne reads exactly one source file argument.
func (c *cli) loadOne(cmd string, pos []string) (*source.File, bool) {
	if len(pos) != 1 {
		fmt.Fprintf(c.stderr, "nex %s: expected one source file\n", cmd)
		return nil, false
	}
	f, err := driver.LoadFile(pos[0])
	if err != nil {
		fmt.Fprintf(c.stderr, "nex %s: %v\n", cmd, err)
		return nil, false
	}
	return f, true
}

func (c *cli) check(args []string) int {
	fs := newFlags("check", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	briefOut := fs.Bool("brief", false, "one line per diagnostic on stdout")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) == 0 {
		pos = []string{"."}
	}
	var files []string
	for _, p := range pos {
		fl, err := driver.CollectFiles(p)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex check: %v\n", err)
			return 2
		}
		files = append(files, fl...)
	}
	var all []*diagnostics.Diagnostic
	sum := summary{Files: len(files)}
	for _, path := range files {
		f, err := driver.LoadFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex check: %v\n", err)
			return 2
		}
		u := driver.Check(f)
		all = append(all, u.Diags.All()...)
		sum.Errors += u.Diags.ErrorCount()
		sum.Warnings += u.Diags.WarningCount()
	}
	if *asJSON {
		out := header()
		out["success"] = sum.Errors == 0
		out["diagnostics"] = jsonDiags(all)
		out["summary"] = sum
		c.writeJSON(out)
	} else if *briefOut {
		for _, d := range all {
			fmt.Fprintln(c.stdout, brief(d))
		}
		fmt.Fprintf(c.stdout, "%d error(s), %d warning(s) in %d file(s)\n", sum.Errors, sum.Warnings, sum.Files)
	} else {
		c.printDiags(all)
		if sum.Errors > 0 || sum.Warnings > 0 {
			fmt.Fprintf(c.stderr, "%d error(s), %d warning(s) in %d file(s)\n", sum.Errors, sum.Warnings, sum.Files)
		}
	}
	if sum.Errors > 0 {
		return 1
	}
	return 0
}

type buildFlags struct {
	output    *string
	opt       *int
	release   *bool
	target    *string
	keepTemps *bool
	debug     *bool
	overflow  *string
	asJSON    *bool
	timings   *bool
	stats     *bool
	emitIR    *bool
}

func addBuildFlags(fs *flag.FlagSet) *buildFlags {
	return &buildFlags{
		output:    fs.String("o", "", "output executable path"),
		opt:       fs.Int("O", 0, "optimization level 0..3"),
		release:   fs.Bool("release", false, "optimize for release (same as -O 2)"),
		target:    fs.String("target", "", "LLVM target triple (default: host)"),
		keepTemps: fs.Bool("keep-temps", false, "write the generated .ll next to the output"),
		debug:     fs.Bool("g", false, "include debug information (runtime only in this version)"),
		overflow:  fs.String("overflow", "panic", "integer overflow in + - *: panic (default) or wrap"),
		asJSON:    fs.Bool("json", false, "machine-readable output"),
		timings:   fs.Bool("timings", false, "print the time spent in each stage of the build"),
		stats:     fs.Bool("stats", false, "print IR, LLVM IR and executable sizes and check counts"),
		emitIR:    fs.Bool("emit-optimized-ir", false, "write the optimized NEX IR next to the output (.nexir)"),
	}
}

// valid reports whether the flag values are usable, printing why not.
func (b *buildFlags) valid(cmd string, stderr io.Writer) bool {
	if *b.overflow != "panic" && *b.overflow != "wrap" {
		fmt.Fprintf(stderr, "nex %s: --overflow must be `panic` or `wrap`, not %q\n", cmd, *b.overflow)
		return false
	}
	return true
}

func (b *buildFlags) options() driver.BuildOptions {
	o := driver.BuildOptions{Output: *b.output, OptLevel: *b.opt, Triple: *b.target, KeepTemps: *b.keepTemps, Debug: *b.debug,
		WrapOverflow: *b.overflow == "wrap", EmitOptimizedIR: *b.emitIR}
	if *b.release && o.OptLevel == 0 {
		o.OptLevel = 2
	}
	return o
}

func (c *cli) build(args []string) int {
	fs := newFlags("build", c.stderr)
	bf := addBuildFlags(fs)
	pos, _, err := parseFlags(fs, args)
	if err != nil || !bf.valid("build", c.stderr) {
		return 2
	}
	f, ok := c.loadOne("build", pos)
	if !ok {
		return 2
	}
	t0 := time.Now()
	u := driver.Check(f)
	frontMS := float64(time.Since(t0).Microseconds()) / 1000
	var res *driver.BuildResult
	if !u.Diags.HasErrors() {
		res, err = driver.Build(u, bf.options())
	}
	if res != nil {
		res.Timings.FrontEndMS = frontMS
		res.Timings.TotalMS += frontMS
	}
	diags := u.Diags.All()
	if *bf.asJSON {
		out := header()
		out["success"] = res != nil
		out["diagnostics"] = jsonDiags(diags)
		if res != nil {
			out["artifact"] = res
		}
		c.writeJSON(out)
	} else {
		c.printDiags(diags)
		if res != nil {
			fmt.Fprintf(c.stderr, "built %s (-O%d, overflow %s, %d ms)\n", res.Output, res.OptLevel, res.Overflow, res.Millis)
			if res.OptimizedIR != "" {
				fmt.Fprintf(c.stderr, "optimized NEX IR: %s\n", res.OptimizedIR)
			}
			if *bf.timings {
				writeTimings(c.stderr, res.Timings)
			}
			if *bf.stats {
				writeStats(c.stderr, res.Stats)
			}
		}
	}
	if res == nil {
		if u.Diags.HasErrors() {
			return 1
		}
		if err != nil {
			fmt.Fprintf(c.stderr, "nex build: %v\n", err)
		}
		return 2
	}
	return 0
}

func writeTimings(w io.Writer, t driver.Timings) {
	fmt.Fprintf(w, "\ntimings (ms)\n")
	row := func(name string, ms float64) {
		pct := 0.0
		if t.TotalMS > 0 {
			pct = 100 * ms / t.TotalMS
		}
		fmt.Fprintf(w, "  %-24s %9.2f  %5.1f%%\n", name, ms, pct)
	}
	row("parse and check", t.FrontEndMS)
	row("lower to NEX IR", t.LowerMS)
	row("NEX optimizer", t.OptimizeMS)
	// The passes, slowest first, with repeated runs of a pass added up.
	type agg struct {
		name    string
		ms      float64
		runs    int
		changes int
	}
	var passes []*agg
	byName := map[string]*agg{}
	for _, p := range t.Passes {
		a := byName[p.Pass]
		if a == nil {
			a = &agg{name: p.Pass}
			byName[p.Pass] = a
			passes = append(passes, a)
		}
		a.ms += p.MS
		a.runs++
		a.changes += p.Changes
	}
	sort.SliceStable(passes, func(i, j int) bool { return passes[i].ms > passes[j].ms })
	for _, a := range passes {
		fmt.Fprintf(w, "    %-22s %9.2f          %d run(s), %d change(s)\n", a.name, a.ms, a.runs, a.changes)
	}
	row("emit LLVM IR", t.EmitMS)
	rt := "runtime object (cached)"
	if !t.RuntimeCached {
		rt = "runtime object (compiled)"
	}
	row(rt, t.RuntimeMS)
	row("clang (opt, codegen, link)", t.ClangMS)
	row("total", t.TotalMS)
}

func writeStats(w io.Writer, s driver.BuildStats) {
	fmt.Fprintf(w, "\nstats              before optimization   after\n")
	fmt.Fprintf(w, "  functions        %10d   %10d\n", s.Before.Functions, s.After.Functions)
	fmt.Fprintf(w, "  blocks           %10d   %10d\n", s.Before.Blocks, s.After.Blocks)
	fmt.Fprintf(w, "  instructions     %10d   %10d\n", s.Before.Instructions, s.After.Instructions)
	kinds := map[string]bool{}
	for k := range s.Before.Checks {
		kinds[k] = true
	}
	for k := range s.After.Checks {
		kinds[k] = true
	}
	var names []string
	for k := range kinds {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(w, "  %-16s %10d   %10d\n", k+" checks", s.Before.Checks[k], s.After.Checks[k])
	}
	fmt.Fprintf(w, "  LLVM IR          %10.1f KiB\n", float64(s.LLVMBytes)/1024)
	fmt.Fprintf(w, "  executable       %10.1f KiB\n", float64(s.ExecutableBytes)/1024)
}

func (c *cli) runCmd(args []string) int {
	fs := newFlags("run", c.stderr)
	bf := addBuildFlags(fs)
	pos, extra, err := parseFlags(fs, args)
	if err != nil || !bf.valid("run", c.stderr) {
		return 2
	}
	f, ok := c.loadOne("run", pos)
	if !ok {
		return 2
	}
	u := driver.Check(f)
	if u.Diags.HasErrors() {
		c.printDiags(u.Diags.All())
		return 1
	}
	dir, err := os.MkdirTemp("", "nex-run-")
	if err != nil {
		fmt.Fprintf(c.stderr, "nex run: %v\n", err)
		return 2
	}
	defer os.RemoveAll(dir)
	o := bf.options()
	o.Output = filepath.Join(dir, filepath.Base(driver.DefaultOutput(f.Name)))
	_, err = driver.Build(u, o)
	c.printDiags(u.Diags.All())
	if err != nil {
		if u.Diags.HasErrors() {
			return 1
		}
		return 2
	}
	cmd := exec.Command(o.Output, extra...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, c.stdout, c.stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintf(c.stderr, "nex run: %v\n", err)
		return 2
	}
	return 0
}

func (c *cli) explain(args []string) int {
	fs := newFlags("explain", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	list := fs.Bool("list", false, "list all diagnostic codes")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	if *list {
		codes := diagnostics.Codes()
		if *asJSON {
			out := header()
			out["codes"] = codes
			c.writeJSON(out)
			return 0
		}
		for _, i := range codes {
			fmt.Fprintf(c.stdout, "%-16s %-8s %s\n", i.Code, i.Severity, i.Title)
		}
		return 0
	}
	if len(pos) != 1 {
		fmt.Fprintln(c.stderr, "nex explain: expected a diagnostic code such as NEX-E-TYPE-001 (or --list)")
		return 2
	}
	info, ok := diagnostics.Lookup(strings.ToUpper(pos[0]))
	if !ok {
		fmt.Fprintf(c.stderr, "nex explain: unknown diagnostic code %q; run `nex explain --list`\n", pos[0])
		return 2
	}
	if *asJSON {
		c.writeJSON(info)
		return 0
	}
	fmt.Fprintf(c.stdout, "%s (%s): %s\n\n%s\n", info.Code, info.Severity, info.Title, info.Explanation)
	if info.Bad != "" {
		fmt.Fprintf(c.stdout, "\nExample that produces this %s:\n\n%s", info.Severity, indent(info.Bad))
	}
	if info.Good != "" {
		fmt.Fprintf(c.stdout, "\nCorrected:\n\n%s", indent(info.Good))
	}
	return 0
}

func indent(s string) string {
	var b strings.Builder
	for _, l := range strings.SplitAfter(s, "\n") {
		if l != "" {
			b.WriteString("    " + l)
		}
	}
	return b.String()
}

func (c *cli) tokens(args []string) int {
	fs := newFlags("tokens", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	f, ok := c.loadOne("tokens", pos)
	if !ok {
		return 2
	}
	u := driver.Parse(f)
	type jtok struct {
		Kind string       `json:"kind"`
		Text string       `json:"text"`
		Span ast.JSONSpan `json:"span"`
	}
	var toks []jtok
	for _, t := range u.Lex.Tokens {
		toks = append(toks, jtok{Kind: t.Kind.String(), Text: t.Text, Span: ast.MakeJSONSpan(f, t.Span)})
	}
	diags := u.Diags.All()
	if *asJSON {
		out := header()
		out["tokens"] = toks
		out["diagnostics"] = jsonDiags(diags)
		c.writeJSON(out)
	} else {
		for _, t := range toks {
			fmt.Fprintf(c.stdout, "%d:%d\t%-18s %s\n", t.Span.Line, t.Span.Column, t.Kind, strconv.Quote(t.Text))
		}
		c.printDiags(diags)
	}
	return exitFor(u.Diags)
}

func exitFor(d *diagnostics.Bag) int {
	if d.HasErrors() {
		return 1
	}
	return 0
}

func (c *cli) ast(args []string) int {
	fs := newFlags("ast", c.stderr)
	fs.Bool("json", true, "machine-readable output (the only format)")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	f, ok := c.loadOne("ast", pos)
	if !ok {
		return 2
	}
	u := driver.Parse(f)
	out := header()
	out["file"] = f.Name
	out["ast"] = ast.ToJSON(f, u.AST)
	out["diagnostics"] = jsonDiags(u.Diags.All())
	c.writeJSON(out)
	return exitFor(u.Diags)
}

// optFlags are the NEX optimizer flags shared by ir, llvm, asm and opt.
type optFlags struct {
	level    *int
	passes   *string
	disable  *string
	overflow *string
}

func addOptFlags(fs *flag.FlagSet) *optFlags {
	return &optFlags{
		level:    fs.Int("O", 0, "NEX optimization level 0..3"),
		passes:   fs.String("passes", "", "comma-separated NEX pass pipeline (overrides -O's)"),
		disable:  fs.String("disable", "", "comma-separated NEX passes to skip"),
		overflow: fs.String("overflow", "panic", "integer overflow in + - *: panic (default) or wrap"),
	}
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (o *optFlags) options(cmd string, stderr io.Writer) (driver.OptOptions, bool) {
	if *o.overflow != "panic" && *o.overflow != "wrap" {
		fmt.Fprintf(stderr, "nex %s: --overflow must be `panic` or `wrap`, not %q\n", cmd, *o.overflow)
		return driver.OptOptions{}, false
	}
	if *o.level < 0 || *o.level > 3 {
		fmt.Fprintf(stderr, "nex %s: -O must be 0..3\n", cmd)
		return driver.OptOptions{}, false
	}
	// The inspection commands verify the IR after every pass, so an
	// internal error names the pass that caused it.
	return driver.OptOptions{Level: *o.level, Wrap: *o.overflow == "wrap", Passes: splitList(*o.passes), Disable: splitList(*o.disable), VerifyEach: true}, true
}

func (c *cli) ir(args []string) int {
	fs := newFlags("ir", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	fn := fs.String("func", "", "show only this function")
	of := addOptFlags(fs)
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	oo, ok := of.options("ir", c.stderr)
	if !ok {
		return 2
	}
	f, ok := c.loadOne("ir", pos)
	if !ok {
		return 2
	}
	u := driver.Check(f)
	if u.Diags.HasErrors() {
		if *asJSON {
			out := header()
			out["success"] = false
			out["diagnostics"] = jsonDiags(u.Diags.All())
			c.writeJSON(out)
		} else {
			c.printDiags(u.Diags.All())
		}
		return 1
	}
	m, _, err := driver.LowerOptimized(u, oo)
	if err != nil {
		fmt.Fprintf(c.stderr, "nex ir: %v\n", err)
		return 2
	}
	if *asJSON {
		out := header()
		out["success"] = true
		out["ir"] = ir.ToJSON(m, *fn)
		c.writeJSON(out)
		return 0
	}
	if *fn != "" {
		for _, irf := range m.Funcs {
			if irf.Name == *fn || irf.Name == m.Name+"."+*fn {
				ir.WriteFunc(c.stdout, m, irf)
				return 0
			}
		}
		fmt.Fprintf(c.stderr, "nex ir: no function %q\n", *fn)
		return 2
	}
	ir.WriteText(c.stdout, m)
	return 0
}

func (c *cli) llvm(args []string) int {
	fs := newFlags("llvm", c.stderr)
	output := fs.String("o", "", "write to this file instead of stdout")
	target := fs.String("target", "", "LLVM target triple")
	of := addOptFlags(fs)
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	oo, ok := of.options("llvm", c.stderr)
	if !ok {
		return 2
	}
	f, ok := c.loadOne("llvm", pos)
	if !ok {
		return 2
	}
	u := driver.Check(f)
	c.printDiags(u.Diags.All())
	if u.Diags.HasErrors() {
		return 1
	}
	text, err := driver.EmitLLVMOptimized(u, llvm.Options{Triple: *target, WrapOverflow: oo.Wrap}, oo)
	if err != nil {
		fmt.Fprintf(c.stderr, "nex llvm: %v\n", err)
		return 2
	}
	if *output != "" {
		if err := os.WriteFile(*output, []byte(text), 0o644); err != nil {
			fmt.Fprintf(c.stderr, "nex llvm: %v\n", err)
			return 2
		}
		return 0
	}
	fmt.Fprint(c.stdout, text)
	return 0
}

type jsonSymbol struct {
	Name      string `json:"name"`
	Qualified string `json:"qualified_name"`
	Kind      string `json:"kind"`
	Type      string `json:"type"`
	Signature string `json:"signature"`
	Pub       bool   `json:"pub"`
	Value     string `json:"value,omitempty"` // constants only
	Doc       string `json:"doc"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
}

func symbolsOf(u *driver.Unit) []jsonSymbol {
	out := []jsonSymbol{}
	for _, s := range u.Info.Globals {
		p := u.File.Position(s.Ident.Sp.Start)
		js := jsonSymbol{
			Name: s.Name, Qualified: u.Info.Module + "." + s.Name, Kind: s.Kind.String(),
			Type: s.Type.String(), Pub: s.Pub, File: u.File.Name, Line: p.Line, Column: p.Column,
		}
		switch s.Kind {
		case semantic.SymFunc:
			js.Signature = signature(u.File, s)
			js.Doc = s.Fn.Doc
		case semantic.SymConst:
			js.Signature = "const " + s.Name + ": " + s.Type.String()
			js.Doc = s.ConstDecl.Doc
			if s.Value != nil {
				js.Value = s.Value.ExactString()
			}
		}
		out = append(out, js)
	}
	return out
}

// signature renders a function signature from source text up to the body.
func signature(f *source.File, s *semantic.Symbol) string {
	d := s.Fn
	end := d.Sp.End
	if d.Body != nil {
		end = d.Body.Sp.Start
	}
	start := d.Sp.Start
	sig := f.Text(source.Span{Start: start, End: end})
	sig = strings.Join(strings.Fields(sig), " ")
	return strings.TrimSuffix(sig, " ")
}

func (c *cli) symbols(args []string) int {
	fs := newFlags("symbols", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) == 0 {
		pos = []string{"."}
	}
	var syms []jsonSymbol
	var diags []*diagnostics.Diagnostic
	errs := 0
	for _, p := range pos {
		files, err := driver.CollectFiles(p)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex symbols: %v\n", err)
			return 2
		}
		for _, path := range files {
			f, err := driver.LoadFile(path)
			if err != nil {
				fmt.Fprintf(c.stderr, "nex symbols: %v\n", err)
				return 2
			}
			u := driver.Check(f)
			syms = append(syms, symbolsOf(u)...)
			diags = append(diags, u.Diags.All()...)
			errs += u.Diags.ErrorCount()
		}
	}
	sort.SliceStable(syms, func(i, j int) bool {
		if syms[i].File != syms[j].File {
			return syms[i].File < syms[j].File
		}
		return syms[i].Line < syms[j].Line
	})
	if *asJSON {
		out := header()
		out["symbols"] = syms
		out["diagnostics"] = jsonDiags(diags)
		c.writeJSON(out)
	} else {
		for _, s := range syms {
			fmt.Fprintf(c.stdout, "%s:%d:%d\t%s\t%s\n", s.File, s.Line, s.Column, s.Kind, s.Signature)
		}
	}
	if errs > 0 {
		return 1
	}
	return 0
}

// parsePosition parses "file:line:col". The file part may itself contain
// colons (Windows drive letters).
func parsePosition(s string) (file string, line, col int, err error) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return "", 0, 0, fmt.Errorf("expected file:line:col, got %q", s)
	}
	j := strings.LastIndex(s[:i], ":")
	if j < 0 {
		return "", 0, 0, fmt.Errorf("expected file:line:col, got %q", s)
	}
	line, err1 := strconv.Atoi(s[j+1 : i])
	col, err2 := strconv.Atoi(s[i+1:])
	if err1 != nil || err2 != nil || line < 1 || col < 1 {
		return "", 0, 0, fmt.Errorf("invalid position in %q", s)
	}
	return s[:j], line, col, nil
}

func offsetOf(f *source.File, line, col int) int {
	// Walk to the line start, then advance col-1 code points.
	off := 0
	for l := 1; l < line && off < len(f.Content); off++ {
		if f.Content[off] == '\n' {
			l++
		}
	}
	text := f.Content[off:]
	n := 0
	for i := range string(text) {
		if n == col-1 || text[i] == '\n' {
			return off + i
		}
		n++
	}
	return len(f.Content)
}

func (c *cli) typeAt(args []string) int {
	fs := newFlags("type", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(c.stderr, "nex type: expected file:line:col")
		return 2
	}
	path, line, col, err := parsePosition(pos[0])
	if err != nil {
		fmt.Fprintf(c.stderr, "nex type: %v\n", err)
		return 2
	}
	f, err := driver.LoadFile(path)
	if err != nil {
		fmt.Fprintf(c.stderr, "nex type: %v\n", err)
		return 2
	}
	u := driver.Check(f)
	off := offsetOf(f, line, col)
	var best ast.Expr
	for e := range u.Info.Types {
		sp := e.Span()
		if sp.Start <= off && off < sp.End {
			if best == nil || sp.End-sp.Start < best.Span().End-best.Span().Start {
				best = e
			}
		}
	}
	if best == nil {
		if *asJSON {
			out := header()
			out["found"] = false
			c.writeJSON(out)
		} else {
			fmt.Fprintf(c.stderr, "nex type: no expression at %s:%d:%d\n", path, line, col)
		}
		return 1
	}
	t := u.Info.Types[best]
	text := f.Text(best.Span())
	if *asJSON {
		out := header()
		out["found"] = true
		out["expression"] = text
		out["node"] = strings.TrimPrefix(fmt.Sprintf("%T", best), "*ast.")
		out["type"] = t.String()
		out["span"] = ast.MakeJSONSpan(f, best.Span())
		if v, ok := u.Info.Values[best]; ok {
			out["constant"] = v.ExactString()
		}
		c.writeJSON(out)
		return 0
	}
	fmt.Fprintf(c.stdout, "%s: %s\n", text, t)
	return 0
}
