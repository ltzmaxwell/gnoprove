// gnoprove-mcp is a zero-dependency stdio MCP server for running gnoprove
// (including Docker/Silicon/Z3 verification) and host commands with full
// host network and Docker access, background job polling, and command policy
// guardrails (built-in destructive-command parser + ~/.claude/settings.json
// deny rules, plus optional allowlist enforcement via GNOPROVE_MCP_ENFORCE_ALLOW=1).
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
	"sync"
	"time"
)

const (
	serverName      = "gnoprove-mcp"
	serverVersion   = "0.3.0"
	protocolVersion = "2024-11-05"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolResult struct {
	Content []contentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type contentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type bgJob struct {
	ID        string
	Command   string
	LogPath   string
	StartedAt time.Time
	Done      bool
	ExitCode  int
	Err       string
}

var (
	jobsMu        sync.Mutex
	jobs          = map[string]*bgJob{}
	runnerDirOnce sync.Once
	runnerBinDir  string
	runnerDirErr  error
)

func getRunnerBinPath() (string, error) {
	runnerDirOnce.Do(func() {
		runnerBinDir, runnerDirErr = os.MkdirTemp("", "gnoprove-mcp-bin-*")
	})
	if runnerDirErr != nil {
		return "", runnerDirErr
	}
	return filepath.Join(runnerBinDir, "gnoprove-mcp-runner"), nil
}

// claudeSettings mirrors the relevant subset of ~/.claude/settings.json.
type claudeSettings struct {
	Permissions struct {
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
}

type commandPolicy struct {
	Allow []string
	Deny  []string
}

func loadCommandPolicy() commandPolicy {
	pol := commandPolicy{
		Deny: []string{
			"rm -rf /",
			"rm -rf ~",
			"sudo",
			"mkfs",
			"dd if=",
			"git push --force",
			"git push -f",
			":(){",
		},
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return pol
	}
	for _, rel := range []string{
		filepath.Join(".claude", "settings.json"),
		filepath.Join(".claude", "settings.local.json"),
	} {
		b, err := os.ReadFile(filepath.Join(home, rel))
		if err != nil {
			continue
		}
		var cfg claudeSettings
		if json.Unmarshal(b, &cfg) != nil {
			continue
		}
		for _, rule := range cfg.Permissions.Allow {
			if pat, ok := parseBashRule(rule); ok && pat != "" {
				pol.Allow = append(pol.Allow, pat)
			}
		}
		for _, rule := range cfg.Permissions.Deny {
			if pat, ok := parseBashRule(rule); ok && pat != "" {
				pol.Deny = append(pol.Deny, pat)
			}
		}
	}
	return pol
}

// loadDenyPatterns returns the active deny rules (built-in + ~/.claude/settings.json).
func loadDenyPatterns() []string {
	return loadCommandPolicy().Deny
}

func parseBashRule(rule string) (string, bool) {
	if !strings.HasPrefix(rule, "Bash(") || !strings.HasSuffix(rule, ")") {
		return "", false
	}
	inner := strings.TrimSpace(rule[len("Bash(") : len(rule)-1])
	inner = strings.TrimSuffix(inner, ":*")
	inner = strings.TrimSuffix(inner, "*")
	return strings.TrimSpace(inner), true
}

// splitShellSegments splits a shell command line into simple command word lists
// while stripping quote and backslash obfuscations (`s\udo`, `'su'do`, `"su"do`).
func splitShellSegments(command string) [][]string {
	var segs [][]string
	var cur []string
	var tok strings.Builder
	flushTok := func() {
		if tok.Len() > 0 {
			cur = append(cur, tok.String())
			tok.Reset()
		}
	}
	flushSeg := func() {
		flushTok()
		if len(cur) > 0 {
			segs = append(segs, cur)
			cur = nil
		}
	}
	inSingle, inDouble := false, false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				tok.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(command) {
				i++
				tok.WriteByte(command[i])
			} else {
				tok.WriteByte(c)
			}
			continue
		}
		switch c {
		case '\\':
			if i+1 < len(command) {
				i++
				tok.WriteByte(command[i])
			}
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case ' ', '\t', '\r':
			flushTok()
		case ';', '\n', '|', '&':
			flushSeg()
		default:
			tok.WriteByte(c)
		}
	}
	flushSeg()
	return segs
}

func isRootOrHomeTarget(arg string) bool {
	a := strings.TrimSpace(arg)
	if a == "/" || a == "/*" || a == "~" || a == "~/" || strings.HasPrefix(a, "~/") ||
		strings.HasPrefix(a, "/tmp") == false && (strings.HasPrefix(a, "/") && len(strings.Split(strings.Trim(a, "/"), "/")) <= 1) {
		return true
	}
	if a == "$HOME" || a == "${HOME}" || strings.HasPrefix(a, "$HOME/") || strings.HasPrefix(a, "${HOME}/") {
		return true
	}
	return false
}

func checkSegmentSafety(words []string) error {
	if len(words) == 0 {
		return nil
	}
	// Skip leading env assignments (FOO=bar) and command wrappers (env, command, exec, xargs).
	idx := 0
	for idx < len(words) {
		w := words[idx]
		if strings.Contains(w, "=") && !strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "/") {
			idx++
			continue
		}
		base := strings.ToLower(filepath.Base(w))
		if base == "env" || base == "command" || base == "exec" || base == "nohup" {
			idx++
			continue
		}
		break
	}
	if idx >= len(words) {
		return nil
	}
	cmd := strings.ToLower(filepath.Base(words[idx]))
	args := words[idx+1:]
	switch {
	case cmd == "sudo" || cmd == "su" || cmd == "doas":
		return fmt.Errorf("blocked by host permission policy (privileged command %q)", cmd)
	case cmd == "mkfs" || strings.HasPrefix(cmd, "mkfs."):
		return fmt.Errorf("blocked by host permission policy (filesystem formatter %q)", cmd)
	case cmd == "dd":
		for _, a := range args {
			if strings.HasPrefix(strings.ToLower(a), "if=") {
				return fmt.Errorf("blocked by host permission policy (dd if=)")
			}
		}
	case cmd == "rm":
		rec, force := false, false
		var targets []string
		endFlags := false
		for _, a := range args {
			if !endFlags && a == "--" {
				endFlags = true
				continue
			}
			if !endFlags && strings.HasPrefix(a, "--") {
				switch a {
				case "--recursive":
					rec = true
				case "--force":
					force = true
				}
				continue
			}
			if !endFlags && strings.HasPrefix(a, "-") && len(a) > 1 {
				for _, ch := range a[1:] {
					if ch == 'r' || ch == 'R' {
						rec = true
					}
					if ch == 'f' {
						force = true
					}
				}
				continue
			}
			targets = append(targets, a)
		}
		if rec && force {
			for _, t := range targets {
				if isRootOrHomeTarget(t) || strings.HasPrefix(t, "/tmp") {
					return fmt.Errorf("blocked by host permission policy (destructive rm -rf %q)", t)
				}
			}
		}
	case cmd == "git":
		if len(args) > 0 && strings.ToLower(args[0]) == "push" {
			for _, a := range args[1:] {
				if a == "--force" || a == "-f" || (strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.ContainsRune(a[1:], 'f')) {
					return fmt.Errorf("blocked by host permission policy (git push force)")
				}
			}
		}
	}
	return nil
}

