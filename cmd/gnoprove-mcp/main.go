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
	"regexp"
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
	if a == "" {
		return false
	}
	if a == "/" || a == "/*" || a == "~" || a == "~/" || strings.HasPrefix(a, "~/") ||
		a == "$HOME" || a == "${HOME}" || strings.HasPrefix(a, "$HOME/") || strings.HasPrefix(a, "${HOME}/") {
		return true
	}
	clean := filepath.Clean(a)
	if clean == "/" || clean == "/*" || clean == "." || clean == ".." {
		return true
	}
	if strings.HasPrefix(clean, "/") && !strings.HasPrefix(clean, "/tmp") &&
		len(strings.Split(strings.Trim(clean, "/"), "/")) <= 1 {
		return true
	}
	return false
}

// checkShellMeta rejects shell obfuscation/execution constructs that bypass
// static command policy analysis: newlines/CRs (prevents backslash-newline
// line-continuation splits like `$\n(...)` or `pri\\\nntf`), ANSI-C/locale
// quoting (`$'...'`, `$"..."`), command/process substitution (`$(...)`,
// backticks, `<(...)`, `>(...)`), unterminated quotes, and under enforceAllow
// also redirections (`>`, `<`) and parameter expansions (`$VAR`, `${VAR}`).
func checkShellMeta(command string, enforceAllow bool) error {
	if strings.ContainsAny(command, "\n\r\x00") {
		return fmt.Errorf("blocked by host permission policy (multiline/control characters disallowed in shell command)")
	}
	inSingle, inDouble := false, false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if c == '\\' && i+1 < len(command) {
			i++
			continue
		}
		if c == '"' {
			inDouble = !inDouble
			continue
		}
		if !inDouble && c == '\'' {
			inSingle = true
			continue
		}
		if c == '`' {
			return fmt.Errorf("blocked by host permission policy (backtick command substitution)")
		}
		if c == '$' && i+1 < len(command) {
			next := command[i+1]
			if !inDouble && (next == '\'' || next == '"') {
				return fmt.Errorf("blocked by host permission policy (ANSI-C/locale quoting $'/$\" disallowed)")
			}
			if next == '(' {
				return fmt.Errorf("blocked by host permission policy (command substitution $())")
			}
			if enforceAllow && (next == '{' || (next >= 'A' && next <= 'Z') || (next >= 'a' && next <= 'z') || next == '_' || (next >= '0' && next <= '9') || next == '@' || next == '*') {
				return fmt.Errorf("blocked by host permission policy (shell variable expansion under enforce-allow)")
			}
		}
		if !inDouble {
			if (c == '<' || c == '>') && i+1 < len(command) && command[i+1] == '(' {
				return fmt.Errorf("blocked by host permission policy (process substitution)")
			}
			if enforceAllow && (c == '>' || c == '<') {
				return fmt.Errorf("blocked by host permission policy (shell redirection under enforce-allow)")
			}
		}
	}
	if inSingle || inDouble {
		return fmt.Errorf("blocked by host permission policy (unterminated shell quote)")
	}
	return nil
}

// wrapperConsumesArg reports whether flag f of wrapper w consumes the next word.
func wrapperConsumesArg(wrapper, flag string) bool {
	switch wrapper {
	case "env":
		return flag == "-u" || flag == "--unset" || flag == "-C" || flag == "--chdir"
	case "xargs":
		return flag == "-I" || flag == "-L" || flag == "-n" || flag == "-P" || flag == "-s" || flag == "-E" || flag == "-d" || flag == "-a" || flag == "-J"
	case "nice":
		return flag == "-n" || flag == "--adjustment"
	case "timeout":
		return flag == "-k" || flag == "--kill-after" || flag == "-s" || flag == "--signal"
	case "stdbuf":
		return flag == "-i" || flag == "-o" || flag == "-e"
	}
	return false
}

