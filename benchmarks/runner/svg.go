package main

// All charts use absolute measurements from the same report as the Markdown.
// Each workload has an independent, zero-based scale; bars are never clipped.
import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type theme struct {
	name, surface, panel, border, ink, muted, track string
	colors                                          map[string]string
}

var themes = []theme{
	{"light", "#f5f8fc", "#ffffff", "#dce4ef", "#17243a", "#52647b", "#e7edf5", map[string]string{"nex": "#257de0", "nex-unchecked": "#d65b22", "c": "#6962b8", "rust": "#ab563f", "go": "#087d9a", "js": "#9b7915"}},
	{"dark", "#0a1020", "#111c30", "#26354c", "#e8effb", "#a0b1c9", "#203047", map[string]string{"nex": "#66b4ff", "nex-unchecked": "#fa9258", "c": "#a6a0f4", "rust": "#e7a18e", "go": "#57d2e8", "js": "#e5c565"}},
}

func (t theme) color(v *variant) string {
	if c := t.colors[v.ID]; c != "" {
		return c
	}
	if c := t.colors[v.Lang]; c != "" {
		return c
	}
	return t.muted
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
func panelsAlt(rep *report) string {
	var parts []string
	for _, br := range rep.Benchmarks {
		parts = append(parts, panelAlt(runtimePanel(rep, br)))
	}
	return "Runtime in milliseconds, lower is better. " + strings.Join(parts, " ")
}
func summaryAlt(rep *report) string {
	var parts []string
	for _, p := range buildPanels(rep) {
		parts = append(parts, panelAlt(p))
	}
	return strings.Join(parts, " ")
}
func niceScale(max float64) float64 {
	if max <= 0 {
		return 1
	}
	step := math.Pow(10, math.Floor(math.Log10(max)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if step*m >= max {
			return step * m
		}
	}
	return max
}
func drawPanel(d *svgDoc, t theme, p chartPanel, x, y, w, h float64) {
	d.rect(x, y, w, h, 12, t.panel, t.border)
	d.text(x+16, y+27, 17, t.ink, "start", "700", p.title, false)
	d.text(x+16, y+47, 12, t.muted, "start", "400", p.sub, false)
	rows := append([]chartRow(nil), p.rows...)
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.status != "" || b.status != "" {
			return a.status == "" && b.status != ""
		}
		return a.value < b.value
	})
	max := 0.0
	for _, r := range rows {
		if r.status == "" {
			max = math.Max(max, r.value)
		}
	}
	scale := niceScale(max)
	x0, x1 := x+166, x+w-104
	plotW := x1 - x0
	for i, r := range rows {
		ry := y + 66 + 25*float64(i)
		weight := "400"
		if r.v.ID == "nex" || r.v.ID == "nex-unchecked" {
			weight = "700"
		}
		label := r.v.Label
		if r.v.ID == "nex" {
			label = "NEX (checked)"
		}
		if r.v.ID == "nex-unchecked" {
			label = "NEX (wrapping)"
		}
		d.text(x+16, ry+12, 12, t.ink, "start", weight, label, false)
		d.rect(x0, ry, plotW, 14, 4, t.track, "none")
		if r.status != "" {
			d.text(x1+8, ry+12, 10, t.muted, "start", "400", r.status, false)
			continue
		}
		d.rect(x0, ry, plotW*r.value/scale, 14, 4, t.color(r.v), "none")
		d.text(x+w-16, ry+12, 12, t.ink, "end", weight, p.format(r.value)+" "+p.unit, true)
	}
	axisY := y + 66 + 25*float64(len(rows)) + 7
	d.text(x0, axisY, 10, t.muted, "start", "400", "0", true)
	d.text(x1, axisY, 10, t.muted, "end", "400", p.format(scale)+" "+p.unit, true)
}
func dashboard(rep *report, t theme, title, subtitle string, panels []chartPanel) string {
	const pad = 20.0
	const gap = 16.0
	const top = 104.0
	d := &svgDoc{w: 1000}
	maxRows := 0
	var alt []string
	for _, p := range panels {
		if len(p.rows) > maxRows {
			maxRows = len(p.rows)
		}
		alt = append(alt, panelAlt(p))
	}
	panelH := 98 + 25*float64(maxRows)
	rowCount := (len(panels) + 1) / 2
	d.h = top + float64(rowCount)*panelH + float64(rowCount-1)*gap + 64
	d.begin(t, title, strings.Join(alt, " "))
	d.text(pad+4, 35, 13, t.colors["nex"], "start", "700", "NEX / PERFORMANCE", true)
	d.text(pad+4, 63, 24, t.ink, "start", "700", title, false)
	d.text(pad+4, 85, 13, t.muted, "start", "400", subtitle, false)
	d.text(d.w-pad-4, 36, 12, t.muted, "end", "500", rep.Date, true)
	w := (d.w - 2*pad - gap) / 2
	for i, p := range panels {
		panelWidth := w
		if i == len(panels)-1 && i%2 == 0 {
			panelWidth = d.w - 2*pad
		}
		drawPanel(d, t, p, pad+float64(i%2)*(w+gap), top+float64(i/2)*(panelH+gap), panelWidth, panelH)
	}
	d.text(pad+4, d.h-32, 12, t.muted, "start", "400", rep.Host.CPU, false)
	d.text(pad+4, d.h-14, 11, t.muted, "start", "400", fmt.Sprintf("%s · %s · %d logical CPUs · %d timed runs per workload", shortOS(rep.Host.OS), rep.Host.Arch, rep.Host.LogicalCPUs, rep.Runs), false)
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
func summaryChart(rep *report, t theme) string {
	return dashboard(rep, t, "Build & binary size", "Absolute measurements · native executables only · lower is better", buildPanels(rep))
}
func panelsChart(rep *report, t theme) string {
	var p []chartPanel
	for _, br := range rep.Benchmarks {
		p = append(p, runtimePanel(rep, br))
	}
	return dashboard(rep, t, "Runtime by workload", "Independent zero-based scales · milliseconds · lower is better", p)
}

// Distinct asset names prevent stale relative-ratio SVGs from being reused by GitHub image caches.
const runtimeAsset = "runtime-absolute-ms"
const buildAsset = "build-time-and-binary-size"

func writeCharts(rep *report, dir string) error {
	for _, t := range themes {
		files := map[string]string{buildAsset + "-" + t.name + ".svg": summaryChart(rep, t), runtimeAsset + "-" + t.name + ".svg": panelsChart(rep, t)}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
				return err
			}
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
