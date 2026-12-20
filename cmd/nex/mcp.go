package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/AmpedWasTaken/NEX/ai"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/internal/version"
)

// `nex mcp` serves the compiler to AI agents over the Model Context
// Protocol: JSON-RPC 2.0 messages, one per line, on stdin and stdout.
// Every tool returns the same JSON as the corresponding `nex ... --json`
// command, so agents can move between the CLI and MCP freely.

var mcpProtocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const mcpInstructions = `NEX is a small compiled systems language. Before writing NEX code, call nex_reference: features not listed there do not compile in this version. After writing code, call nex_check; apply fixes with nex_fix; run programs with nex_run. Diagnostics have stable codes; nex_explain explains a code with a failing and a corrected example.`

type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	call        func(c *cli, args map[string]any) (string, bool)
}

func schema(required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

var (
	srcProp  = str("NEX program text. Give either source or path.")
	pathProp = str("A .nex file (or, where noted, a directory). Give either source or path.")
)

func mcpTools() []*mcpTool {
	return []*mcpTool{
		{
			Name: "nex_reference", Title: "NEX language reference",
			Description: "Return the NEX quick reference: every feature that compiles in this version, on one page, plus the rules for writing NEX. Read it before writing NEX code.",
			InputSchema: schema(nil, map[string]any{}),
			call: func(c *cli, _ map[string]any) (string, bool) {
				return ai.QuickReference + "\n\n" + ai.SystemPrompt, false
			},
		},
		{
			Name: "nex_check", Title: "Check NEX code",
			Description: "Type-check NEX code without building it. Returns JSON diagnostics with stable codes, exact ranges, help text and machine-applicable fixes; success is true when there are no errors. path may be a directory.",
			InputSchema: schema(nil, map[string]any{"source": srcProp, "path": pathProp}),
			call: func(c *cli, a map[string]any) (string, bool) {
				return c.mcpOnInput(a, func(p string) []string { return []string{"check", "--json", p} })
			},
		},
		{
			Name: "nex_fix", Title: "Apply compiler fixes",
			Description: "Apply the compiler's machine-applicable fixes, re-checking until none remain. By default only fixes marked \"always\" (safe) are applied; all=true also applies \"maybe\" fixes such as typo corrections and conversions. Returns the fixed source text and the list of fixes. With path, the file is rewritten only if write=true.",
			InputSchema: schema(nil, map[string]any{
				"source": srcProp, "path": pathProp,
				"all":   boolean("Also apply fixes that need review (default false)."),
				"write": boolean("With path: write the fixed file (default false)."),
			}),
			call: func(c *cli, a map[string]any) (string, bool) {
				return c.mcpOnInput(a, func(p string) []string {
					args := []string{"fix", "--json"}
					if b, _ := a["all"].(bool); b {
						args = append(args, "--all")
					}
					if w, _ := a["write"].(bool); !w || a["path"] == nil {
						args = append(args, "--dry-run")
					}
					return append(args, p)
				})
			},
		},
		{
			Name: "nex_format", Title: "Format NEX code",
			Description: "Format NEX code in its one canonical layout (never changes meaning, never drops comments). Returns the formatted text. With path and write=true the file is rewritten instead.",
			InputSchema: schema(nil, map[string]any{
				"source": srcProp, "path": pathProp,
				"write": boolean("With path: rewrite the file (default false)."),
			}),
			call: func(c *cli, a map[string]any) (string, bool) {
				return c.mcpOnInput(a, func(p string) []string {
					if w, _ := a["write"].(bool); w && a["path"] != nil {
						return []string{"fmt", "--json", p}
					}
					return []string{"fmt", "--stdout", p}
				})
			},
		},
		{
			Name: "nex_run", Title: "Build and run NEX code",
			Description: "Compile NEX code to a native executable (requires clang) and run it. Returns JSON with exit_code, stdout, stderr and timed_out; exit code 101 means the program panicked (the panic message and location are in stderr). If the code has errors, returns the diagnostics instead.",
			InputSchema: schema(nil, map[string]any{
				"source": srcProp, "path": pathProp,
				"release":         boolean("Build with optimizations (-O2). Default false."),
				"overflow":        map[string]any{"type": "string", "enum": []string{"panic", "wrap"}, "description": "Integer overflow in + - *: panic (default) or wrap."},
				"timeout_seconds": integer("Kill the program after this many seconds (default 10, at most 120)."),
			}),
			call: func(c *cli, a map[string]any) (string, bool) { return c.mcpRun(a) },
		},
		{
			Name: "nex_explain", Title: "Explain a diagnostic code",
			Description: "Explain a NEX diagnostic code such as NEX-E-TYPE-004, with an example that triggers it and a corrected version. Without code, lists every code.",
			InputSchema: schema(nil, map[string]any{"code": str("A diagnostic code, e.g. NEX-E-MUT-001.")}),
			call: func(c *cli, a map[string]any) (string, bool) {
				if code, _ := a["code"].(string); code != "" {
					return c.mcpSub("explain", "--json", code)
				}
				return c.mcpSub("explain", "--list", "--json")
			},
		},
		{
			Name: "nex_symbols", Title: "List symbols",
			Description: "List the top-level functions and constants with signatures, types, documentation, constant values and locations. path may be a directory.",
			InputSchema: schema(nil, map[string]any{"source": srcProp, "path": pathProp}),
			call: func(c *cli, a map[string]any) (string, bool) {
				return c.mcpOnInput(a, func(p string) []string { return []string{"symbols", "--json", p} })
			},
		},
		{
			Name: "nex_type_at", Title: "Type at a position",
			Description: "Return the type, and the compile-time value if any, of the innermost expression at a 1-based line and column.",
			InputSchema: schema([]string{"line", "column"}, map[string]any{
				"source": srcProp, "path": pathProp,
				"line": integer("1-based line."), "column": integer("1-based column, in characters."),
			}),
			call: func(c *cli, a map[string]any) (string, bool) {
				line, col := intArg(a, "line", 0), intArg(a, "column", 0)
				return c.mcpOnInput(a, func(p string) []string {
					return []string{"type", "--json", fmt.Sprintf("%s:%d:%d", p, line, col)}
				})
			},
		},
		{
			Name: "nex_inspect", Title: "Inspect compiler output",
			Description: "Show what the compiler makes of NEX code: tokens (with inserted statement terminators), ast (syntax tree JSON), ir (NEX IR, typed control-flow graph) or llvm (generated LLVM IR, useful for performance work).",
			InputSchema: schema([]string{"view"}, map[string]any{
				"source": srcProp, "path": pathProp,
				"view": map[string]any{"type": "string", "enum": []string{"tokens", "ast", "ir", "llvm"}},
			}),
			call: func(c *cli, a map[string]any) (string, bool) {
				view, _ := a["view"].(string)
				return c.mcpOnInput(a, func(p string) []string {
					switch view {
					case "tokens":
						return []string{"tokens", "--json", p}
					case "ast":
						return []string{"ast", p}
					case "ir":
						return []string{"ir", p}
					default:
						return []string{"llvm", p}
					}
				})
			},
		},
	}
}

func intArg(a map[string]any, key string, def int) int {
	if v, ok := a[key].(float64); ok {
		return int(v)
	}
	return def
}

// mcpSub runs a nex command and returns its output.
func (c *cli) mcpSub(args ...string) (string, bool) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	text := out.String()
	if text == "" || code == 2 {
		text += errb.String()
	}
	return text, code == 2
}