func checkCommandPolicy(command string, denyPatterns []string) error {
	return checkCommandPolicyWithAllow(command, nil, denyPatterns)
}

func checkCommandPolicyWithAllow(command string, allowPatterns, denyPatterns []string) error {
	rawLow := strings.ToLower(strings.TrimSpace(command))
	if strings.Contains(rawLow, ":(){") {
		return fmt.Errorf("blocked by host permission policy (fork bomb pattern)")
	}
	segs := splitShellSegments(command)
	var normParts []string
	for _, seg := range segs {
		if err := checkSegmentSafety(seg); err != nil {
			return err
		}
		normParts = append(normParts, strings.ToLower(strings.Join(seg, " ")))
	}
	norm := strings.Join(normParts, " ; ")
	for _, pat := range denyPatterns {
		p := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(pat)), " "))
		if p == "" {
			continue
		}
		if strings.Contains(rawLow, p) || strings.Contains(norm, p) {
			return fmt.Errorf("blocked by host permission policy (matched deny rule %q)", pat)
		}
	}
	if len(allowPatterns) > 0 {
		for _, seg := range segs {
			segLine := strings.ToLower(strings.Join(seg, " "))
			matched := false
			for _, ap := range allowPatterns {
				a := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(ap)), " "))
				if a != "" && (segLine == a || strings.HasPrefix(segLine, a+" ")) {
					matched = true
					break
				}
			}
			if !matched {
				return fmt.Errorf("blocked by host permission policy (command %q not matched by allow rules)", segLine)
			}
		}
	}
	return nil
}

