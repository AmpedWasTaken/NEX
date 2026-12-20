package main

// SVG charts for the README, generated from the benchmark report so that the
// pictures can never disagree with the numbers. Each chart is written in a
// light and a dark version; the README picks one with <picture>.
//
// Design: NEX is highlighted in two categorical colors (default build and
// --overflow wrap); every other program is a neutral gray and is identified
// by its row label, never by color. Bars are thin with a rounded data end;
// gridlines are hairlines. The README keeps the full table, so the charts
// label values selectively.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type theme struct {
	name                string
	surface, border     string
	ink, ink2           string // primary and secondary text
	grid, axis          string
	nex, nexWrap, other string
	breakMark           string // the gap drawn across a clipped bar
}

var themes = []theme{
	{
		name: "light", surface: "#ffffff", border: "#d1d9e0",
		ink: "#1f2328", ink2: "#59636e", grid: "#eaeef2", axis: "#c8d1da",
		nex: "#257de0", nexWrap: "#f47230", other: "#b4bcc6", breakMark: "#ffffff",
	},
	{
		name: "dark", surface: "#0d1117", border: "#30363d",
		ink: "#e6edf3", ink2: "#9198a1", grid: "#21262d", axis: "#3d444d",
		nex: "#338ced", nexWrap: "#e76624", other: "#4f5864", breakMark: "#0d1117",
	},
}

const fontSans = `system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif`

func (t theme) barColor(id string) string {
	switch id {
	case "nex":
		return t.nex
	case "nex-unchecked":
		return t.nexWrap
	}
	return t.other
}

func isNex(id string) bool { return id == "nex" || id == "nex-unchecked" }

type svgDoc struct {
	b    strings.Builder
	w, h float64
}

func (d *svgDoc) f(format string, args ...any) { fmt.Fprintf(&d.b, format, args...) }

func (d *svgDoc) text(x, y float64, size float64, fill, anchor, weight, s string) {
	d.f(`<text x="%.1f" y="%.1f" font-size="%.1f" fill="%s" text-anchor="%s" font-weight="%s">%s</text>`+"\n",
		x, y, size, fill, anchor, weight, xmlEscape(s))
}

// bar draws a horizontal bar from x0 with a square start and a 4px rounded
// end.
func (d *svgDoc) bar(x0, y, w, h float64, fill string) {
	r := 4.0
	if w < 2*r {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	d.f(`<path d="M%.1f %.1fh%.1fa%.1f %.1f 0 0 1 %.1f %.1fv%.1fa%.1f %.1f 0 0 1 %.1f %.1fh%.1fz" fill="%s"/>`+"\n",
		x0, y, w-r, r, r, r, r, h-2*r, r, r, -r, r, -(w - r), fill)
}

func (d *svgDoc) line(x1, y1, x2, y2 float64, stroke string, width float64, dash string) {
	extra := ""
	if dash != "" {
		extra = fmt.Sprintf(` stroke-dasharray="%s"`, dash)
	}
	d.f(`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="%.1f"%s/>`+"\n", x1, y1, x2, y2, stroke, width, extra)
}

func (d *svgDoc) begin(t theme, title, desc string) {
	d.f(`<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-labelledby="t d" font-family="%s">`+"\n",
		d.w, d.h, d.w, d.h, fontSans)
	d.f("<title id=\"t\">%s</title>\n<desc id=\"d\">%s</desc>\n", xmlEscape(title), xmlEscape(desc))
	d.f(`<rect x="0.5" y="0.5" width="%.0f" height="%.0f" rx="10" fill="%s" stroke="%s"/>`+"\n", d.w-1, d.h-1, t.surface, t.border)
}

func (d *svgDoc) end() string {
	d.b.WriteString("</svg>\n")
	return d.b.String()
}

// legend draws the three keys and returns nothing; y is the text baseline.
func (d *svgDoc) legend(t theme, x, y float64, rep *report) {
	keys := []struct{ color, label string }{
		{t.nex, "NEX (default: overflow-checked)"},
		{t.nexWrap, "NEX (unchecked: --overflow wrap)"},
		{t.other, "Other languages"},
	}
	for _, k := range keys {
		if !hasVariant(rep, k.label) {
			continue
		}
		d.f(`<rect x="%.1f" y="%.1f" width="12" height="12" rx="3" fill="%s"/>`+"\n", x, y-10, k.color)
		d.text(x+18, y, 12.5, t.ink2, "start", "400", k.label)
		x += 18 + textWidth(k.label, 12.5) + 22
	}
}

func hasVariant(rep *report, legendLabel string) bool {
	switch legendLabel {
	case "NEX (default: overflow-checked)":
		return variantByID(rep, "nex") != nil
	case "NEX (unchecked: --overflow wrap)":
		return variantByID(rep, "nex-unchecked") != nil
	}
	return true
}

func variantByID(rep *report, id string) *variant {
	for _, v := range rep.Variants {
		if v.ID == id {
			return v
		}
	}
	return nil
}

// textWidth estimates the rendered width of s in the sans font.
func textWidth(s string, size float64) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case strings.ContainsRune("il.,:;|!'()[] ", r):
			w += 0.3
		case strings.ContainsRune("mwMW", r):
			w += 0.85
		case r >= 'A' && r <= 'Z':
			w += 0.66
		default:
			w += 0.55
		}
	}
	return w * size
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func fmtRatio(r float64) string {
	if r >= 10 {
		return fmt.Sprintf("%.0f×", r)
	}
	return fmt.Sprintf("%.2f×", r)
}

