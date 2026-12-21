package main

import (
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

func TestAbsoluteMatrix(t *testing.T) {
	rep := &report{Date: "2026-01-01", Runs: 3, Host: host{CPU: "CPU & test"}, Variants: []*variant{{ID: "nex", Label: "NEX", Lang: "nex"}, {ID: "go", Label: "Go", Lang: "go"}, {ID: "node", Label: "JavaScript (Node.js)", Lang: "js"}}, Benchmarks: []*benchResult{{Name: "work", Results: map[string]*sample{"nex": {Status: "ok", MedianMS: 12.3, BuildMS: 40, Size: 4096, Samples: []float64{10, 12.3, 15}}, "go": {Status: "ok", MedianMS: 1024.5, BuildMS: 50, Size: 8192}, "node": {Status: "missing"}}}}}
	for _, theme := range themes {
		for _, svg := range []string{reportChart(rep, theme)} {
			dec := xml.NewDecoder(strings.NewReader(svg))
			for {
				_, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if strings.Contains(svg, "×") {
				t.Fatal("relative score in SVG")
			}
			if !strings.Contains(svg, "CPU &amp; test") {
				t.Fatal("host metadata not escaped")
			}
		}
		svg := reportChart(rep, theme)
		for _, want := range []string{"12.3 ms", "1024.5 ms", "not measured", "JavaScript (Node.js)", "Compilation time", "Executable size", "Green: lowest measured value in row", "NEX performance matrix"} {
			if !strings.Contains(svg, want) {
				t.Errorf("missing %q", want)
			}
		}
		if svg != reportChart(rep, theme) {
			t.Fatal("nondeterministic output")
		}
	}
	if strings.Contains(summary(rep), "×") || strings.Contains(detailed(rep), "×") {
		t.Fatal("relative score in Markdown")
	}
	if !strings.Contains(detailed(rep), "15.0") {
		t.Fatal("missing P95")
	}
	dir := t.TempDir()
	if err := writeCharts(rep, dir); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected 2 theme variants, got %v (%v)", files, err)
	}
}

func TestPercentile95(t *testing.T) {
	v := []float64{10, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	if got := percentile95(v); got != "10.0" {
		t.Errorf("P95 = %s", got)
	}
	if v[0] != 10 {
		t.Fatal("mutated original data")
	}
	if percentile95(nil) != "—" {
		t.Fatal("missing sample should be unavailable")
	}
}