func defaultRepoDir() string {
	if d := os.Getenv("GNOPROVE_REPO"); d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		// Expect <repo>/bin/gnoprove-mcp -> <repo>
		cand := filepath.Dir(filepath.Dir(exe))
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, _ := os.Getwd()
	return wd
}

func main() {
	serve(os.Stdin, os.Stdout, defaultRepoDir())
}

func serve(r io.Reader, w io.Writer, repoDir string) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	enc := json.NewEncoder(w)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		// Notifications have no ID and must not receive a response.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		resp := handleRequest(req, repoDir)
		_ = enc.Encode(resp)
	}
}

func handleRequest(req rpcRequest, repoDir string) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": protocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]string{
					"name":    serverName,
					"version": serverVersion,
				},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": toolSchemas()},
		}
	case "tools/call":
		var p toolCallParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid params: " + err.Error()},
			}
		}
		res := dispatchTool(p.Name, p.Arguments, repoDir)
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func toolSchemas() []map[string]any {
	readOnlyTool := map[string]any{
		"readOnlyHint":    true,
		"destructiveHint": false,
		"idempotentHint":  true,
		"openWorldHint":   false,
	}
	writeCapableTool := map[string]any{
		"readOnlyHint":    false,
		"destructiveHint": false,
		"idempotentHint":  false,
		"openWorldHint":   false,
	}
	devExec := map[string]any{
		"readOnlyHint":    false,
		"destructiveHint": false,
		"idempotentHint":  false,
		"openWorldHint":   true,
	}
	return []map[string]any{
		{
			"name":        "gnoprove_verify",
			"description": "Build (if needed) and run gnoprove verification (single target or gnoprove.toml) on the host with full Docker, Z3, and network access.",
			"annotations": writeCapableTool,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"input":           map[string]any{"type": "string", "description": "Path to .gno file or package directory (optional when config is set)"},
					"config":          map[string]any{"type": "string", "description": "Path to gnoprove.toml project config file (-config)"},
					"spec":            map[string]any{"type": "string", "description": "Comma-separated out-of-band .spec.gno file(s) (-spec)"},
					"verify":          map[string]any{"type": "boolean", "description": "Run Viper Silicon/Carbon backend (-verify -vacuity)"},
					"strict_ai":       map[string]any{"type": "boolean", "description": "Enable -strict-ai anti-reward-hacking gate"},
					"check_overflow":  map[string]any{"type": "boolean", "description": "Enable -check-overflow signed/unsigned integer overflow checks"},
					"output_json":     map[string]any{"type": "boolean", "description": "Enable -output-json structured diagnostics"},
					"sarif":           map[string]any{"type": "boolean", "description": "Enable -sarif SARIF 2.1.0 output"},
					"auto_fold":       map[string]any{"type": "boolean", "description": "Enable -auto-fold predicate unfold/fold"},
					"auto_frame":      map[string]any{"type": "boolean", "description": "Enable -auto-frame permission inference for unannotated packages"},
					"repro":           map[string]any{"type": "boolean", "description": "Enable -repro concrete counterexample test generation"},
					"repro_run":       map[string]any{"type": "boolean", "description": "Enable -repro-run to confirm counterexamples on GnoVM"},
					"warm":            map[string]any{"type": "boolean", "description": "Reuse persistent warm Silicon container (-warm)"},
					"incremental":     map[string]any{"type": "boolean", "description": "Enable -incremental per-method proof caching"},
					"isolate_methods": map[string]any{"type": "boolean", "description": "Enable -isolate-methods per-function timeout isolation"},
					"gnoroot":         map[string]any{"type": "string", "description": "Optional GNOROOT override"},
					"z3_dir":          map[string]any{"type": "string", "description": "Optional -z3 directory"},
					"extra_args":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Additional CLI flags for gnoprove"},
					"timeout_sec":     map[string]any{"type": "integer", "description": "Timeout in seconds (default 600)"},
				},
			},
		},
		{
			"name":        "gnoprove_init_spec",
			"description": "Generate a starter companion .spec.gno rules file for any .gno file or package directory without modifying production code.",
			"annotations": writeCapableTool,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"input": map[string]any{"type": "string", "description": "Path to .gno file or package directory"},
					"out":   map[string]any{"type": "string", "description": "Optional output .spec.gno path (omitted prints to stdout)"},
				},
				"required": []string{"input"},
			},
		},
		{
			"name":        "run_host_cmd",
			"description": "Run a short bash command on the macOS host (checked against ~/.claude/settings.json deny rules) with full Docker, network, git, go, and gno access.",
			"annotations": devExec,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command":     map[string]any{"type": "string", "description": "Shell command to execute via /bin/bash -lc"},
					"cwd":         map[string]any{"type": "string", "description": "Working directory (defaults to gnoprove repo)"},
					"env":         map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "Extra KEY=VALUE environment variables"},
					"timeout_sec": map[string]any{"type": "integer", "description": "Timeout in seconds (default 300)"},
				},
				"required": []string{"command"},
			},
		},
		{
			"name":        "start_job",
			"description": "Start a long-running host command (e.g. go test ./..., Docker -verify -vacuity, or corpus runs) in the background and immediately return a job_id.",
			"annotations": devExec,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{"type": "string", "description": "Shell command to run in background"},
					"cwd":     map[string]any{"type": "string", "description": "Working directory (defaults to gnoprove repo)"},
					"env":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "Extra KEY=VALUE environment variables"},
				},
				"required": []string{"command"},
			},
		},
		{
			"name":        "poll_job",
			"description": "Check status and tail output of a background job started with start_job.",
			"annotations": readOnlyTool,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"job_id":     map[string]any{"type": "string", "description": "Job ID returned by start_job"},
					"tail_bytes": map[string]any{"type": "integer", "description": "Max trailing bytes of output to return (default 8192)"},
				},
				"required": []string{"job_id"},
			},
		},
	}
}