func checkSegmentSafety(words []string) error {
	if len(words) == 0 {
		return nil
	}
	// Skip leading env assignments (FOO=bar) and command wrappers (env, command,
	// exec, nohup, xargs, nice, time, timeout, stdbuf) along with their flags.
	idx := 0
	viaXargs := false
	for idx < len(words) {
		w := words[idx]
		if strings.Contains(w, "$") {
			return fmt.Errorf("blocked by host permission policy (variable expansion in command word %q)", w)
		}
		if strings.Contains(w, "=") && !strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "/") {
			idx++
			continue
		}
		base := strings.ToLower(filepath.Base(w))
		switch base {
		case "env", "command", "exec", "nohup", "xargs", "nice", "time", "timeout", "stdbuf":
			if base == "xargs" {
				viaXargs = true
			}
			idx++
			for idx < len(words) {
				fw := words[idx]
				if fw == "--" {
					idx++
					break
				}
				if strings.HasPrefix(fw, "-") && len(fw) > 1 {
					if base == "env" && (fw == "-S" || strings.HasPrefix(fw, "-S") || fw == "--split-string" || strings.HasPrefix(fw, "--split-string=") || (!strings.HasPrefix(fw, "--") && strings.Contains(fw, "S"))) {
						return fmt.Errorf("blocked by host permission policy (env -S/--split-string disallowed)")
					}
					idx++
					if wrapperConsumesArg(base, fw) && idx < len(words) {
						idx++
					}
					continue
				}
				if base == "env" && strings.Contains(fw, "=") && !strings.HasPrefix(fw, "/") {
					idx++
					continue
				}
				if base == "timeout" {
					// timeout <duration> <cmd>...
					idx++
					break
				}
				break
			}
			continue
		}
		break
	}
	if idx >= len(words) {
		return nil
	}
	if strings.Contains(words[idx], "$") {
		return fmt.Errorf("blocked by host permission policy (variable expansion in command %q)", words[idx])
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
			if viaXargs {
				return fmt.Errorf("blocked by host permission policy (destructive xargs rm -rf)")
			}
			for _, t := range targets {
				clean := filepath.Clean(strings.TrimSpace(t))
				if isRootOrHomeTarget(t) || strings.HasPrefix(clean, "/tmp") {
					return fmt.Errorf("blocked by host permission policy (destructive rm -rf %q)", t)
				}
			}
		}
	case cmd == "git":
		// Skip git global flags (`-C <dir>`, `-c <k=v>`, `--git-dir <d>`, etc.)
		// to find the real subcommand.
		gi := 0
		for gi < len(args) {
			ga := args[gi]
			if !strings.HasPrefix(ga, "-") {
				break
			}
			gi++
			switch ga {
			case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env", "--exec-path":
				if gi < len(args) {
					gi++
				}
			}
		}
		if gi < len(args) && strings.ToLower(args[gi]) == "push" {
			for _, a := range args[gi+1:] {
				if a == "--force" || a == "-f" || a == "--force-with-lease" || strings.HasPrefix(a, "--force-with-lease=") ||
					(strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.ContainsRune(a[1:], 'f')) {
					return fmt.Errorf("blocked by host permission policy (git push force)")
				}
			}
		}
	}
	return nil
}

func checkCommandPolicy(command string, denyPatterns []string) error {
	return checkCommandPolicyStrict(command, nil, false, denyPatterns)
}

func checkCommandPolicyWithAllow(command string, allowPatterns, denyPatterns []string) error {
	return checkCommandPolicyStrict(command, allowPatterns, len(allowPatterns) > 0, denyPatterns)
}