// summaryChart: one bar per program, the geometric mean of its time
// relative to the fastest program, sorted fastest first.
func summaryChart(rep *report, t theme) string {
	type row struct {
		v    *variant
		g    float64
		n    int
		note string
	}
	var rows []row
	for _, v := range rep.Variants {
		g, n := geomean(rep, v.ID)
		if n == 0 {
			continue
		}
		r := row{v: v, g: g, n: n}
		if n < len(rep.Benchmarks) {
			r.note = fmt.Sprintf(" (%d of %d)", n, len(rep.Benchmarks))
		}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].g < rows[j].g })

	const (
		pad      = 24.0
		labelW   = 200.0
		pitch    = 30.0
		barH     = 16.0
		top      = 108.0
		valueGap = 64.0
	)
	d := &svgDoc{w: 880}
	d.h = top + pitch*float64(len(rows)) + 62
	maxG := 1.0
	for _, r := range rows {
		maxG = math.Max(maxG, r.g)
	}
	scaleMax := math.Ceil(maxG*2) / 2
	x0, x1 := pad+labelW, d.w-pad-valueGap
	sx := func(v float64) float64 { return x0 + (x1-x0)*v/scaleMax }

	var alt []string
	for _, r := range rows {
		alt = append(alt, fmt.Sprintf("%s %s%s", r.v.Label, fmtRatio(r.g), r.note))
	}
	d.begin(t, "Benchmarks: time relative to the fastest program, geometric mean",
		fmt.Sprintf("Horizontal bar chart, lower is better, over %d benchmarks: %s.", len(rep.Benchmarks), strings.Join(alt, "; ")))
	d.text(pad, 38, 17, t.ink, "start", "600", "Overall speed: time relative to the fastest program")
	d.text(pad, 60, 13, t.ink2, "start", "400",
		fmt.Sprintf("Geometric mean over %d benchmarks, including the output benchmark printnum · 1.00× = fastest on every benchmark · lower is better", len(rep.Benchmarks)))
	d.legend(t, pad, 88, rep)

	plotTop, plotBottom := top-12, top+pitch*float64(len(rows))-12
	for v := 0.0; v <= scaleMax+1e-9; v += 0.5 {
		x := sx(v)
		col := t.grid
		if v == 0 {
			col = t.axis
		}
		d.line(x, plotTop, x, plotBottom, col, 1, "")
		d.text(x, plotBottom+18, 12, t.ink2, "middle", "400", strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", v), "0"), ".")+"×")
	}
	for i, r := range rows {
		y := top + pitch*float64(i)
		weight := "400"
		if isNex(r.v.ID) {
			weight = "600"
		}
		d.text(x0-12, y+barH/2+4.5, 13, t.ink, "end", weight, r.v.Label)
		d.bar(x0, y, sx(r.g)-x0, barH, t.barColor(r.v.ID))
		d.text(sx(r.g)+8, y+barH/2+4.5, 12.5, t.ink, "start", weight, fmtRatio(r.g)+r.note)
	}
	d.text(x0+(x1-x0)/2, plotBottom+40, 12, t.ink2, "middle", "400", "time relative to the fastest program (geometric mean)")
	return d.end()
}

