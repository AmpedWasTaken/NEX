// Command runner builds and runs the NEX benchmark suite and the equivalent
// programs in other languages, checks that every program prints the same
// output, and records timings.
//
// Run it from the repository root:
//
//	go run ./benchmarks/runner            # 10 timed runs per program
//	go run ./benchmarks/runner -runs 3    # quicker, noisier
//	go run ./benchmarks/runner -only fib  # one benchmark
//	go run ./benchmarks/runner -charts    # redraw charts and README from latest.json
//
// It writes benchmarks/results/latest.json, latest.md and the SVG charts and, unless
// -readme=false, replaces the section of README.md between the
// BENCHMARKS:START and BENCHMARKS:END markers.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/AmpedWasTaken/NEX/compiler/backend/toolchain"
)

// A variant is one way of building and running a benchmark.
type variant struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Lang    string `json:"language"`
	Checked bool   `json:"overflow_checked"`
	Command string `json:"command"`
	// build returns the command that compiles src into out; nil for
	// interpreted variants.
	build func(src, out string) *exec.Cmd `json:"-"`
	// run returns the command that runs the program.
	run func(bin, src string) *exec.Cmd `json:"-"`
}

type sample struct {
	Status   string    `json:"status"` // ok, build-failed, run-failed, wrong-output, missing
	Error    string    `json:"error,omitempty"`
	BuildMS  float64   `json:"build_ms,omitempty"`
	Size     int64     `json:"binary_bytes,omitempty"`
	MedianMS float64   `json:"median_ms,omitempty"`
	MinMS    float64   `json:"min_ms,omitempty"`
	MeanMS   float64   `json:"mean_ms,omitempty"`
	StdDevMS float64   `json:"stddev_ms,omitempty"`
	Samples  []float64 `json:"samples_ms,omitempty"`
}

type benchResult struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Output      string `json:"output"`
	// For long outputs Output holds only the first and last lines; the
	// whole output is identified by its size and SHA-256.
	OutputBytes  int                `json:"output_bytes,omitempty"`
	OutputSHA256 string             `json:"output_sha256,omitempty"`
	Results      map[string]*sample `json:"results"`
}

