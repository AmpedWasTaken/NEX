package main

// All charts use absolute measurements from the same report as the Markdown.
// Each workload has an independent, zero-based scale; bars are never clipped.
import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type theme struct {
	name, surface, stripe, border, ink, muted, track, neutral, nex, wrap, highlight, best string
}

var themes = []theme{
	{"light", "#ffffff", "#f7f9fc", "#dce3ec", "#152235", "#506178", "#e7edf4", "#8796a9", "#1766ca", "#b95320", "#edf5ff", "#087347"},
	{"dark", "#0c1220", "#101827", "#283548", "#e6edf7", "#a3b2c7", "#253247", "#667a94", "#7bbaff", "#f3a46f", "#14253b", "#79e4b7"},
}

func (t theme) color(v *variant) string {
	switch v.ID {
	case "nex":
		return t.nex
	case "nex-unchecked":
		return t.wrap
	default:
		return t.neutral
	}
}

type svgDoc struct {
	b    strings.Builder
	w, h float64
}

func (d *svgDoc) f(format string, args ...any) { fmt.Fprintf(&d.b, format, args...) }
func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
func (d *svgDoc) text(x, y, size float64, fill, anchor, weight, s string, mono bool) {
	family := "system-ui, -apple-system, Segoe UI, sans-serif"
	if mono {
		family = "ui-monospace, SFMono-Regular, Consolas, monospace"
	}
	d.f(`<text x="%.1f" y="%.1f" font-size="%.1f" fill="%s" text-anchor="%s" font-weight="%s" font-family="%s">%s</text>`+"\n", x, y, size, fill, anchor, weight, family, xmlEscape(s))
}
func (d *svgDoc) rect(x, y, w, h, r float64, fill, stroke string) {
	d.f(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" fill="%s" stroke="%s"/>`+"\n", x, y, w, h, r, fill, stroke)
}
func (d *svgDoc) begin(t theme, title, desc string) {
	d.f(`<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-labelledby="title desc">`+"\n", d.w, d.h, d.w, d.h)
	d.f("<title id=\"title\">%s</title>\n<desc id=\"desc\">%s</desc>\n", xmlEscape(title), xmlEscape(desc))
	d.rect(.5, .5, d.w-1, d.h-1, 15, t.surface, t.border)
}
func (d *svgDoc) end() string { d.b.WriteString("</svg>\n"); return d.b.String() }

type chartRow struct {
	v      *variant
	value  float64
	status string
}
type chartPanel struct {
	title, sub, unit string
	rows             []chartRow
	format           func(float64) string
}

func runtimePanel(rep *report, br *benchResult) chartPanel {
	p := chartPanel{title: br.Name, sub: "Median wall-clock time", unit: "ms", format: fmtMS}
	for _, v := range rep.Variants {
		s := br.Results[v.ID]
		r := chartRow{v: v, status: "not measured"}
		if ok(s) {
			r.value = s.MedianMS
			r.status = ""
		} else if s != nil && s.Status != "missing" {
			r.status = s.Status
		}
		p.rows = append(p.rows, r)
	}
	return p
}
func buildPanels(rep *report) []chartPanel {
	p := chartPanel{title: "Compilation time", sub: "Median across measured workloads", unit: "ms", format: fmtMS}
	q := chartPanel{title: "Executable size", sub: "Median across measured workloads", unit: "KiB", format: func(n float64) string { return fmt.Sprintf("%.1f", n) }}
	for _, v := range rep.Variants {
		bt, sz := buildStats(rep, v.ID)
		if bt <= 0 || sz <= 0 {
			continue
		}
		p.rows = append(p.rows, chartRow{v: v, value: bt})
		q.rows = append(q.rows, chartRow{v: v, value: float64(sz) / 1024})
	}
	return []chartPanel{p, q}
}
func panelAlt(p chartPanel) string {
	parts := []string{p.title}
	for _, r := range p.rows {
		v := r.status
		if v == "" {
			v = p.format(r.value) + " " + p.unit
		}
		parts = append(parts, r.v.Label+": "+v)
	}
	return strings.Join(parts, "; ") + "."
}

// Fixed columns keep each compiler in the same position throughout the report.
// Bars within one row share a linear scale from zero to the largest observation.
func columnLabel(v *variant) (string, string) {
	switch v.ID {
	case "nex":
		return "NEX", "checked"
	case "nex-unchecked":
		return "NEX", "wrapping"
	case "c-clang":
		return "C", "Clang"
	case "c-clang-checked":
		return "C / Clang", "checked"
	case "c-gcc":
		return "C", "GCC"
	case "rust":
		return "Rust", "release"
	case "rust-checked":
		return "Rust", "checked"
	case "go":
		return "Go", ""
	case "node":
		return "JavaScript", "Node.js"
	default:
		return v.Label, ""
	}
}

func drawMatrixRow(d *svgDoc, t theme, p chartPanel, variants []*variant, y, left, colW, rowH float64, alternate bool) {
	if alternate {
		d.rect(16, y, d.w-32, rowH, 0, t.stripe, "none")
	}
	d.rect(16, y+rowH-0.5, d.w-32, 0.5, 0, t.border, "none")
	d.text(26, y+25, 14, t.ink, "start", "600", p.title, false)
	byID := map[string]chartRow{}
	max, min := 0.0, math.Inf(1)
	for _, r := range p.rows {
		byID[r.v.ID] = r
		if r.status == "" {
			max = math.Max(max, r.value)
			min = math.Min(min, r.value)
		}
	}
	for i, v := range variants {
		x := left + float64(i)*colW
		if v.ID == "nex" || v.ID == "nex-unchecked" {
			d.rect(x, y, colW, rowH, 0, t.highlight, "none")
		}
		r, exists := byID[v.ID]
		cx := x + colW/2
		if !exists || r.status != "" {
			label := "—"
			if exists && r.status != "not measured" {
				label = r.status
			}
			d.text(cx, y+25, 12, t.muted, "middle", "400", label, false)
			continue
		}
		color := t.ink
		weight := "400"
		if v.ID == "nex" || v.ID == "nex-unchecked" {
			weight = "700"
		}
		if r.value == min {
			color = t.best
			weight = "700"
		}
		d.text(cx, y+22, 13.5, color, "middle", weight, p.format(r.value)+" "+p.unit, true)
		bw := colW - 20
		d.rect(x+10, y+31, bw, 4, 2, t.track, "none")
		if max > 0 {
			d.rect(x+10, y+31, bw*r.value/max, 4, 2, t.color(v), "none")
		}
	}
}

func reportChart(rep *report, t theme) string {
	const left = 162.0
	const colW = 101.0
	const rowH = 43.0
	const headY = 108.0
	const runtimeY = 174.0
	d := &svgDoc{w: left + float64(len(rep.Variants))*colW + 16}
	var runtime []chartPanel
	for _, br := range rep.Benchmarks {
		runtime = append(runtime, runtimePanel(rep, br))
	}
	builds := buildPanels(rep)
	var desc []string
	for _, p := range append(append([]chartPanel(nil), runtime...), builds...) {
		desc = append(desc, panelAlt(p))
	}
	buildY := runtimeY + float64(len(runtime))*rowH + 42
	d.h = buildY + float64(len(builds))*rowH + 72
	d.begin(t, "NEX performance matrix", strings.Join(desc, " "))
	d.text(26, 38, 28, t.ink, "start", "700", "NEX", false)
	d.text(91, 38, 23, t.muted, "start", "400", "/ Benchmarks", false)
	d.text(d.w-26, 32, 12, t.muted, "end", "400", rep.Date, true)
	d.text(26, 64, 13, t.muted, "start", "400", fmt.Sprintf("%d workloads · median of %d runs · absolute measurements", len(runtime), rep.Runs), false)
	d.rect(26, 78, d.w-52, 1, 0, t.border, "none")
	d.text(26, headY+8, 12, t.muted, "start", "600", "WORKLOAD", false)
	for i, v := range rep.Variants {
		x := left + float64(i)*colW
		cx := x + colW/2
		label, sub := columnLabel(v)
		accent := t.ink
		if v.ID == "nex" || v.ID == "nex-unchecked" {
			accent = t.color(v)
			d.rect(x, headY-16, colW, 44, 0, t.highlight, "none")
			d.rect(x, headY-16, colW, 2, 0, accent, "none")
		}
		d.text(cx, headY+2, 14, accent, "middle", "700", label, false)
		d.text(cx, headY+19, 11, t.muted, "middle", "400", sub, false)
	}
	d.text(26, runtimeY-12, 13, t.ink, "start", "700", "Runtime", false)
	d.text(d.w-26, runtimeY-12, 11, t.muted, "end", "400", "Milliseconds · lower is better", false)
	for i, p := range runtime {
		drawMatrixRow(d, t, p, rep.Variants, runtimeY+float64(i)*rowH, left, colW, rowH, i%2 == 0)
	}
	d.text(26, buildY-12, 13, t.ink, "start", "700", "Build & size", false)
	d.text(d.w-26, buildY-12, 11, t.muted, "end", "400", "Median across measured native workloads", false)
	for i, p := range builds {
		drawMatrixRow(d, t, p, rep.Variants, buildY+float64(i)*rowH, left, colW, rowH, i%2 == 0)
	}
	d.text(26, d.h-45, 11, t.best, "start", "600", "Green: lowest measured value in row", false)
	d.text(d.w-26, d.h-45, 11, t.muted, "end", "400", "Bars: linear scale within each row · — not measured / not applicable", false)
	d.text(26, d.h-23, 11, t.muted, "start", "400", rep.Host.CPU, false)
	d.text(d.w-26, d.h-23, 11, t.muted, "end", "400", fmt.Sprintf("%s · %s · process startup included", shortOS(rep.Host.OS), rep.Host.Arch), false)
	return d.end()
}
func shortOS(s string) string {
	if strings.Contains(s, "Windows") {
		if i := strings.Index(s, "[Version "); i >= 0 {
			return "Windows " + strings.TrimSuffix(s[i+len("[Version "):], "]")
		}
	}
	return s
}

// Both theme variants are the same unified report, with distinct filenames
// from the previous assets to avoid GitHub serving cached older artwork.
const reportAsset = "nex-performance-matrix"

func writeCharts(rep *report, dir string) error {
	for _, t := range themes {
		if err := os.WriteFile(filepath.Join(dir, reportAsset+"-"+t.name+".svg"), []byte(reportChart(rep, t)), 0644); err != nil {
			return err
		}
	}
	return nil
}
func pictureHTML(base, alt string) string {
	return fmt.Sprintf(`<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/%[1]s-dark.svg">
  <img alt="%[2]s" src="benchmarks/results/%[1]s-light.svg" width="100%%">
</picture>
`, base, xmlEscape(alt))
}