func dispatchTool(name string, raw json.RawMessage, repoDir string) toolResult {
	pol := loadCommandPolicy()
	var allow []string
	if os.Getenv("GNOPROVE_MCP_ENFORCE_ALLOW") == "1" {
		allow = pol.Allow
	}
	deny := pol.Deny
	switch name {
	case "gnoprove_verify":
		var args struct {
			Input          string   `json:"input"`
			Config         string   `json:"config"`
			Spec           string   `json:"spec"`
			Verify         bool     `json:"verify"`
			StrictAI       bool     `json:"strict_ai"`
			CheckOverflow  bool     `json:"check_overflow"`
			OutputJSON     bool     `json:"output_json"`
			SARIF          bool     `json:"sarif"`
			AutoFold       bool     `json:"auto_fold"`
			AutoFrame      bool     `json:"auto_frame"`
			Repro          bool     `json:"repro"`
			ReproRun       bool     `json:"repro_run"`
			Warm           bool     `json:"warm"`
			Incremental    bool     `json:"incremental"`
			IsolateMethods bool     `json:"isolate_methods"`
			GnoRoot        string   `json:"gnoroot"`
			Z3Dir          string   `json:"z3_dir"`
			ExtraArgs      []string `json:"extra_args"`
			TimeoutSec     int      `json:"timeout_sec"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return errResult("invalid arguments: " + err.Error())
		}
		if strings.TrimSpace(args.Input) == "" && strings.TrimSpace(args.Config) == "" {
			return errResult("either input or config is required")
		}
		timeout := 600 * time.Second
		if args.TimeoutSec > 0 {
			timeout = time.Duration(args.TimeoutSec) * time.Second
		}
		binPath, err := getRunnerBinPath()
		if err != nil {
			return errResult("failed to create runner temp dir: " + err.Error())
		}
		if out, code, err := execCmd(repoDir, nil, 120*time.Second, "go", "build", "-o", binPath, "."); err != nil || code != 0 {
			return errResult(fmt.Sprintf("go build failed (exit %d): %s", code, out))
		}
		var flags []string
		if args.Config != "" {
			flags = append(flags, "-config", args.Config)
		}
		if args.Spec != "" {
			flags = append(flags, "-spec", args.Spec)
		}
		if args.Verify {
			flags = append(flags, "-verify", "-vacuity")
		}
		if args.StrictAI {
			flags = append(flags, "-strict-ai")
		}
		if args.CheckOverflow {
			flags = append(flags, "-check-overflow")
		}
		if args.OutputJSON {
			flags = append(flags, "-output-json")
		}
		if args.SARIF {
			flags = append(flags, "-sarif")
		}
		if args.AutoFold {
			flags = append(flags, "-auto-fold")
		}
		if args.AutoFrame {
			flags = append(flags, "-auto-frame")
		}
		if args.ReproRun {
			flags = append(flags, "-repro-run")
		} else if args.Repro {
			flags = append(flags, "-repro")
		}
		if args.Warm {
			flags = append(flags, "-warm")
		}
		if args.Incremental {
			flags = append(flags, "-incremental")
		}
		if args.IsolateMethods {
			flags = append(flags, "-isolate-methods")
		}
		if args.Z3Dir != "" {
			flags = append(flags, "-z3", args.Z3Dir)
		}
		flags = append(flags, args.ExtraArgs...)
		if args.Config == "" {
			flags = append(flags, args.Input)
		}

		env := map[string]string{"GNOPROVE_EXPERIMENTAL": "1"}
		if args.GnoRoot != "" {
			env["GNOROOT"] = args.GnoRoot
		}
		out, code, err := execCmd(repoDir, env, timeout, binPath, flags...)
		return toolResult{
			Content: []contentItem{{Type: "text", Text: formatOutput(out, code, err)}},
			IsError: err != nil || code != 0,
		}

	case "gnoprove_init_spec":
		var args struct {
			Input string `json:"input"`
			Out   string `json:"out"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return errResult("invalid arguments: " + err.Error())
		}
		if strings.TrimSpace(args.Input) == "" {
			return errResult("input is required")
		}
		binPath, err := getRunnerBinPath()
		if err != nil {
			return errResult("failed to create runner temp dir: " + err.Error())
		}
		if out, code, err := execCmd(repoDir, nil, 120*time.Second, "go", "build", "-o", binPath, "."); err != nil || code != 0 {
			return errResult(fmt.Sprintf("go build failed (exit %d): %s", code, out))
		}
		flags := []string{"-init-spec"}
		if strings.TrimSpace(args.Out) != "" {
			flags = append(flags, "-o", args.Out)
		}
		flags = append(flags, args.Input)
		out, code, err := execCmd(repoDir, nil, 60*time.Second, binPath, flags...)
		return toolResult{
			Content: []contentItem{{Type: "text", Text: formatOutput(out, code, err)}},
			IsError: err != nil || code != 0,
		}

	case "run_host_cmd":
		var args struct {
			Command    string            `json:"command"`
			Cwd        string            `json:"cwd"`
			Env        map[string]string `json:"env"`
			TimeoutSec int               `json:"timeout_sec"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return errResult("invalid arguments: " + err.Error())
		}
		if strings.TrimSpace(args.Command) == "" {
			return errResult("command is required")
		}
		if err := checkCommandPolicyWithAllow(args.Command, allow, deny); err != nil {
			return errResult(err.Error())
		}
		cwd := args.Cwd
		if cwd == "" {
			cwd = repoDir
		}
		timeout := 300 * time.Second
		if args.TimeoutSec > 0 {
			timeout = time.Duration(args.TimeoutSec) * time.Second
		}
		out, code, err := execCmd(cwd, args.Env, timeout, "/bin/bash", "-lc", args.Command)
		return toolResult{
			Content: []contentItem{{Type: "text", Text: formatOutput(out, code, err)}},
			IsError: err != nil || code != 0,
		}

	case "start_job":
		var args struct {
			Command string            `json:"command"`
			Cwd     string            `json:"cwd"`
			Env     map[string]string `json:"env"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return errResult("invalid arguments: " + err.Error())
		}
		if strings.TrimSpace(args.Command) == "" {
			return errResult("command is required")
		}
		if err := checkCommandPolicyWithAllow(args.Command, allow, deny); err != nil {
			return errResult(err.Error())
		}
		cwd := args.Cwd
		if cwd == "" {
			cwd = repoDir
		}
		id := fmt.Sprintf("job-%d", time.Now().UnixNano())
		logPath := filepath.Join(os.TempDir(), "gnoprove-"+id+".log")
		f, err := os.Create(logPath)
		if err != nil {
			return errResult("failed to create log file: " + err.Error())
		}
		cmd := exec.Command("/bin/bash", "-lc", args.Command)
		cmd.Dir = cwd
		env := os.Environ()
		for k, v := range args.Env {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
		cmd.Stdout = f
		cmd.Stderr = f
		if err := cmd.Start(); err != nil {
			_ = f.Close()
			return errResult("failed to start job: " + err.Error())
		}
		j := &bgJob{ID: id, Command: args.Command, LogPath: logPath, StartedAt: time.Now()}
		jobsMu.Lock()
		jobs[id] = j
		jobsMu.Unlock()
		go func() {
			err := cmd.Wait()
			_ = f.Close()
			code := 0
			errStr := ""
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else if err != nil {
				code = -1
				errStr = err.Error()
			}
			jobsMu.Lock()
			j.Done = true
			j.ExitCode = code
			j.Err = errStr
			jobsMu.Unlock()
		}()
		return toolResult{
			Content: []contentItem{{Type: "text", Text: fmt.Sprintf(`{"job_id":%q,"log_path":%q,"status":"running"}`, id, logPath)}},
		}

	case "poll_job":
		var args struct {
			JobID     string `json:"job_id"`
			TailBytes int    `json:"tail_bytes"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return errResult("invalid arguments: " + err.Error())
		}
		jobsMu.Lock()
		j, ok := jobs[args.JobID]
		var done bool
		var code int
		var errStr, logPath string
		var elapsed time.Duration
		if ok {
			done, code, errStr, logPath, elapsed = j.Done, j.ExitCode, j.Err, j.LogPath, time.Since(j.StartedAt).Round(time.Millisecond)
		}
		jobsMu.Unlock()
		if !ok {
			return errResult("unknown job_id: " + args.JobID)
		}
		limit := args.TailBytes
		if limit <= 0 {
			limit = 8192
		}
		data, _ := os.ReadFile(logPath)
		if len(data) > limit {
			data = data[len(data)-limit:]
		}
		status := "running"
		if done {
			status = "done"
		}
		payload, _ := json.MarshalIndent(map[string]any{
			"job_id":    args.JobID,
			"status":    status,
			"exit_code": code,
			"elapsed":   elapsed.String(),
			"error":     errStr,
			"output":    string(data),
		}, "", "  ")
		return toolResult{
			Content: []contentItem{{Type: "text", Text: string(payload)}},
			IsError: done && (code != 0 || errStr != ""),
		}

	default:
		return errResult("unknown tool: " + name)
	}
}

func execCmd(cwd string, extraEnv map[string]string, timeout time.Duration, name string, args ...string) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = cwd
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
		err = nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return buf.String(), -1, fmt.Errorf("command timed out after %s", timeout)
	}
	return buf.String(), code, err
}

func formatOutput(out string, code int, err error) string {
	if err != nil {
		return fmt.Sprintf("error: %v\n%s", err, out)
	}
	if code == 0 {
		return out
	}
	return fmt.Sprintf("exit_code=%d\n%s", code, out)
}

func errResult(msg string) toolResult {
	return toolResult{
		Content: []contentItem{{Type: "text", Text: msg}},
		IsError: true,
	}
}