type host struct {
	CPU         string `json:"cpu"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	LogicalCPUs int    `json:"logical_cpus"`
}

type report struct {
	Date       string            `json:"date"`
	Host       host              `json:"host"`
	Runs       int               `json:"runs"`
	Toolchains map[string]string `json:"toolchains"`
	Variants   []*variant        `json:"variants"`
	Benchmarks []*benchResult    `json:"benchmarks"`
}

// fastest returns the lowest median among the variants with results.
func fastest(br *benchResult) float64 {
	best := 0.0
	for _, s := range br.Results {
		if ok(s) && (best == 0 || s.MedianMS < best) {
			best = s.MedianMS
		}
	}
	return best
}

func main() {
	runs := flag.Int("runs", 10, "timed runs per program")
	warmup := flag.Int("warmup", 2, "untimed runs per program after the verification run")
	only := flag.String("only", "", "comma-separated benchmark names to run (default: all)")
	updateReadme := flag.Bool("readme", true, "update the benchmark section of README.md")
	chartsOnly := flag.Bool("charts", false, "only redraw the charts and the README section from results/latest.json")
	flag.Parse()
	if *chartsOnly {
		if err := redraw(*updateReadme); err != nil {
			fmt.Fprintln(os.Stderr, "runner:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(*runs, *warmup, *only, *updateReadme); err != nil {
		fmt.Fprintln(os.Stderr, "runner:", err)
		os.Exit(1)
	}
}

func run(runs, warmup int, only string, updateReadme bool) error {
	if runs < 1 {
		return errors.New("-runs must be at least 1")
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "nex-bench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	names, descs, err := benchmarks(root, only)
	if err != nil {
		return err
	}

	fmt.Println("building nex ...")
	nexBin := filepath.Join(tmp, exe("nex"))
	if out, err := exec.Command("go", "build", "-o", nexBin, filepath.Join(root, "cmd", "nex")).CombinedOutput(); err != nil {
		return fmt.Errorf("building nex: %v\n%s", err, out)
	}

	variants, versions, notes := detect(nexBin, tmp)
	for _, n := range notes {
		fmt.Println("note:", n)
	}
	if err := warmGo(variants, tmp); err != nil {
		return err
	}

	rep := &report{
		Date:       time.Now().Format("2006-01-02"),
		Host:       hostInfo(),
		Runs:       runs,
		Toolchains: versions,
		Variants:   variants,
	}

	for _, name := range names {
		br := &benchResult{Name: name, Description: descs[name], Results: map[string]*sample{}}
		rep.Benchmarks = append(rep.Benchmarks, br)
		fmt.Printf("\n== %s: %s\n", name, br.Description)

		// Build and verify every variant.
		bins := map[string]string{}
		srcs := map[string]string{}
		var ready []*variant
		for _, v := range variants {
			s := &sample{}
			br.Results[v.ID] = s
			src := sourcePath(root, v.Lang, name)
			if _, err := os.Stat(src); err != nil {
				s.Status = "missing"
				continue
			}
			srcs[v.ID] = src
			bin := filepath.Join(tmp, name+"-"+v.ID)
			if v.build != nil {
				bin = exe(bin)
				cmd := v.build(src, bin)
				cmd.Dir = tmp
				start := time.Now()
				out, err := cmd.CombinedOutput()
				s.BuildMS = ms(time.Since(start))
				if err != nil {
					s.Status, s.Error = "build-failed", firstLines(string(out), 5)
					fmt.Printf("  %-16s build failed: %s\n", v.ID, s.Error)
					continue
				}
				if fi, err := os.Stat(bin); err == nil {
					s.Size = fi.Size()
				}
			}
			bins[v.ID] = bin
			out, _, err := execute(v.run(bin, src), tmp)
			if err != nil {
				s.Status, s.Error = "run-failed", err.Error()
				fmt.Printf("  %-16s run failed: %v\n", v.ID, err)
				continue
			}
			if br.Output == "" {
				br.Output = out
			} else if out != br.Output {
				s.Status = "wrong-output"
				s.Error = fmt.Sprintf("printed %q, expected %q", clip(out), clip(br.Output))
				fmt.Printf("  %-16s WRONG OUTPUT: %s\n", v.ID, s.Error)
				continue
			}
			s.Status = "ok"
			ready = append(ready, v)
		}

		// Untimed warm-up: the first runs of a new executable are slowed
		// down by the operating system (on Windows, by malware scanning).
		for w := 0; w < warmup; w++ {
			for _, v := range ready {
				execute(v.run(bins[v.ID], srcs[v.ID]), tmp)
			}
		}

		// Timed runs, interleaved and rotated so that no variant always
		// runs first or last in a round.
		for r := 0; r < runs; r++ {
			for k := range ready {
				v := ready[(k+r)%len(ready)]
				s := br.Results[v.ID]
				_, d, err := execute(v.run(bins[v.ID], srcs[v.ID]), tmp)
				if err != nil {
					s.Status, s.Error = "run-failed", err.Error()
					continue
				}
				s.Samples = append(s.Samples, ms(d))
			}
		}
		for _, v := range ready {
			s := br.Results[v.ID]
			if s.Status == "ok" {
				summarize(s)
				fmt.Printf("  %-16s median %8.1f ms   min %8.1f ms   ±%4.1f%%\n", v.ID, s.MedianMS, s.MinMS, 100*s.StdDevMS/s.MeanMS)
			}
		}
	}

	resDir := filepath.Join(root, "benchmarks", "results")
	if err := os.MkdirAll(resDir, 0o755); err != nil {
		return err
	}
	if err := writeResults(rep, resDir); err != nil {
		return err
	}
	fmt.Println("\nwrote benchmarks/results/latest.json, latest.md and charts")
	if updateReadme {
		if only != "" {
			fmt.Println("README.md not updated: -only was given")
			return nil
		}
		if err := replaceSection(filepath.Join(root, "README.md"), summary(rep)); err != nil {
			return err
		}
		fmt.Println("updated README.md")
	}
	for _, br := range rep.Benchmarks {
		for _, s := range br.Results {
			if s.Status != "ok" && s.Status != "missing" {
				return errors.New("some programs failed; see above")
			}
		}
	}
	return nil
}

// detect finds the toolchains and returns the variants that can be used.
func detect(nexBin, tmp string) ([]*variant, map[string]string, []string) {
	versions := map[string]string{}
	var notes []string
	var vs []*variant
	runBin := func(bin, _ string) *exec.Cmd { return exec.Command(bin) }

	versions["nex"] = firstLine(output(nexBin, "version"))
	clang, clangErr := toolchain.Find()
	if clangErr == nil {
		versions["clang"] = firstLine(output(clang.Path, "--version"))
	}
	vs = append(vs, &variant{
		ID: "nex", Label: "NEX", Lang: "nex", Checked: true,
		Command: "nex build --release (clang -O2)",
		build: func(src, out string) *exec.Cmd {
			return exec.Command(nexBin, "build", "--release", src, "-o", out)
		},
		run: runBin,
	}, &variant{
		ID: "nex-unchecked", Label: "NEX (unchecked)", Lang: "nex",
		Command: "nex build --release --overflow wrap (clang -O2)",
		build: func(src, out string) *exec.Cmd {
			return exec.Command(nexBin, "build", "--release", "--overflow", "wrap", src, "-o", out)
		},
		run: runBin,
	})
	if clangErr == nil {
		vs = append(vs,
			&variant{
				ID: "c-clang", Label: "C (clang)", Lang: "c",
				Command: "clang -O2",
				build: func(src, out string) *exec.Cmd {
					return exec.Command(clang.Path, "-O2", src, "-o", out)
				},
				run: runBin,
			},
			&variant{
				ID: "c-clang-checked", Label: "C (clang, checked)", Lang: "c", Checked: true,
				Command: "clang -O2 -fsanitize=signed-integer-overflow,unsigned-integer-overflow,integer-divide-by-zero -fsanitize-trap=all",
				build: func(src, out string) *exec.Cmd {
					return exec.Command(clang.Path, "-O2",
						"-fsanitize=signed-integer-overflow,unsigned-integer-overflow,integer-divide-by-zero",
						"-fsanitize-trap=all", src, "-o", out)
				},
				run: runBin,
			})
	} else {
		notes = append(notes, "clang not found: NEX and C (clang) cannot be built")
	}
	if gcc, err := exec.LookPath("gcc"); err == nil {
		versions["gcc"] = firstLine(output(gcc, "--version"))
		vs = append(vs, &variant{
			ID: "c-gcc", Label: "C (gcc)", Lang: "c", Command: "gcc -O2",
			build: func(src, out string) *exec.Cmd { return exec.Command(gcc, "-O2", src, "-o", out) },
			run:   runBin,
		})
	} else {
		notes = append(notes, "gcc not found")
	}
	if rustc, err := exec.LookPath("rustc"); err == nil {
		versions["rustc"] = firstLine(output(rustc, "--version"))
		rust := func(checked bool) func(src, out string) *exec.Cmd {
			return func(src, out string) *exec.Cmd {
				args := []string{"--edition", "2021", "-C", "opt-level=3"}
				if checked {
					args = append(args, "-C", "overflow-checks=on")
				}
				return exec.Command(rustc, append(args, "-o", out, src)...)
			}
		}
		vs = append(vs,
			&variant{ID: "rust", Label: "Rust", Lang: "rust", Command: "rustc -C opt-level=3 (cargo release default)", build: rust(false), run: runBin},
			&variant{ID: "rust-checked", Label: "Rust (checked)", Lang: "rust", Checked: true, Command: "rustc -C opt-level=3 -C overflow-checks=on", build: rust(true), run: runBin})
	} else {
		notes = append(notes, "rustc not found")
	}
	if goBin, err := exec.LookPath("go"); err == nil {
		versions["go"] = firstLine(output(goBin, "version"))
		cache := filepath.Join(tmp, "gocache")
		vs = append(vs, &variant{
			ID: "go", Label: "Go", Lang: "go", Command: "go build",
			build: func(src, out string) *exec.Cmd {
				cmd := exec.Command(goBin, "build", "-o", out, src)
				cmd.Env = append(os.Environ(), "GOCACHE="+cache, "GOFLAGS=")
				return cmd
			},
			run: runBin,
		})
	} else {
		notes = append(notes, "go not found")
	}
	if node, err := exec.LookPath("node"); err == nil {
		versions["node"] = "Node.js " + firstLine(output(node, "--version"))
		vs = append(vs, &variant{
			ID: "node", Label: "JavaScript (Node.js)", Lang: "js", Command: "node",
			run: func(_, src string) *exec.Cmd { return exec.Command(node, src) },
		})
	} else {
		notes = append(notes, "node not found")
	}
	return vs, versions, notes
}

// warmGo fills a fresh Go build cache with the standard library, so that
// the measured Go build time covers compiling and linking the benchmark,
// as it does for the other compilers, and not compiling the runtime.
func warmGo(vs []*variant, tmp string) error {
	for _, v := range vs {
		if v.ID != "go" {
			continue
		}
		dir := filepath.Join(tmp, "gowarm")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		src := filepath.Join(dir, "main.go")
		if err := os.WriteFile(src, []byte("package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(1) }\n"), 0o644); err != nil {
			return err
		}
		fmt.Println("warming the Go build cache ...")
		if out, err := v.build(src, filepath.Join(dir, exe("warm"))).CombinedOutput(); err != nil {
			return fmt.Errorf("warming Go cache: %v\n%s", err, out)
		}
	}
	return nil
}

func execute(cmd *exec.Cmd, dir string) (string, time.Duration, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.Dir = &stdout, &stderr, dir
	start := time.Now()
	err := cmd.Run()
	d := time.Since(start)
	if err != nil {
		return "", d, fmt.Errorf("%v: %s", err, firstLines(stderr.String(), 3))
	}
	return strings.ReplaceAll(stdout.String(), "\r\n", "\n"), d, nil
}

func summarize(s *sample) {
	x := append([]float64(nil), s.Samples...)
	sort.Float64s(x)
	n := len(x)
	if n == 0 {
		return
	}
	if n%2 == 1 {
		s.MedianMS = x[n/2]
	} else {
		s.MedianMS = (x[n/2-1] + x[n/2]) / 2
	}
	s.MinMS = x[0]
	sum := 0.0
	for _, v := range x {
		sum += v
	}
	s.MeanMS = sum / float64(n)
	if n > 1 {
		ss := 0.0
		for _, v := range x {
			ss += (v - s.MeanMS) * (v - s.MeanMS)
		}
		s.StdDevMS = math.Sqrt(ss / float64(n-1))
	}
	s.MedianMS, s.MinMS, s.MeanMS, s.StdDevMS = round1(s.MedianMS), round1(s.MinMS), round1(s.MeanMS), round1(s.StdDevMS)
	for i := range s.Samples {
		s.Samples[i] = round1(s.Samples[i])
	}
}

// benchmarks lists the benchmarks: one per benchmarks/nex/*.nex file, with
// the description taken from its first line comment.
func benchmarks(root, only string) ([]string, map[string]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "benchmarks", "nex", "*.nex"))
	if err != nil {
		return nil, nil, err
	}
	want := map[string]bool{}
	for _, n := range strings.Split(only, ",") {
		if n = strings.TrimSpace(n); n != "" {
			want[n] = true
		}
	}
	filter := len(want) > 0
	var names []string
	descs := map[string]string{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".nex")
		if filter && !want[name] {
			continue
		}
		delete(want, name)
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		line, _, _ := strings.Cut(string(src), "\n")
		descs[name] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "//"))
		names = append(names, name)
	}
	for n := range want {
		return nil, nil, fmt.Errorf("unknown benchmark %q", n)
	}
	if len(names) == 0 {
		return nil, nil, errors.New("no benchmarks found in benchmarks/nex")
	}
	return names, descs, nil
}

func sourcePath(root, lang, name string) string {
	b := filepath.Join(root, "benchmarks")
	switch lang {
	case "go":
		return filepath.Join(b, "go", name, "main.go")
	case "rust":
		return filepath.Join(b, "rust", name+".rs")
	default:
		return filepath.Join(b, lang, name+"."+lang)
	}
}

// ---- reports ----

func ok(s *sample) bool { return s != nil && s.Status == "ok" && s.MedianMS > 0 }

// geomean returns the geometric mean of the variant's time relative to the
// fastest variant of each benchmark, over the benchmarks where both have results, and their count.
func geomean(rep *report, id string) (float64, int) {
	logSum, n := 0.0, 0
	for _, br := range rep.Benchmarks {
		s, best := br.Results[id], fastest(br)
		if ok(s) && best > 0 {
			logSum += math.Log(s.MedianMS / best)
			n++
		}
	}
	if n == 0 {
		return 0, 0
	}
	return math.Exp(logSum / float64(n)), n
}

func cell(br *benchResult, id string) string {
	s := br.Results[id]
	switch {
	case s == nil || s.Status == "missing":
		return "—"
	case !ok(s):
		return s.Status
	}
	return fmt.Sprintf("%s (%.2f×)", fmtMS(s.MedianMS), s.MedianMS/fastest(br))
}

func fmtMS(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

func fmtSize(b int64) string {
	if b >= 1<<20 {
		return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%.0f KiB", float64(b)/1024)
}

func header(rep *report) string {
	return fmt.Sprintf("%s, %s (%s, %d logical CPUs), %s. Median of %d runs.",
		rep.Host.CPU, rep.Host.OS, rep.Host.Arch, rep.Host.LogicalCPUs, rep.Date, rep.Runs)
}

// summary is the README section.
func summary(rep *report) string {
	var b strings.Builder
	b.WriteString(pictureHTML("summary", summaryAlt(rep)))
	b.WriteString("\n")
	b.WriteString(pictureHTML("benchmarks", panelsAlt(rep)))
	b.WriteString("\n")
	b.WriteString(computeOnly(rep))
	fmt.Fprintf(&b, "Measured on %s Times are wall-clock milliseconds, including process start-up; in parentheses, time relative to the fastest program for that benchmark (1.00× = fastest; lower is better). **Checked** builds trap on integer overflow, as NEX does by default; **unchecked** NEX is built with `--overflow wrap`, which makes `+`, `-` and `*` wrap like C, Go and Rust release builds (division by zero and invalid shifts are still checked).\n\n", header(rep))
	b.WriteString("| Benchmark |")
	for _, v := range rep.Variants {
		fmt.Fprintf(&b, " %s |", v.Label)
	}
	b.WriteString("\n|---|")
	for range rep.Variants {
		b.WriteString("---:|")
	}
	b.WriteString("\n")
	for _, br := range rep.Benchmarks {
		fmt.Fprintf(&b, "| `%s` |", br.Name)
		for _, v := range rep.Variants {
			fmt.Fprintf(&b, " %s |", cell(br, v.ID))
		}
		b.WriteString("\n")
	}
	b.WriteString("| **Geometric mean vs fastest** |")
	for _, v := range rep.Variants {
		g, n := geomean(rep, v.ID)
		switch {
		case n == 0:
			b.WriteString(" — |")
		case n < len(rep.Benchmarks):
			fmt.Fprintf(&b, " **%.2f×** (%d of %d) |", g, n, len(rep.Benchmarks))
		default:
			fmt.Fprintf(&b, " **%.2f×** |", g)
		}
	}
	b.WriteString("\n\n")

	b.WriteString("Build time and executable size (median over the benchmarks):\n\n| | Build time | Executable size |\n|---|---:|---:|\n")
	for _, v := range rep.Variants {
		bt, sz := buildStats(rep, v.ID)
		if bt == 0 {
			continue // interpreted
		}
		fmt.Fprintf(&b, "| %s | %s ms | %s |\n", v.Label, fmtMS(bt), fmtSize(sz))
	}
	b.WriteString("\nBenchmarks:\n\n")
	for _, br := range rep.Benchmarks {
		fmt.Fprintf(&b, "- `%s` — %s\n", br.Name, br.Description)
	}
	b.WriteString("\nToolchains: ")
	b.WriteString(strings.Join(toolchainList(rep), "; "))
	b.WriteString(".\n\nMethod, caveats and per-run data: [benchmarks/README.md](benchmarks/README.md) and [benchmarks/results/latest.md](benchmarks/results/latest.md). Reproduce with `go run ./benchmarks/runner`.\n")
	return b.String()
}

func buildStats(rep *report, id string) (float64, int64) {
	var times []float64
	var sizes []int64
	for _, br := range rep.Benchmarks {
		if s := br.Results[id]; ok(s) {
			times = append(times, s.BuildMS)
			sizes = append(sizes, s.Size)
		}
	}
	if len(times) == 0 {
		return 0, 0
	}
	sort.Float64s(times)
	sort.Slice(sizes, func(i, j int) bool { return sizes[i] < sizes[j] })
	return times[len(times)/2], sizes[len(sizes)/2]
}

func toolchainList(rep *report) []string {
	keys := make([]string, 0, len(rep.Toolchains))
	for k := range rep.Toolchains {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		out = append(out, rep.Toolchains[k])
	}
	return out
}

// detailed is benchmarks/results/latest.md.
func detailed(rep *report) string {
	var b strings.Builder
	b.WriteString("# Benchmark results\n\nGenerated by `go run ./benchmarks/runner`; do not edit. Method: [../README.md](../README.md).\n\n")
	fmt.Fprintf(&b, "%s\n\n## Toolchains\n\n", header(rep))
	for _, t := range toolchainList(rep) {
		fmt.Fprintf(&b, "- %s\n", t)
	}
	b.WriteString("\n## Variants\n\n| Variant | Build command | Overflow checked |\n|---|---|---|\n")
	for _, v := range rep.Variants {
		c := "no"
		if v.Checked {
			c = "yes"
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s |\n", v.Label, v.Command, c)
	}
	for _, br := range rep.Benchmarks {
		if br.OutputSHA256 != "" {
			fmt.Fprintf(&b, "\n## %s\n\n%s\n\nOutput (identical for all variants; %d bytes, SHA-256 `%s`), first and last lines:\n\n```\n%s```\n\n", br.Name, br.Description, br.OutputBytes, br.OutputSHA256, br.Output)
		} else {
			fmt.Fprintf(&b, "\n## %s\n\n%s\n\nOutput (identical for all variants):\n\n```\n%s```\n\n", br.Name, br.Description, br.Output)
		}
		b.WriteString("| Variant | Median ms | Min ms | Std dev | vs fastest | Build ms | Size |\n|---|---:|---:|---:|---:|---:|---:|\n")
		for _, v := range rep.Variants {
			s := br.Results[v.ID]
			if s == nil || s.Status == "missing" {
				fmt.Fprintf(&b, "| %s | — | | | | | |\n", v.Label)
				continue
			}
			if !ok(s) {
				fmt.Fprintf(&b, "| %s | %s: %s | | | | | |\n", v.Label, s.Status, strings.ReplaceAll(s.Error, "|", "/"))
				continue
			}
			rel := ""
			rel = fmt.Sprintf("%.2f×", s.MedianMS/fastest(br))
			size, build := "", ""
			if v.build != nil {
				size, build = fmtSize(s.Size), fmtMS(s.BuildMS)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | ±%.1f%% | %s | %s | %s |\n",
				v.Label, fmtMS(s.MedianMS), fmtMS(s.MinMS), 100*s.StdDevMS/s.MeanMS, rel, build, size)
		}
	}
	return b.String()
}

func replaceSection(path, body string) error {
	const start, end = "<!-- BENCHMARKS:START -->", "<!-- BENCHMARKS:END -->"
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s := string(data)
	i, j := strings.Index(s, start), strings.Index(s, end)
	if i < 0 || j < i {
		return fmt.Errorf("%s has no %s ... %s section", path, start, end)
	}
	s = s[:i+len(start)] + "\n" + body + s[j:]
	return os.WriteFile(path, []byte(s), 0o644)
}

// ---- environment ----

func hostInfo() host {
	h := host{CPU: "unknown CPU", OS: runtime.GOOS, Arch: runtime.GOARCH, LogicalCPUs: runtime.NumCPU()}
	switch runtime.GOOS {
	case "windows":
		out := output("reg", "query", `HKLM\HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "/v", "ProcessorNameString")
		for _, line := range strings.Split(out, "\n") {
			if _, v, found := strings.Cut(line, "REG_SZ"); found {
				h.CPU = strings.TrimSpace(v)
			}
		}
		if v := strings.TrimSpace(output("cmd", "/c", "ver")); v != "" {
			h.OS = v
		}
	case "linux":
		h.CPU = fieldFromFile("/proc/cpuinfo", "model name", ":")
		if v := fieldFromFile("/etc/os-release", "PRETTY_NAME", "="); v != "" {
			h.OS = strings.Trim(v, `"`)
		}
	case "darwin":
		h.CPU = strings.TrimSpace(output("sysctl", "-n", "machdep.cpu.brand_string"))
		h.OS = "macOS " + strings.TrimSpace(output("sw_vers", "-productVersion"))
	}
	if h.CPU == "" {
		h.CPU = "unknown CPU"
	}
	return h
}