// mcpOnInput runs a command on the tool's source or path argument. Source
// text is written to a temporary main.nex, and the temporary directory is
// removed from the output.
func (c *cli) mcpOnInput(a map[string]any, argv func(path string) []string) (string, bool) {
	path, cleanup, err := mcpInput(a)
	if err != nil {
		return err.Error(), true
	}
	defer cleanup()
	text, isErr := c.mcpSub(argv(path)...)
	if a["source"] != nil {
		dir := filepath.Dir(path)
		text = strings.ReplaceAll(text, filepath.ToSlash(dir)+"/", "")
		text = strings.ReplaceAll(text, dir+string(filepath.Separator), "")
	}
	return text, isErr
}

func mcpInput(a map[string]any) (string, func(), error) {
	src, hasSrc := a["source"].(string)
	path, hasPath := a["path"].(string)
	switch {
	case hasSrc && hasPath:
		return "", nil, errors.New("give either source or path, not both")
	case hasPath:
		return path, func() {}, nil
	case hasSrc:
		dir, err := os.MkdirTemp("", "nex-mcp-")
		if err != nil {
			return "", nil, err
		}
		p := filepath.Join(dir, "main.nex")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			os.RemoveAll(dir)
			return "", nil, err
		}
		return p, func() { os.RemoveAll(dir) }, nil
	}
	return "", nil, errors.New("give source (program text) or path (a .nex file)")
}

const maxOutput = 1 << 20