// panelsChart: small multiples, one panel per benchmark, the same programs
// in the same order in every panel, on a shared scale of time relative to
// the fastest program. Bars past the scale are cut and labeled.
func panelsChart(rep *report, t theme) string {
	const (
		pad     = 24.0
		labelW  = 150.0
		gapX    = 26.0
		cols    = 3
		pitch   = 18.0
		barH    = 11.0
		headH   = 40.0
		valueW  = 42.0
		capR    = 3.0
		top     = 104.0
		bottomH = 44.0
	)
	vs := []*variant{}
	for _, v := range rep.Variants {
		vs = append(vs, v)
	}
	n := len(rep.Benchmarks)
	rowsOfPanels := (n + cols - 1) / cols
	d := &svgDoc{w: 980}
	panelW := (d.w - 2*pad - labelW - gapX*(cols-1)) / cols
	panelH := headH + pitch*float64(len(vs)) + 30
	d.h = top + panelH*float64(rowsOfPanels) + 18*float64(rowsOfPanels-1) + bottomH

	d.begin(t, "Benchmarks: time of each program relative to the fastest, per benchmark",
		panelsAlt(rep))
	d.text(pad, 38, 17, t.ink, "start", "600", "Per benchmark: time relative to the fastest program")
	d.text(pad, 60, 13, t.ink2, "start", "400", "1× = the fastest program on that benchmark · lower is better · bars past 3× are cut and labeled")
	d.legend(t, pad, 86, rep)

	for i, br := range rep.Benchmarks {
		c, r := i%cols, i/cols
		px := pad + labelW + float64(c)*(panelW+gapX)
		py := top + float64(r)*(panelH+18)
		best, bestID := fastest(br), ""
		for _, v := range vs {
			if s := br.Results[v.ID]; ok(s) && s.MedianMS == best {
				bestID = v.ID
				break
			}
		}
		d.text(px, py+14, 14, t.ink, "start", "600", br.Name)
		if bv := variantByID(rep, bestID); bv != nil {
			d.text(px, py+31, 11.5, t.ink2, "start", "400", fmt.Sprintf("fastest: %s, %s ms", bv.Label, fmtMS(best)))
		}
		x0, x1 := px, px+panelW-valueW
		sx := func(v float64) float64 { return x0 + (x1-x0)*v/capR }
		rowsTop := py + headH
		rowsBottom := rowsTop + pitch*float64(len(vs)) - (pitch - barH)
		for v := 0.0; v <= capR+1e-9; v++ {
			col := t.grid
			if v == 0 {
				col = t.axis
			}
			d.line(sx(v), rowsTop-4, sx(v), rowsBottom+4, col, 1, "")
			d.text(sx(v), rowsBottom+18, 11, t.ink2, "middle", "400", fmt.Sprintf("%.0f×", v))
		}
		for j, v := range vs {
			y := rowsTop + pitch*float64(j)
			if c == 0 {
				weight := "400"
				if isNex(v.ID) {
					weight = "600"
				}
				d.text(px-14, y+barH/2+4, 12, t.ink, "end", weight, v.Label)
			}
			s := br.Results[v.ID]
			if !ok(s) {
				d.text(x0+6, y+barH/2+4, 11, t.ink2, "start", "400", "—")
				continue
			}
			ratio := s.MedianMS / best
			w := sx(math.Min(ratio, capR)) - x0
			d.bar(x0, y, w, barH, t.barColor(v.ID))
			clipped := ratio > capR
			if clipped {
				// A slanted gap in the surface color marks the cut.
				bx := x0 + w - 14
				d.f(`<path d="M%.1f %.1fl4 %.1fM%.1f %.1fl4 %.1f" stroke="%s" stroke-width="2"/>`+"\n",
					bx, y-1, barH+2, bx+5, y-1, barH+2, t.breakMark)
			}
			if clipped || isNex(v.ID) {
				weight := "400"
				if isNex(v.ID) {
					weight = "600"
				}
				d.text(x0+w+5, y+barH/2+4, 11, t.ink, "start", weight, fmtRatio(ratio))
			}
		}
	}
	d.text(pad, d.h-18, 11.5, t.ink2, "start", "400",
		fmt.Sprintf("%s. Median of %d runs. All numbers: the table below and benchmarks/results/latest.md.", strings.TrimSuffix(hostLine(rep), "."), rep.Runs))
	return d.end()
}

func hostLine(rep *report) string {
	return fmt.Sprintf("%s, %s, %s", rep.Host.CPU, shortOS(rep.Host.OS), rep.Date)
}

func shortOS(s string) string {
	if strings.Contains(s, "Windows") {
		if i := strings.Index(s, "[Version "); i >= 0 {
			return "Windows " + strings.TrimSuffix(s[i+len("[Version "):], "]")
		}
	}
	return s
}

func panelsAlt(rep *report) string {
	var parts []string
	for _, br := range rep.Benchmarks {
		best := fastest(br)
		var cells []string
		for _, v := range rep.Variants {
			if s := br.Results[v.ID]; ok(s) {
				cells = append(cells, fmt.Sprintf("%s %s", v.Label, fmtRatio(s.MedianMS/best)))
			}
		}
		parts = append(parts, fmt.Sprintf("%s (fastest %s ms): %s", br.Name, fmtMS(best), strings.Join(cells, ", ")))
	}
	return "Small multiples of horizontal bar charts, lower is better. " + strings.Join(parts, ". ") + "."
}

// writeCharts writes the light and dark versions of both charts.
func writeCharts(rep *report, dir string) error {
	for _, t := range themes {
		files := map[string]string{
			"summary-" + t.name + ".svg":    summaryChart(rep, t),
			"benchmarks-" + t.name + ".svg": panelsChart(rep, t),
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// pictureHTML is the README markup for one chart.
func pictureHTML(base, alt string) string {
	return fmt.Sprintf(`<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/%[1]s-dark.svg">
  <img alt="%[2]s" src="benchmarks/results/%[1]s-light.svg" width="100%%">
</picture>
`, base, xmlEscape(alt))
}