func fieldFromFile(path, key, sep string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, found := strings.Cut(sc.Text(), sep); found && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run the runner inside the NEX repository")
		}
		dir = parent
	}
}

func output(name string, args ...string) string {
	out, _ := exec.Command(name, args...).CombinedOutput()
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(l)
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, " / ")
}

func exe(path string) string {
	if runtime.GOOS == "windows" {
		return path + ".exe"
	}
	return path
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func summaryAlt(rep *report) string {
	var parts []string
	for _, v := range rep.Variants {
		if g, n := geomean(rep, v.ID); n > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", v.Label, fmtRatio(g)))
		}
	}
	return "Bar chart of the geometric mean of time relative to the fastest program, lower is better: " + strings.Join(parts, ", ") + "."
}

// redraw regenerates the charts and the README section from latest.json.
func redraw(updateReadme bool) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	resDir := filepath.Join(root, "benchmarks", "results")
	js, err := os.ReadFile(filepath.Join(resDir, "latest.json"))
	if err != nil {
		return err
	}
	var rep report
	if err := json.Unmarshal(js, &rep); err != nil {
		return err
	}
	if err := writeResults(&rep, resDir); err != nil {
		return err
	}
	fmt.Println("wrote benchmarks/results")
	if updateReadme {
		if err := replaceSection(filepath.Join(root, "README.md"), summary(&rep)); err != nil {
			return err
		}
		fmt.Println("updated README.md")
	}
	return nil
}

