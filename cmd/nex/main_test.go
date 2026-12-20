package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func writeTemp(t *testing.T, name, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExitCodes(t *testing.T) {
	good := writeTemp(t, "good.nex", "fn main() {\n    println(1)\n}\n")
	bad := writeTemp(t, "bad.nex", "fn main() {\n    println(x)\n}\n")
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"help"}, 0},
		{[]string{"version", "--json"}, 0},
		{[]string{"check", good}, 0},
		{[]string{"check", bad}, 1},
		{[]string{"check", "--brief", bad}, 1},
		{[]string{"check", filepath.Join(t.TempDir(), "missing.nex")}, 2},
		{[]string{"explain", "NEX-E-MUT-001"}, 0},
		{[]string{"explain", "NEX-E-NOPE-999"}, 2},
		{[]string{"fmt", "--check", good}, 0},
		{[]string{"frobnicate"}, 2},
		{[]string{"doc"}, 2},
	}
	for _, c := range cases {
		if got, _, stderr := runCLI(c.args...); got != c.want {
			t.Errorf("nex %s: exit %d, want %d; stderr: %s", strings.Join(c.args, " "), got, c.want, stderr)
		}
	}
}

func TestFmtCheckAndWrite(t *testing.T) {
	p := writeTemp(t, "m.nex", "fn main(){println(1+2)}\n")
	if code, out, _ := runCLI("fmt", "--check", p); code != 1 || !strings.Contains(out, "not formatted") {
		t.Fatalf("fmt --check on unformatted file: exit %d, output %q", code, out)
	}
	if code, _, stderr := runCLI("fmt", p); code != 0 {
		t.Fatalf("fmt: exit %d: %s", code, stderr)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "fn main() { println(1 + 2) }\n" {
		t.Fatalf("formatted file:\n%s", got)
	}
}

func TestFixWritesFile(t *testing.T) {
	p := writeTemp(t, "f.nex", "fn main() {\n    let x = 1\n    x += 1\n    println(x)\n}\n")
	if code, _, stderr := runCLI("fix", p); code != 0 {
		t.Fatalf("fix: exit %d: %s", code, stderr)
	}
	got, _ := os.ReadFile(p)
	if !strings.Contains(string(got), "let mut x = 1") {
		t.Fatalf("fixed file:\n%s", got)
	}
}

func TestCheckJSONIncludesFixes(t *testing.T) {
	p := writeTemp(t, "j.nex", "fn main() {\n    let x = 1\n    x += 1\n    println(x)\n}\n")
	_, out, _ := runCLI("check", "--json", p)
	var res struct {
		Diagnostics []struct {
			Code  string `json:"code"`
			Fixes []struct {
				Applicability string `json:"applicability"`
				Edits         []struct {
					NewText string `json:"new_text"`
					Line    int    `json:"line"`
					Column  int    `json:"column"`
				} `json:"edits"`
			} `json:"fixes"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Diagnostics) != 1 || len(res.Diagnostics[0].Fixes) != 1 {
		t.Fatalf("unexpected output: %s", out)
	}
	f := res.Diagnostics[0].Fixes[0]
	if f.Applicability != "always" || f.Edits[0].NewText != "mut " || f.Edits[0].Line != 2 || f.Edits[0].Column != 9 {
		t.Fatalf("unexpected fix: %+v", f)
	}
}

// mcpSession sends messages to the MCP server and returns its replies by id.
func mcpSession(t *testing.T, msgs ...string) map[float64]map[string]any {
	t.Helper()
	var out bytes.Buffer
	serveMCP(strings.NewReader(strings.Join(msgs, "\n")+"\n"), &out, &cli{stdout: &out, stderr: &out})
	replies := map[float64]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("server wrote invalid JSON %q: %v", line, err)
		}
		if m["jsonrpc"] != "2.0" {
			t.Fatalf("reply without jsonrpc 2.0: %s", line)
		}
		id, _ := m["id"].(float64)
		replies[id] = m
	}
	return replies
}

func toolText(t *testing.T, reply map[string]any) (string, bool) {
	t.Helper()
	res, ok := reply["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %v", reply)
	}
	content := res["content"].([]any)
	return content[0].(map[string]any)["text"].(string), res["isError"].(bool)
}

func TestMCP(t *testing.T) {
	r := mcpSession(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nex_check","arguments":{"source":"fn main() {\n    println(y)\n}\n"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nex_reference","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nex_format","arguments":{"source":"fn main(){println(1)}"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"nex_check","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"ping"}`,
		`not json`,
	)
	if len(r) != 9 { // 8 requests + the parse error (id null -> 0)
		t.Fatalf("got %d replies, want 9: %v", len(r), r)
	}
	init := r[1]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" {
		t.Errorf("protocol version %v", init["protocolVersion"])
	}
	tools := r[2]["result"].(map[string]any)["tools"].([]any)
	if len(tools) < 9 {
		t.Errorf("only %d tools", len(tools))
	}
	for _, tl := range tools {
		m := tl.(map[string]any)
		if m["name"] == "" || m["description"] == "" || m["inputSchema"] == nil {
			t.Errorf("incomplete tool definition: %v", m)
		}
	}
	text, isErr := toolText(t, r[3])
	if isErr || !strings.Contains(text, "NEX-E-NAME-001") || !strings.Contains(text, `"file": "main.nex"`) {
		t.Errorf("nex_check result (isError=%v):\n%s", isErr, text)
	}
	if text, _ := toolText(t, r[4]); !strings.Contains(text, "quick reference") {
		t.Errorf("nex_reference: %.200s", text)
	}
	if text, _ := toolText(t, r[5]); text != "fn main() { println(1) }\n" {
		t.Errorf("nex_format: %q", text)
	}
	if _, isErr := toolText(t, r[6]); !isErr {
		t.Errorf("nex_check without input should be a tool error")
	}
	if r[7]["error"] == nil {
		t.Errorf("unknown tool should be a JSON-RPC error: %v", r[7])
	}
	if r[0]["error"].(map[string]any)["code"].(float64) != -32700 {
		t.Errorf("parse error reply: %v", r[0])
	}
}