// limitedBuffer keeps the first maxOutput bytes written to it.
type limitedBuffer struct {
	bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxOutput - b.Len(); room < len(p) {
		b.truncated = true
		if room > 0 {
			b.Buffer.Write(p[:room])
		}
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

func (c *cli) mcpRun(a map[string]any) (string, bool) {
	path, cleanup, err := mcpInput(a)
	if err != nil {
		return err.Error(), true
	}
	defer cleanup()
	f, err := driver.LoadFile(path)
	if err != nil {
		return err.Error(), true
	}
	if a["source"] != nil {
		f.Name = "main.nex"
	}
	out := header()
	u := driver.Check(f)
	if u.Diags.HasErrors() {
		out["success"] = false
		out["stage"] = "check"
		out["diagnostics"] = jsonDiags(u.Diags.All())
		return mcpJSON(out), false
	}
	dir, err := os.MkdirTemp("", "nex-mcp-run-")
	if err != nil {
		return err.Error(), true
	}
	defer os.RemoveAll(dir)
	o := driver.BuildOptions{Output: filepath.Join(dir, filepath.Base(driver.DefaultOutput("main.nex")))}
	if r, _ := a["release"].(bool); r {
		o.OptLevel = 2
	}
	if ov, _ := a["overflow"].(string); ov == "wrap" {
		o.WrapOverflow = true
	}
	if _, err := driver.Build(u, o); err != nil {
		out["success"] = false
		out["stage"] = "build"
		out["diagnostics"] = jsonDiags(u.Diags.All())
		return mcpJSON(out), u.Diags.Len() == 0
	}
	timeout := intArg(a, "timeout_seconds", 10)
	if timeout < 1 || timeout > 120 {
		timeout = 10
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	var stdout, stderr limitedBuffer
	cmd := exec.CommandContext(ctx, o.Output)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	runErr := cmd.Run()
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			return runErr.Error(), true
		}
		code = exit.ExitCode()
	}
	out["success"] = code == 0 && ctx.Err() == nil
	out["stage"] = "run"
	out["exit_code"] = code
	out["timed_out"] = ctx.Err() != nil
	out["stdout"] = stdout.String()
	out["stderr"] = strings.ReplaceAll(stderr.String(), filepath.ToSlash(filepath.Dir(path))+"/", "")
	out["output_truncated"] = stdout.truncated || stderr.truncated
	out["run_ms"] = time.Since(start).Milliseconds()
	out["diagnostics"] = jsonDiags(u.Diags.All())
	return mcpJSON(out), false
}

func mcpJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return b.String()
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (c *cli) mcp(args []string) int {
	fs := newFlags("mcp", c.stderr)
	if _, _, err := parseFlags(fs, args); err != nil {
		return 2
	}
	return serveMCP(os.Stdin, c.stdout, c)
}

// serveMCP handles MCP messages from r until end of input.
func serveMCP(r io.Reader, w io.Writer, c *cli) int {
	tools := mcpTools()
	byName := map[string]*mcpTool{}
	for _, t := range tools {
		byName[t.Name] = t
	}
	in := bufio.NewReaderSize(r, 1<<20)
	send := func(v map[string]any) {
		v["jsonrpc"] = "2.0"
		data, _ := json.Marshal(v)
		w.Write(append(data, '\n'))
	}
	reply := func(id json.RawMessage, result any) { send(map[string]any{"id": id, "result": result}) }
	fail := func(id json.RawMessage, code int, msg string) {
		var anyID any = id
		if len(id) == 0 {
			anyID = nil
		}
		send(map[string]any{"id": anyID, "error": map[string]any{"code": code, "message": msg}})
	}
	for {
		line, err := in.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var m rpcMessage
			if jerr := json.Unmarshal(line, &m); jerr != nil {
				fail(nil, -32700, "parse error: "+jerr.Error())
			} else if len(m.ID) == 0 || string(m.ID) == "null" {
				// A notification (initialized, cancelled, ...): no reply.
			} else {
				handleMCP(m, tools, byName, c, reply, fail)
			}
		}
		if err != nil {
			return 0
		}
	}
}

func handleMCP(m rpcMessage, tools []*mcpTool, byName map[string]*mcpTool, c *cli,
	reply func(json.RawMessage, any), fail func(json.RawMessage, int, string)) {
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		pv := mcpProtocolVersions[0]
		for _, v := range mcpProtocolVersions {
			if v == p.ProtocolVersion {
				pv = v
			}
		}
		reply(m.ID, map[string]any{
			"protocolVersion": pv,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "nex", "title": "NEX compiler", "version": version.Compiler},
			"instructions":    mcpInstructions,
		})
	case "ping":
		reply(m.ID, map[string]any{})
	case "tools/list":
		reply(m.ID, map[string]any{"tools": tools})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			fail(m.ID, -32602, "invalid params: "+err.Error())
			return
		}
		t := byName[p.Name]
		if t == nil {
			fail(m.ID, -32602, "unknown tool "+p.Name)
			return
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		text, isErr := t.call(c, p.Arguments)
		reply(m.ID, map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
			"isError": isErr,
		})
	default:
		fail(m.ID, -32601, "method not found: "+m.Method)
	}
}