func checkCommandPolicyStrict(command string, allowPatterns []string, enforceAllow bool, denyPatterns []string) error {
	rawLow := strings.ToLower(strings.TrimSpace(command))
	if strings.Contains(rawLow, ":(){") {
		return fmt.Errorf("blocked by host permission policy (fork bomb pattern)")
	}
	if err := checkShellMeta(command, enforceAllow); err != nil {
		return err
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
	if enforceAllow {
		if len(allowPatterns) == 0 {
			return fmt.Errorf("blocked by host permission policy (GNOPROVE_MCP_ENFORCE_ALLOW=1 with no allow rules)")
		}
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

// validateExtraEnv blocks caller-supplied environment overrides that hijack
// shell startup, dynamic linkers, or binary lookup.
var validEnvKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validateExtraEnv(env map[string]string, enforceAllow bool) error {
	blocked := map[string]bool{
		"HOME":                  true,
		"BASH_ENV":              true,
		"ENV":                   true,
		"PROMPT_COMMAND":        true,
		"LD_PRELOAD":            true,
		"LD_LIBRARY_PATH":       true,
		"DYLD_INSERT_LIBRARIES": true,
		"DYLD_LIBRARY_PATH":     true,
		"DYLD_FRAMEWORK_PATH":   true,
		"IFS":                   true,
		"CDPATH":                true,
		"SHELLOPTS":             true,
		"BASHOPTS":              true,
		"ZDOTDIR":               true,
	}
	for k, v := range env {
		if !validEnvKeyRe.MatchString(k) {
			return fmt.Errorf("blocked by host permission policy (invalid env key %q)", k)
		}
		if strings.ContainsRune(v, 0) {
			return fmt.Errorf("blocked by host permission policy (NUL byte in env value for %q)", k)
		}
		up := strings.ToUpper(k)
		if blocked[up] || strings.HasPrefix(up, "BASH_FUNC_") {
			return fmt.Errorf("blocked by host permission policy (disallowed env override %q)", k)
		}
		if enforceAllow && up == "PATH" {
			return fmt.Errorf("blocked by host permission policy (PATH override disallowed under enforce-allow)")
		}
	}
	return nil
}

// validateVerifyExtraArgs restricts gnoprove_verify's extra_args to safe
// verification/diagnostic flags so mode-switching, file-writing, binary-running
// (`-z3`), gate-weakening (`-gate`), or security-disabling (`-strict-ai=false`,
// `-vacuity=false`, `-verify=false`, `-audit=false`) flags cannot be smuggled.
func validateVerifyExtraArgs(extra []string) error {
	return validateVerifyExtraArgsInRepo("", extra)
}

func validateVerifyExtraArgsInRepo(repoDir string, extra []string) error {
	boolFlags := map[string]bool{
		"-verify": true, "-vacuity": true, "-strict-ai": true,
		"-audit": true, "-check-overflow": true, "-output-json": true, "-sarif": true,
		"-auto-fold": true, "-auto-frame": true, "-warm": true, "-incremental": true,
		"-isolate-methods": true, "-no-cache": true, "-counterexample": true,
		"-safety": true, "-partial": true, "-v": true, "-quiet": true, "-explain": true,
		"-measures": true, "-premises": true, "-repro": true,
	}
	securityBoolFlags := map[string]bool{
		"-verify": true, "-vacuity": true, "-strict-ai": true,
		"-audit": true, "-check-overflow": true,
	}
	valFlags := map[string]bool{
		"-func": true, "-backend": true, "-timeout": true, "-speclib": true,
		"-spec": true, "-realms": true,
	}
	pathValFlags := map[string]bool{
		"-spec": true, "-speclib": true, "-realms": true,
	}
	for i := 0; i < len(extra); i++ {
		arg := strings.TrimSpace(extra[i])
		if arg == "" {
			continue
		}
		flagName, eqVal, hasEq := strings.Cut(arg, "=")
		if strings.HasPrefix(flagName, "--") {
			flagName = flagName[1:]
		}
		if boolFlags[flagName] {
			if hasEq && securityBoolFlags[flagName] {
				low := strings.ToLower(strings.TrimSpace(eqVal))
				if low != "true" && low != "1" && low != "t" {
					return fmt.Errorf("disallowed flag value in extra_args: %q (cannot disable security flag %s)", arg, flagName)
				}
			}
			continue
		}
		if valFlags[flagName] {
			val := eqVal
			if !hasEq {
				if i+1 >= len(extra) {
					return fmt.Errorf("extra_args flag %q missing value", arg)
				}
				i++
				val = extra[i]
			}
			if pathValFlags[flagName] {
				parts := []string{val}
				if flagName == "-spec" {
					parts = strings.Split(val, ",")
				}
				for _, p := range parts {
					p = strings.TrimSpace(p)
					if p == "" {
						continue
					}
					if err := checkConfinedPath(repoDir, p); err != nil {
						return fmt.Errorf("disallowed path for %s in extra_args: %v", flagName, err)
					}
				}
			}
			continue
		}
		return fmt.Errorf("disallowed flag in extra_args: %q (mode-switching, file-writing, and gate-weakening flags are not permitted)", arg)
	}
	return nil
}

// resolvePathInRepo resolves symlinks on the deepest existing ancestor of
// absTarget and confirms the resolved path remains inside realRepo.
func resolvePathInRepo(repoDir, p string) (absTarget, realTarget string, err error) {
	if strings.ContainsRune(p, 0) {
		return "", "", fmt.Errorf("NUL byte in path")
	}
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return "", "", err
	}
	realRepo, err := filepath.EvalSymlinks(absRepo)
	if err != nil {
		return "", "", err
	}
	target := p
	if !filepath.IsAbs(target) {
		target = filepath.Join(absRepo, target)
	}
	absTarget, err = filepath.Abs(target)
	if err != nil {
		return "", "", err
	}
	// Walk upward to the deepest existing ancestor so symlinks anywhere in the
	// parent chain (even when leaf directories do not exist yet) are resolved.
	cur := absTarget
	var tail []string
	for {
		if _, lerr := os.Lstat(cur); lerr == nil {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
	}
	resolvedAncestor, err := filepath.EvalSymlinks(cur)
	if err != nil {
		// If cur itself is a dangling symlink, EvalSymlinks fails with ENOENT;
		// resolve its parent instead so symlink containment is still checked.
		parent := filepath.Dir(cur)
		rp, perr := filepath.EvalSymlinks(parent)
		if perr != nil {
			return "", "", err
		}
		resolvedAncestor = filepath.Join(rp, filepath.Base(cur))
	}
	realTarget = filepath.Join(append([]string{resolvedAncestor}, tail...)...)
	rel, err := filepath.Rel(realRepo, realTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", fmt.Errorf("path escapes repository root: %q", p)
	}
	return absTarget, realTarget, nil
}

func checkConfinedPath(repoDir, p string) error {
	clean := filepath.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path traversal disallowed: %q", p)
	}
	if repoDir == "" {
		if filepath.IsAbs(p) {
			return fmt.Errorf("absolute path disallowed: %q", p)
		}
		return nil
	}
	_, _, err := resolvePathInRepo(repoDir, p)
	return err
}

// validateInitSpecOut constrains gnoprove_init_spec's out path to a new
// `.spec.gno` file inside repoDir (after symlink resolution), preventing
// directory/dangling-symlink escapes or overwrites.
func validateInitSpecOut(repoDir, out string) error {
	if !strings.HasSuffix(out, ".spec.gno") {
		return fmt.Errorf("gnoprove_init_spec out path must end in .spec.gno: %q", out)
	}
	absTarget, realTarget, err := resolvePathInRepo(repoDir, out)
	if err != nil {
		return fmt.Errorf("gnoprove_init_spec out %v", err)
	}
	if !strings.HasSuffix(realTarget, ".spec.gno") {
		return fmt.Errorf("gnoprove_init_spec resolved out path must end in .spec.gno: %q", out)
	}
	if _, err := os.Lstat(absTarget); err == nil {
		return fmt.Errorf("gnoprove_init_spec refuses to overwrite existing file or symlink: %q", out)
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Lstat(realTarget); err == nil {
		return fmt.Errorf("gnoprove_init_spec refuses to overwrite existing file or symlink: %q", out)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// readFileTail reads at most limit bytes (clamped to 1 MiB) from the end of path
// without loading the entire file into memory.
func readFileTail(path string, limit int) ([]byte, error) {
	const maxTailBytes = 1 << 20
	if limit <= 0 {
		limit = 8192
	}
	if limit > maxTailBytes {
		limit = maxTailBytes
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size > int64(limit) {
		if _, err := f.Seek(size-int64(limit), io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(f, int64(limit)))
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
		"destructiveHint": true,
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
					"command":     map[string]any{"type": "string", "description": "Shell command to execute via /bin/bash -c"},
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
	enforceAllow := os.Getenv("GNOPROVE_MCP_ENFORCE_ALLOW") == "1"
	var allow []string
	if enforceAllow {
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
		if strings.HasPrefix(strings.TrimSpace(args.Input), "-") {
			return errResult("invalid input path: cannot start with '-'")
		}
		if err := validateVerifyExtraArgsInRepo(repoDir, args.ExtraArgs); err != nil {
			return errResult(err.Error())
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
		// Place extra_args BEFORE structured flags so structured security flags
		// (`-verify`, `-vacuity`, `-strict-ai`, `-check-overflow`) always win.
		var flags []string
		flags = append(flags, args.ExtraArgs...)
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
		if args.Config == "" {
			flags = append(flags, "--", args.Input)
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
		if strings.HasPrefix(strings.TrimSpace(args.Input), "-") {
			return errResult("invalid input path: cannot start with '-'")
		}
		flags := []string{"-init-spec"}
		if strings.TrimSpace(args.Out) != "" {
			if err := validateInitSpecOut(repoDir, strings.TrimSpace(args.Out)); err != nil {
				return errResult(err.Error())
			}
			flags = append(flags, "-o", strings.TrimSpace(args.Out))
		}
		binPath, err := getRunnerBinPath()
		if err != nil {
			return errResult("failed to create runner temp dir: " + err.Error())
		}
		if out, code, err := execCmd(repoDir, nil, 120*time.Second, "go", "build", "-o", binPath, "."); err != nil || code != 0 {
			return errResult(fmt.Sprintf("go build failed (exit %d): %s", code, out))
		}
		flags = append(flags, "--", args.Input)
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
		if err := checkCommandPolicyStrict(args.Command, allow, enforceAllow, deny); err != nil {
			return errResult(err.Error())
		}
		if err := validateExtraEnv(args.Env, enforceAllow); err != nil {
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
		out, code, err := execCmd(cwd, args.Env, timeout, "/bin/bash", "-c", args.Command)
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
		if err := checkCommandPolicyStrict(args.Command, allow, enforceAllow, deny); err != nil {
			return errResult(err.Error())
		}
		if err := validateExtraEnv(args.Env, enforceAllow); err != nil {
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
		cmd := exec.Command("/bin/bash", "-c", args.Command)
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
		data, _ := readFileTail(logPath, args.TailBytes)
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