// writeResults writes latest.json, latest.md and the charts.
func writeResults(rep *report, resDir string) error {
	for _, br := range rep.Benchmarks {
		compactOutput(br)
	}
	js, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(resDir, "latest.json"), append(js, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(resDir, "latest.md"), []byte(detailed(rep)), 0o644); err != nil {
		return err
	}
	return writeCharts(rep, resDir)
}

// compactOutput replaces an output longer than a few lines by its first
// and last lines, keeping its size and hash.
func compactOutput(br *benchResult) {
	if len(br.Output) <= 1024 || br.OutputSHA256 != "" {
		return
	}
	sum := sha256.Sum256([]byte(br.Output))
	br.OutputSHA256 = hex.EncodeToString(sum[:])
	br.OutputBytes = len(br.Output)
	lines := strings.Split(strings.TrimSuffix(br.Output, "\n"), "\n")
	br.Output = fmt.Sprintf("%s\n... (%d lines in all)\n%s\n", strings.Join(lines[:3], "\n"), len(lines), lines[len(lines)-1])
}

func clip(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

// outputBenchmarks measure I/O rather than generated code.
var outputBenchmarks = map[string]bool{"printnum": true}

// computeOnly states the geometric means without the output benchmarks,
// because one fast or slow I/O library can move the overall mean a lot.
func computeOnly(rep *report) string {
	sub := &report{Variants: rep.Variants}
	for _, br := range rep.Benchmarks {
		if !outputBenchmarks[br.Name] {
			sub.Benchmarks = append(sub.Benchmarks, br)
		}
	}
	if len(sub.Benchmarks) == len(rep.Benchmarks) || len(sub.Benchmarks) == 0 {
		return ""
	}
	var parts []string
	for _, v := range rep.Variants {
		if g, n := geomean(sub, v.ID); n > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", v.Label, fmtRatio(g)))
		}
	}
	return fmt.Sprintf("The overall means include `printnum`, where the speed of each language's output library dominates. Over the %d compute kernels alone, the geometric means relative to the fastest program are: %s.\n\n",
		len(sub.Benchmarks), strings.Join(parts, ", "))
}
