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

type shellSegment struct {
	words         []string
	hasStdinRedir bool
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// splitShellSegmentsDetailed splits a shell command line into simple command
// word lists while stripping quote/backslash obfuscations (`s\udo`, `'su'do`,
// `"su"do`) and separating/removing I/O redirections (`<`, `>`, `>>`, `>&`,
// `<&`, `<>`, `>|`, `<<`, `<<<`, `&>`, `&>>`, and fd-prefixed forms like
// `2>/dev/null` or glued `sudo</dev/null` / `sh>/dev/stdout`) so redirections
// can never disguise a command name or argument.
func splitShellSegmentsDetailed(command string) []shellSegment {
	var segs []shellSegment
	var cur shellSegment
	var tok strings.Builder
	tokQuoted := false
	skipRedirTarget := false

	flushTok := func() {
		if tok.Len() > 0 || tokQuoted {
			w := tok.String()
			tok.Reset()
			tokQuoted = false
			if skipRedirTarget {
				skipRedirTarget = false
				return
			}
			cur.words = append(cur.words, w)
		}
	}
	flushSeg := func() {
		flushTok()
		skipRedirTarget = false
		if len(cur.words) > 0 {
			segs = append(segs, cur)
			cur = shellSegment{}
		}
	}
	startRedir := func(isInput bool) {
		if tok.Len() > 0 {
			if !tokQuoted && isAllDigits(tok.String()) {
				// Numeric fd prefix glued directly to < or > (e.g., 2>/dev/null).
				tok.Reset()
			} else {
				flushTok()
			}
		}
		if isInput {
			cur.hasStdinRedir = true
		}
		skipRedirTarget = true
	}

	inSingle, inDouble := false, false
	inParamBrace := 0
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
		if inParamBrace > 0 {
			tok.WriteByte(c)
			if c == '\\' && i+1 < len(command) {
				i++
				tok.WriteByte(command[i])
			} else if c == '$' && i+1 < len(command) && command[i+1] == '{' {
				i++
				tok.WriteByte('{')
				inParamBrace++
			} else if c == '}' {
				inParamBrace--
			}
			continue
		}
		switch c {
		case '\\':
			tokQuoted = true
			if i+1 < len(command) {
				i++
				tok.WriteByte(command[i])
			}
		case '\'':
			tokQuoted = true
			inSingle = true
		case '"':
			tokQuoted = true
			inDouble = true
		case '$':
			tok.WriteByte(c)
			if i+1 < len(command) && command[i+1] == '{' {
				i++
				tok.WriteByte('{')
				inParamBrace = 1
			}
		case ' ', '\t', '\r':
			flushTok()
		case '<':
			startRedir(true)
			if i+2 < len(command) && command[i+1] == '<' && (command[i+2] == '<' || command[i+2] == '-') {
				i += 2
			} else if i+1 < len(command) && (command[i+1] == '<' || command[i+1] == '&' || command[i+1] == '>') {
				i++
			}
		case '>':
			startRedir(false)
			if i+1 < len(command) && (command[i+1] == '>' || command[i+1] == '&' || command[i+1] == '|') {
				i++
			}
		case '&':
			if i+1 < len(command) && command[i+1] == '>' {
				// Bash/zsh `&>` / `&>>` combined stdout+stderr redirection.
				flushTok()
				skipRedirTarget = true
				i++
				if i+1 < len(command) && command[i+1] == '>' {
					i++
				}
				continue
			}
			flushSeg()
		case ';', '\n', '|', '(', ')':
			flushSeg()
		case '{', '}':
			// Only standalone shell group braces (`{ cmd; }`) delimit segments;
			// `{}` placeholders or embedded brace expansions (`s{u..u}do`) stay
			// intact in tok so they cannot split a command word across segments.
			nextSep := i+1 >= len(command) || command[i+1] == ' ' || command[i+1] == '\t' ||
				command[i+1] == '\n' || command[i+1] == ';' || command[i+1] == '&' || command[i+1] == '|'
			if tok.Len() == 0 && !tokQuoted && nextSep {
				flushSeg()
			} else {
				tok.WriteByte(c)
			}
		default:
			tok.WriteByte(c)
		}
	}
	flushSeg()
	return segs
}

func splitShellSegments(command string) [][]string {
	detailed := splitShellSegmentsDetailed(command)
	segs := make([][]string, 0, len(detailed))
	for _, s := range detailed {
		segs = append(segs, s.words)
	}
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
	inParamBrace := 0
	for i := 0; i < len(command); i++ {
		c := command[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if inParamBrace > 0 {
			if c == '\\' || c == '\'' || c == '"' || c == '`' {
				return fmt.Errorf("blocked by host permission policy (obfuscated quote/escape inside ${...} parameter expansion)")
			}
			if c == '$' && i+1 < len(command) {
				if command[i+1] == '(' {
					return fmt.Errorf("blocked by host permission policy (command substitution $())")
				}
				if command[i+1] == '{' {
					i++
					inParamBrace++
					continue
				}
			}
			if c == '{' {
				return fmt.Errorf("blocked by host permission policy (literal '{' inside ${...} parameter expansion disallowed)")
			}
			if c == '}' {
				inParamBrace--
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
			if enforceAllow && next != ' ' && next != '\t' {
				return fmt.Errorf("blocked by host permission policy (shell variable expansion under enforce-allow)")
			}
			if next == '[' {
				return fmt.Errorf("blocked by host permission policy (deprecated arithmetic expansion $[...] disallowed)")
			}
			if next == '{' {
				i++
				inParamBrace = 1
				continue
			}
		}
		if !inDouble {
			if c == '{' || c == '}' {
				// Allow standalone `{}` (e.g. `xargs -I {}`) and standalone
				// shell group braces (`{ cmd; }`), but block bash/zsh brace
				// expansion (`s{u..u}do`, `{a,b}`, `{1..5}`).
				prevSep := i == 0 || command[i-1] == ' ' || command[i-1] == '\t' || command[i-1] == ';' || command[i-1] == '&' || command[i-1] == '|'
				nextSep := i+1 >= len(command) || command[i+1] == ' ' || command[i+1] == '\t' || command[i+1] == ';' || command[i+1] == '&' || command[i+1] == '|'
				isEmptyPairOpen := c == '{' && prevSep && i+1 < len(command) && command[i+1] == '}' && (i+2 >= len(command) || command[i+2] == ' ' || command[i+2] == '\t' || command[i+2] == ';' || command[i+2] == '&' || command[i+2] == '|')
				isEmptyPairClose := c == '}' && i > 0 && command[i-1] == '{' && nextSep && (i-1 == 0 || command[i-2] == ' ' || command[i-2] == '\t' || command[i-2] == ';' || command[i-2] == '&' || command[i-2] == '|')
				isGroupBrace := prevSep && nextSep
				if !isGroupBrace && !isEmptyPairOpen && !isEmptyPairClose {
					return fmt.Errorf("blocked by host permission policy (shell brace expansion disallowed)")
				}
			}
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
	if inParamBrace > 0 {
		return fmt.Errorf("blocked by host permission policy (unterminated ${...} parameter expansion)")
	}
	return nil
}

// parseWrapperFlag validates flag f of wrapper w and reports whether it
// consumes the next word as its operand. Unknown flags fail closed so
// OS-specific options (like BSD `env -P` or `xargs -R`/`-S`) can never desync
// command-word unwrapping.
func parseWrapperFlag(wrapper, flag string) (consumesArg bool, err error) {
	if !strings.HasPrefix(flag, "-") || len(flag) < 2 {
		return false, nil
	}
	if strings.HasPrefix(flag, "--") {
		name, _, hasEq := strings.Cut(flag, "=")
		switch wrapper {
		case "env":
			switch name {
			case "--split-string":
				return false, fmt.Errorf("blocked by host permission policy (env -S/--split-string disallowed)")
			case "--ignore-environment", "--null", "--debug":
				if hasEq {
					return false, fmt.Errorf("blocked by host permission policy (unexpected value for %s %q)", wrapper, flag)
				}
				return false, nil
			case "--unset", "--chdir":
				return !hasEq, nil
			}
		case "xargs":
			switch name {
			case "--null", "--open-tty", "--interactive", "--no-run-if-empty", "--verbose", "--exit":
				if hasEq {
					return false, fmt.Errorf("blocked by host permission policy (unexpected value for %s %q)", wrapper, flag)
				}
				return false, nil
			case "--replace", "--max-lines", "--max-args", "--max-procs", "--max-chars", "--eof", "--delimiter", "--arg-file":
				return !hasEq, nil
			}
		case "nice":
			if name == "--adjustment" {
				return !hasEq, nil
			}
		case "timeout":
			switch name {
			case "--preserve-status", "--foreground", "--verbose":
				if hasEq {
					return false, fmt.Errorf("blocked by host permission policy (unexpected value for %s %q)", wrapper, flag)
				}
				return false, nil
			case "--kill-after", "--signal":
				return !hasEq, nil
			}
		case "stdbuf":
			switch name {
			case "--input", "--output", "--error":
				return !hasEq, nil
			}
		}
		return false, fmt.Errorf("blocked by host permission policy (unrecognized %s flag %q)", wrapper, flag)
	}

	// Short flag or combined short cluster (`-iu`, `-ca`, `-k`, `-R`, ...).
	// `nice -10 cmd` is a legacy numeric priority flag.
	cluster := flag[1:]
	if wrapper == "nice" {
		allDigits := true
		for i := 0; i < len(cluster); i++ {
			if cluster[i] < '0' || cluster[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return false, nil
		}
	}

	var noArgChars, argChars string
	switch wrapper {
	case "env":
		noArgChars = "i0v"
		argChars = "uC"
	case "exec":
		noArgChars = "cl"
		argChars = "a"
	case "command":
		noArgChars = "pvV"
	case "xargs":
		noArgChars = "0oprtx"
		argChars = "ILnPsEdaJRS"
	case "nice":
		argChars = "n"
	case "timeout":
		noArgChars = "v"
		argChars = "ks"
	case "stdbuf":
		argChars = "ioe"
	case "time":
		noArgChars = "pl"
	case "nohup":
		// nohup takes no flags
	default:
		return false, fmt.Errorf("blocked by host permission policy (unrecognized %s flag %q)", wrapper, flag)
	}
	for i := 0; i < len(cluster); i++ {
		ch := cluster[i]
		if wrapper == "env" && ch == 'S' {
			return false, fmt.Errorf("blocked by host permission policy (env -S/--split-string disallowed)")
		}
		if wrapper == "env" && ch == 'P' {
			return false, fmt.Errorf("blocked by host permission policy (env -P overrides PATH and is disallowed)")
		}
		if strings.IndexByte(argChars, ch) >= 0 {
			// If ch is at the end of the cluster, the next word is consumed;
			// otherwise the remainder of this token is its operand.
			return i == len(cluster)-1, nil
		}
		if strings.IndexByte(noArgChars, ch) >= 0 {
			continue
		}
		return false, fmt.Errorf("blocked by host permission policy (unrecognized %s flag %q)", wrapper, flag)
	}
	return false, nil
}

var shellPrefixKeywords = map[string]bool{
	"!": true, "if": true, "then": true, "elif": true, "else": true, "fi": true,
	"while": true, "until": true, "for": true, "do": true, "done": true,
	"case": true, "esac": true, "in": true, "coproc": true, "builtin": true,
	"select": true, "function": true,
}

var shellInterpreters = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true,
	"ash": true, "mksh": true, "csh": true, "tcsh": true, "fish": true,
}

func hasGlobOrExpandMeta(w string) bool {
	if w == "[" || w == "[[" {
		return false
	}
	return strings.ContainsAny(w, "*?[]{}") || strings.HasPrefix(w, "~")
}

func checkInlineEnvAssignment(w string) error {
	k, v, ok := strings.Cut(w, "=")
	if !ok || k == "" {
		return nil
	}
	// Strip bash array/append syntax like `PATH+=...` or `PATH[0]=...`.
	k = strings.TrimSuffix(k, "+")
	if bi := strings.IndexByte(k, '['); bi >= 0 {
		k = k[:bi]
	}
	if !validEnvKeyRe.MatchString(k) {
		return nil
	}
	return validateExtraEnv(map[string]string{k: v}, false)
}

func checkEnvVarNameAllowed(name string) error {
	name = strings.TrimSuffix(name, "+")
	if bi := strings.IndexByte(name, '['); bi >= 0 {
		name = name[:bi]
	}
	if !validEnvKeyRe.MatchString(name) {
		return nil
	}
	return validateExtraEnv(map[string]string{name: "1"}, false)
}

// unwrapSegmentCommand strips leading shell control keywords (`!`, `if`, `then`,
// ...), inline env assignments (`FOO=bar`), and command wrappers (`env`, `nohup`,
// `xargs`, `timeout`, ...) returning the index of the effective command word,
// whether xargs was traversed, and any safety error encountered while unwrapping.
func unwrapSegmentCommand(words []string) (idx int, viaXargs bool, err error) {
	for idx < len(words) {
		w := words[idx]
		if strings.Contains(w, "$") {
			return 0, false, fmt.Errorf("blocked by host permission policy (variable expansion in command word %q)", w)
		}
		if low := strings.ToLower(w); shellPrefixKeywords[low] {
			if (low == "for" || low == "select") && idx+1 < len(words) {
				next := words[idx+1]
				if err := checkEnvVarNameAllowed(next); err != nil {
					return 0, false, err
				}
				if strings.Contains(next, "=") {
					if err := checkInlineEnvAssignment(next); err != nil {
						return 0, false, err
					}
				}
			}
			idx++
			continue
		}
		if strings.Contains(w, "=") && !strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "/") {
			if err := checkInlineEnvAssignment(w); err != nil {
				return 0, false, err
			}
			idx++
			continue
		}
		if hasGlobOrExpandMeta(w) {
			return 0, false, fmt.Errorf("blocked by host permission policy (glob or tilde expansion in command word %q)", w)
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
				if base == "env" && fw == "-" {
					// POSIX `env -` is an alias for `env -i`.
					idx++
					continue
				}
				if strings.HasPrefix(fw, "-") && len(fw) > 1 {
					consumes, ferr := parseWrapperFlag(base, fw)
					if ferr != nil {
						return 0, false, ferr
					}
					if base == "env" {
						if fw == "--unset" {
							if idx+1 < len(words) {
								if err := checkEnvVarNameAllowed(words[idx+1]); err != nil {
									return 0, false, err
								}
							}
						} else if strings.HasPrefix(fw, "--unset=") {
							if err := checkEnvVarNameAllowed(strings.TrimPrefix(fw, "--unset=")); err != nil {
								return 0, false, err
							}
						} else if !strings.HasPrefix(fw, "--") {
							cl := fw[1:]
							for ci := 0; ci < len(cl); ci++ {
								if cl[ci] == 'u' {
									if ci == len(cl)-1 {
										if idx+1 < len(words) {
											if err := checkEnvVarNameAllowed(words[idx+1]); err != nil {
												return 0, false, err
											}
										}
									} else {
										if err := checkEnvVarNameAllowed(cl[ci+1:]); err != nil {
											return 0, false, err
										}
									}
									break
								}
								if cl[ci] == 'C' {
									break
								}
							}
						}
					}
					idx++
					if consumes && idx < len(words) {
						idx++
					}
					continue
				}
				if base == "env" && strings.Contains(fw, "=") && !strings.HasPrefix(fw, "/") {
					if err := checkInlineEnvAssignment(fw); err != nil {
						return 0, false, err
					}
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
	return idx, viaXargs, nil
}

// extractShellCScripts extracts any inline script passed to `eval`, `source`/`.`,
// or `<shell> -c <script>` / `--command=<script>`, faithfully skipping option
// flags (such as `-e`, `+e`, `-o errexit`, `--`, `-`) placed between `-c` and
// the command_string operand per POSIX/bash/zsh option parsing, failing closed
// on unrecognized flags.
func extractShellCScripts(cmd string, args []string) (scripts []string, hasVar bool, err error) {
	if cmd == "source" || cmd == "." {
		return nil, false, fmt.Errorf("blocked by host permission policy (%s disallowed; sourced files cannot be statically inspected)", cmd)
	}
	if cmd == "eval" {
		return nil, false, fmt.Errorf("blocked by host permission policy (eval disallowed; dynamic command evaluation cannot be statically inspected)")
	}
	if !shellInterpreters[cmd] {
		return nil, false, nil
	}
	hasC := false
	hasS := false
	firstPosIdx := -1
	const knownShellShort = "abcefhiklmnoprstuvxBCEHOPTabcefhiklmnoOprstuvx"
	knownShellLong := map[string]bool{
		"--posix": true, "--noprofile": true, "--norc": true,
		"--login": true, "--restricted": true, "--verbose": true,
		"--noediting": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "-" {
			// POSIX/bash/zsh: both `--` and bare `-` terminate option processing.
			if i+1 < len(args) {
				firstPosIdx = i + 1
			}
			break
		}
		if a == "--rcfile" || a == "--init-file" || strings.HasPrefix(a, "--rcfile=") || strings.HasPrefix(a, "--init-file=") {
			return nil, false, fmt.Errorf("blocked by host permission policy (%s %s disallowed)", cmd, a)
		}
		if strings.HasPrefix(a, "--command=") {
			sc := strings.TrimPrefix(a, "--command=")
			if strings.Contains(sc, "$") {
				return nil, true, fmt.Errorf("blocked by host permission policy (variable expansion in %s --command disallowed)", cmd)
			}
			scripts = append(scripts, sc)
			continue
		}
		if a == "--command" {
			hasC = true
			continue
		}
		if len(a) > 1 && (a[0] == '-' || a[0] == '+') && !strings.HasPrefix(a, "--") {
			// Combined short flag clusters like `-co`, `-eo`, `+eo`, `-ceO`:
			// `-c` sets hasC and every `o`/`O` flag consumes one following
			// option-name operand per POSIX/bash option parsing.
			optArgs := 0
			for _, ch := range a[1:] {
				if strings.IndexRune(knownShellShort, ch) < 0 {
					return nil, false, fmt.Errorf("blocked by host permission policy (unrecognized %s flag %q)", cmd, a)
				}
				if a[0] == '-' && ch == 'c' {
					hasC = true
				}
				if a[0] == '-' && ch == 's' {
					hasS = true
				}
				if ch == 'o' || ch == 'O' {
					optArgs++
				}
			}
			i += optArgs
			continue
		}
		if len(a) > 1 && strings.HasPrefix(a, "--") {
			if !knownShellLong[a] {
				return nil, false, fmt.Errorf("blocked by host permission policy (unrecognized %s flag %q)", cmd, a)
			}
			continue
		}
		firstPosIdx = i
		break
	}
	if hasC {
		if firstPosIdx < 0 || firstPosIdx >= len(args) {
			return nil, false, fmt.Errorf("blocked by host permission policy (%s -c missing script argument)", cmd)
		}
		sc := args[firstPosIdx]
		if strings.Contains(sc, "$") {
			return nil, true, fmt.Errorf("blocked by host permission policy (variable expansion in %s -c disallowed)", cmd)
		}
		scripts = append(scripts, sc)
	} else if hasS {
		return nil, false, fmt.Errorf("blocked by host permission policy (%s -s reads uninspected commands from stdin)", cmd)
	} else if firstPosIdx >= 0 && firstPosIdx < len(args) {
		return nil, false, fmt.Errorf("blocked by host permission policy (%s executing script file %q disallowed; script files cannot be statically inspected)", cmd, args[firstPosIdx])
	}
	return scripts, false, nil
}

func checkSegmentSafety(words []string) error {
	if len(words) == 0 {
		return nil
	}
	idx, viaXargs, err := unwrapSegmentCommand(words)
	if err != nil {
		return err
	}
	if idx >= len(words) {
		return nil
	}
	if strings.Contains(words[idx], "$") {
		return fmt.Errorf("blocked by host permission policy (variable expansion in command %q)", words[idx])
	}
	if hasGlobOrExpandMeta(words[idx]) {
		return fmt.Errorf("blocked by host permission policy (glob or tilde expansion in command %q)", words[idx])
	}
	cmd := strings.ToLower(filepath.Base(words[idx]))
	args := words[idx+1:]
	switch {
	case cmd == "export" || cmd == "declare" || cmd == "typeset" || cmd == "local" || cmd == "readonly" || cmd == "unset":
		for _, a := range args {
			if strings.HasPrefix(a, "-") || strings.HasPrefix(a, "+") {
				continue
			}
			if strings.Contains(a, "=") {
				if err := checkInlineEnvAssignment(a); err != nil {
					return err
				}
			} else if err := checkEnvVarNameAllowed(a); err != nil {
				return err
			}
		}
	case cmd == "printf":
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "--" {
				break
			}
			if a == "-v" && i+1 < len(args) {
				if err := checkEnvVarNameAllowed(args[i+1]); err != nil {
					return err
				}
				i++
			} else if strings.HasPrefix(a, "-v") && len(a) > 2 {
				if err := checkEnvVarNameAllowed(a[2:]); err != nil {
					return err
				}
			}
		}
	case cmd == "read" || cmd == "mapfile" || cmd == "readarray":
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "--" {
				for _, v := range args[i+1:] {
					if err := checkEnvVarNameAllowed(v); err != nil {
						return err
					}
				}
				break
			}
			if strings.HasPrefix(a, "-") && len(a) > 1 {
				if cmd == "read" && (a == "-a" || a == "-u" || a == "-d" || a == "-n" || a == "-N" || a == "-p" || a == "-t" || a == "-i") && i+1 < len(args) {
					if a == "-a" {
						if err := checkEnvVarNameAllowed(args[i+1]); err != nil {
							return err
						}
					}
					i++
				} else if (cmd == "mapfile" || cmd == "readarray") && (a == "-d" || a == "-n" || a == "-O" || a == "-s" || a == "-u" || a == "-C" || a == "-c") && i+1 < len(args) {
					i++
				}
				continue
			}
			if err := checkEnvVarNameAllowed(a); err != nil {
				return err
			}
		}
	case cmd == "alias":
		for _, a := range args {
			if strings.Contains(a, "=") {
				return fmt.Errorf("blocked by host permission policy (defining shell aliases disallowed)")
			}
		}
	case cmd == "enable":
		for _, a := range args {
			if a == "-f" || strings.HasPrefix(a, "-f") {
				return fmt.Errorf("blocked by host permission policy (enable -f dynamic builtin loading disallowed)")
			}
		}
	case cmd == "eval":
		return fmt.Errorf("blocked by host permission policy (eval disallowed; dynamic command evaluation cannot be statically inspected)")
	case cmd == "getopts":
		if len(args) >= 2 {
			if err := checkEnvVarNameAllowed(args[1]); err != nil {
				return err
			}
		}
	case cmd == "find":
		for _, a := range args {
			switch a {
			case "-exec", "-execdir", "-ok", "-okdir":
				return fmt.Errorf("blocked by host permission policy (find %s arbitrary command execution disallowed)", a)
			}
		}
	case cmd == "awk" || cmd == "gawk" || cmd == "mawk" || cmd == "nawk":
		joined := strings.ToLower(strings.Join(args, " "))
		if strings.Contains(joined, "system") || strings.Contains(joined, "getline") || strings.Contains(joined, "|") {
			return fmt.Errorf("blocked by host permission policy (%s command execution/piping disallowed)", cmd)
		}
		for _, a := range args {
			if a == "-f" || a == "--file" || strings.HasPrefix(a, "-f") || strings.HasPrefix(a, "--file=") ||
				a == "-i" || a == "--include" || strings.HasPrefix(a, "-i") || strings.HasPrefix(a, "--include=") ||
				a == "-l" || a == "--load" || strings.HasPrefix(a, "-l") || strings.HasPrefix(a, "--load=") {
				return fmt.Errorf("blocked by host permission policy (%s external script/library flag %q disallowed)", cmd, a)
			}
		}
	case cmd == "tar":
		for _, a := range args {
			if a == "--to-command" || strings.HasPrefix(a, "--to-command=") ||
				a == "--checkpoint-action" || strings.HasPrefix(a, "--checkpoint-action=") ||
				a == "--use-compress-program" || strings.HasPrefix(a, "--use-compress-program=") ||
				a == "-I" {
				return fmt.Errorf("blocked by host permission policy (tar command execution flag %q disallowed)", a)
			}
		}
	case cmd == "sudo" || cmd == "su" || cmd == "doas":
		return fmt.Errorf("blocked by host permission policy (privileged command %q)", cmd)
	case cmd == "mkfs" || strings.HasPrefix(cmd, "mkfs."):
		return fmt.Errorf("blocked by host permission policy (filesystem formatter %q)", cmd)
	case cmd == "dd":
		for _, a := range args {
			if strings.Contains(a, "$") {
				return fmt.Errorf("blocked by host permission policy (variable expansion in dd argument %q disallowed)", a)
			}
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
		// Skip git global flags (`-C <dir>`, `--git-dir <d>`, etc.) to find the
		// real subcommand, blocking config/exec-path/pack-command injection flags
		// (`-c`, `--config-env`, `--exec-path`, `--upload-pack`, `--receive-pack`).
		gi := 0
		for gi < len(args) {
			ga := args[gi]
			if !strings.HasPrefix(ga, "-") {
				break
			}
			if ga == "-c" || (strings.HasPrefix(ga, "-c") && !strings.HasPrefix(ga, "--")) ||
				ga == "--config-env" || strings.HasPrefix(ga, "--config-env=") ||
				ga == "--exec-path" || strings.HasPrefix(ga, "--exec-path=") {
				return fmt.Errorf("blocked by host permission policy (git %q config/exec override disallowed)", ga)
			}
			gi++
			switch ga {
			case "-C", "--git-dir", "--work-tree", "--namespace", "--super-prefix":
				if gi < len(args) {
					gi++
				}
			}
		}
		for _, a := range args[gi:] {
			lowA := strings.ToLower(a)
			if a == "--upload-pack" || strings.HasPrefix(a, "--upload-pack=") ||
				a == "--receive-pack" || strings.HasPrefix(a, "--receive-pack=") ||
				strings.HasPrefix(lowA, "ext::") ||
				(a == "-u" && gi < len(args) && (strings.ToLower(args[gi]) == "clone" || strings.ToLower(args[gi]) == "fetch" || strings.ToLower(args[gi]) == "ls-remote")) {
				return fmt.Errorf("blocked by host permission policy (git pack-exec/ext protocol %q disallowed)", a)
			}
		}
		if gi < len(args) {
			sub := strings.ToLower(args[gi])
			if sub == "push" {
				for _, a := range args[gi+1:] {
					if a == "--force" || a == "-f" || a == "--force-with-lease" || strings.HasPrefix(a, "--force-with-lease=") ||
						(strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.ContainsRune(a[1:], 'f')) {
						return fmt.Errorf("blocked by host permission policy (git push force)")
					}
				}
			} else if sub == "config" {
				for _, a := range args[gi+1:] {
					key, _, _ := strings.Cut(strings.ToLower(a), "=")
					if strings.HasPrefix(key, "alias.") || strings.HasPrefix(key, "filter.") ||
						key == "core.sshcommand" || key == "core.fsmonitor" || key == "core.pager" ||
						key == "core.hookspath" || key == "core.editor" || key == "core.askpass" ||
						key == "diff.external" || key == "credential.helper" {
						return fmt.Errorf("blocked by host permission policy (git config %q disallowed)", a)
					}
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
	return checkCommandPolicyStrictDepth(command, allowPatterns, enforceAllow, denyPatterns, 0)
}

func checkCommandPolicyStrictDepth(command string, allowPatterns []string, enforceAllow bool, denyPatterns []string, depth int) error {
	if depth > 4 {
		return fmt.Errorf("blocked by host permission policy (nested shell command depth exceeded)")
	}
	rawLow := strings.ToLower(strings.TrimSpace(command))
	if strings.Contains(rawLow, ":(){") {
		return fmt.Errorf("blocked by host permission policy (fork bomb pattern)")
	}
	if err := checkShellMeta(command, enforceAllow); err != nil {
		return err
	}
	detailedSegs := splitShellSegmentsDetailed(command)
	hasPipe := strings.Contains(strings.ReplaceAll(command, "||", ""), "|")
	var normParts []string
	var nestedScripts []string
	priorStdinRedir := false
	denyBaseCmds := map[string]bool{}
	for _, pat := range denyPatterns {
		fields := strings.Fields(strings.ToLower(strings.TrimSpace(pat)))
		if len(fields) > 0 {
			denyBaseCmds[filepath.Base(fields[0])] = true
		}
	}
	for si, dseg := range detailedSegs {
		seg := dseg.words
		if err := checkSegmentSafety(seg); err != nil {
			return err
		}
		normParts = append(normParts, strings.ToLower(strings.Join(seg, " ")))
		if idx, viaXargs, err := unwrapSegmentCommand(seg); err == nil && idx < len(seg) {
			unwrapped := seg[idx:]
			normParts = append(normParts, strings.ToLower(strings.Join(unwrapped, " ")))
			cmd := strings.ToLower(filepath.Base(unwrapped[0]))
			if viaXargs && shellInterpreters[cmd] {
				return fmt.Errorf("blocked by host permission policy (xargs invoking shell interpreter %q disallowed)", cmd)
			}
			if denyBaseCmds[cmd] || cmd == "rm" || cmd == "git" || cmd == "dd" || cmd == "find" ||
				cmd == "awk" || cmd == "gawk" || cmd == "mawk" || cmd == "nawk" ||
				cmd == "export" || cmd == "declare" || cmd == "typeset" || cmd == "local" ||
				cmd == "readonly" || cmd == "unset" || cmd == "printf" || cmd == "read" ||
				cmd == "mapfile" || cmd == "readarray" || cmd == "getopts" {
				for _, a := range unwrapped[1:] {
					if strings.Contains(a, "$") {
						return fmt.Errorf("blocked by host permission policy (variable expansion in arguments to %q disallowed)", cmd)
					}
				}
			}
			scripts, _, serr := extractShellCScripts(cmd, unwrapped[1:])
			if serr != nil {
				return serr
			}
			if shellInterpreters[cmd] && len(scripts) == 0 && ((si > 0 && hasPipe) || dseg.hasStdinRedir || priorStdinRedir || len(unwrapped) == 1) {
				return fmt.Errorf("blocked by host permission policy (piping, redirecting, or reading stdin into shell interpreter %q disallowed)", cmd)
			}
			nestedScripts = append(nestedScripts, scripts...)
		}
		if dseg.hasStdinRedir {
			priorStdinRedir = true
		}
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
		for _, dseg := range detailedSegs {
			segLine := strings.ToLower(strings.Join(dseg.words, " "))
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
	for _, sc := range nestedScripts {
		if err := checkCommandPolicyStrictDepth(sc, allowPatterns, enforceAllow, denyPatterns, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// validateExtraEnv blocks caller-supplied environment overrides that hijack
// shell startup, dynamic linkers, toolchains, git hooks/fsmonitor, or binary
// lookup. Under enforceAllow, only a strict safe allowlist is permitted (M-02).
var validEnvKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var safeEnforceAllowEnv = map[string]bool{
	"GNOROOT":               true,
	"GNOPROVE_LOCAL":        true,
	"GNOPROVE_TIMEOUT":      true,
	"GNOPROVE_EXPERIMENTAL": true,
	"NO_COLOR":              true,
	"TERM":                  true,
	"TZ":                    true,
	"LC_ALL":                true,
	"LANG":                  true,
}

func validateExtraEnv(env map[string]string, enforceAllow bool) error {
	blocked := map[string]bool{
		"PATH": true, "FPATH": true, "HOME": true, "TMPDIR": true, "SHELL": true,
		"BASH_ENV": true, "ENV": true, "PROMPT_COMMAND": true, "PS4": true,
		"IFS": true, "CDPATH": true, "SHELLOPTS": true, "BASHOPTS": true, "ZDOTDIR": true,
		"EDITOR": true, "VISUAL": true, "PAGER": true, "MANPAGER": true, "BROWSER": true,
		"LESSOPEN": true, "LESSCLOSE": true, "AWKPATH": true, "AWKLIBPATH": true,
		"SUDO_ASKPASS": true, "SSH_ASKPASS": true, "SSH_AUTH_SOCK": true,
		"CC": true, "CXX": true, "FC": true, "AR": true, "LD": true, "AS": true, "RANLIB": true,
		"CC_FOR_TARGET": true, "CXX_FOR_TARGET": true,
		"MAKE": true, "MAKEFLAGS": true, "GNUMAKEFLAGS": true, "MFLAGS": true,
		"PKG_CONFIG": true, "PKG_CONFIG_PATH": true, "PKG_CONFIG_LIBDIR": true,
		"OPENSSL_CONF": true, "OPENSSL_ENGINES": true, "OPENSSL_MODULES": true,
		"GOFLAGS": true, "GOENV": true, "GOCACHEPROG": true, "GOTOOLCHAIN": true,
		"GOROOT": true, "GOROOT_FINAL": true, "GOPATH": true, "GOBIN": true,
		"GOPROXY": true, "GOCACHE": true, "GOMODCACHE": true,
		"GONOSUMDB": true, "GONOPROXY": true, "GOPRIVATE": true,
		"CARGO_HOME": true, "RUSTC_WRAPPER": true, "RUSTC_WORKSPACE_WRAPPER": true,
		"NPM_CONFIG_SCRIPT_SHELL": true,
		"GCONV_PATH": true, "LOCPATH": true, "HOSTALIASES": true, "RESOLV_HOST_CONF": true,
		"CURL_HOME": true, "WGETRC": true, "NETRC": true,
		"Z3": true, "GNOBIN": true, "DOCKER_HOST": true, "DOCKER_CONTEXT": true, "DOCKER_CONFIG": true,
		"JAVA_TOOL_OPTIONS": true, "_JAVA_OPTIONS": true, "JDK_JAVA_OPTIONS": true, "CLASSPATH": true,
		"MAVEN_OPTS": true, "GRADLE_OPTS": true,
	}
	blockedPrefixes := []string{
		"BASH_FUNC_", "LD_", "DYLD_", "GIT_", "CGO_", "PYTHON", "NODE_", "RUBY", "PERL", "XDG_", "DOCKER_", "JAVA_", "JDK_", "PKG_CONFIG_", "OPENSSL_",
	}
	allowedGnoproveEnv := map[string]bool{
		"GNOPROVE_LOCAL":        true,
		"GNOPROVE_TIMEOUT":      true,
		"GNOPROVE_EXPERIMENTAL": true,
	}
	for k, v := range env {
		if !validEnvKeyRe.MatchString(k) {
			return fmt.Errorf("blocked by host permission policy (invalid env key %q)", k)
		}
		if strings.ContainsRune(v, 0) {
			return fmt.Errorf("blocked by host permission policy (NUL byte in env value for %q)", k)
		}
		up := strings.ToUpper(k)
		if enforceAllow {
			if !safeEnforceAllowEnv[up] {
				return fmt.Errorf("blocked by host permission policy (env override %q not in enforce-allow allowlist)", k)
			}
			continue
		}
		if strings.HasPrefix(up, "GNOPROVE_") && !allowedGnoproveEnv[up] {
			return fmt.Errorf("blocked by host permission policy (disallowed env override %q)", k)
		}
		if blocked[up] {
			return fmt.Errorf("blocked by host permission policy (disallowed env override %q)", k)
		}
		for _, pref := range blockedPrefixes {
			if strings.HasPrefix(up, pref) {
				return fmt.Errorf("blocked by host permission policy (disallowed env override %q)", k)
			}
		}
	}
	return nil
}

// validateVerifyExtraArgs restricts gnoprove_verify's extra_args to safe
// verification/diagnostic flags so mode-switching, file-writing, binary-running
// (`-z3`), gate-weakening (`-gate`), or security-disabling (`-strict-ai=false`,
// `-vacuity=false`, `-verify=false`, `-audit=false`) flags cannot be smuggled.
func validateVerifyExtraArgs(extra []string) error {
	_, err := sanitizeVerifyExtraArgsInRepo("", extra)
	return err
}

func validateVerifyExtraArgsInRepo(repoDir string, extra []string) error {
	_, err := sanitizeVerifyExtraArgsInRepo(repoDir, extra)
	return err
}

// sanitizeVerifyExtraArgsInRepo validates gnoprove_verify's extra_args,
// rejecting empty/whitespace-padded tokens, flag-shaped values, disallowed
// flags, or escaping path flags, and returning a canonicalized argument slice
// whose path values have been resolved inside repoDir.
func sanitizeVerifyExtraArgsInRepo(repoDir string, extra []string) ([]string, error) {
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
	sanitized := make([]string, 0, len(extra))
	for i := 0; i < len(extra); i++ {
		raw := extra[i]
		if raw == "" || raw != strings.TrimSpace(raw) || strings.ContainsAny(raw, "\x00\n\r\t") {
			return nil, fmt.Errorf("disallowed empty or whitespace-padded token in extra_args: %q", raw)
		}
		if !strings.HasPrefix(raw, "-") || raw == "-" || raw == "--" || strings.HasPrefix(raw, "---") {
			return nil, fmt.Errorf("disallowed flag in extra_args: %q (mode-switching, file-writing, and gate-weakening flags are not permitted)", raw)
		}
		flagName, eqVal, hasEq := strings.Cut(raw, "=")
		if strings.HasPrefix(flagName, "--") {
			flagName = flagName[1:]
		}
		if boolFlags[flagName] {
			if hasEq {
				low := strings.ToLower(eqVal)
				switch low {
				case "true", "false", "1", "0", "t", "f":
				default:
					return nil, fmt.Errorf("disallowed boolean value in extra_args: %q", raw)
				}
				if securityBoolFlags[flagName] && low != "true" && low != "1" && low != "t" {
					return nil, fmt.Errorf("disallowed flag value in extra_args: %q (cannot disable security flag %s)", raw, flagName)
				}
				sanitized = append(sanitized, flagName+"="+low)
			} else {
				sanitized = append(sanitized, flagName)
			}
			continue
		}
		if valFlags[flagName] {
			val := eqVal
			if !hasEq {
				if i+1 >= len(extra) {
					return nil, fmt.Errorf("extra_args flag %q missing value", raw)
				}
				i++
				val = extra[i]
			}
			if val == "" || val != strings.TrimSpace(val) || strings.ContainsAny(val, "\x00\n\r\t") {
				return nil, fmt.Errorf("disallowed empty or whitespace-padded value for %s in extra_args: %q", flagName, val)
			}
			if strings.HasPrefix(val, "-") {
				return nil, fmt.Errorf("disallowed flag-shaped value for %s in extra_args: %q", flagName, val)
			}
			if pathValFlags[flagName] {
				parts := []string{val}
				if flagName == "-spec" {
					parts = strings.Split(val, ",")
				}
				resolvedParts := make([]string, 0, len(parts))
				for _, p := range parts {
					if p == "" || p != strings.TrimSpace(p) {
						return nil, fmt.Errorf("disallowed empty or whitespace-padded path for %s in extra_args: %q", flagName, val)
					}
					if repoDir == "" {
						if err := checkConfinedPath("", p); err != nil {
							return nil, fmt.Errorf("disallowed path for %s in extra_args: %v", flagName, err)
						}
						resolvedParts = append(resolvedParts, p)
					} else {
						_, realP, err := resolvePathInRepo(repoDir, p)
						if err != nil {
							return nil, fmt.Errorf("disallowed path for %s in extra_args: %v", flagName, err)
						}
						resolvedParts = append(resolvedParts, realP)
					}
				}
				val = strings.Join(resolvedParts, ",")
			}
			sanitized = append(sanitized, flagName, val)
			continue
		}
		return nil, fmt.Errorf("disallowed flag in extra_args: %q (mode-switching, file-writing, and gate-weakening flags are not permitted)", raw)
	}
	if err := checkStrictAIExtraArgsConflict(false, sanitized); err != nil {
		return nil, err
	}
	return sanitized, nil
}

// checkStrictAIExtraArgsConflict rejects `-safety`, `-func`, and `-partial`
// whenever strict-ai or audit mode is active (HIGH-02).
func checkStrictAIExtraArgsConflict(strictAI bool, sanitized []string) error {
	strictActive := strictAI
	for _, tok := range sanitized {
		fn, _, _ := strings.Cut(tok, "=")
		if fn == "-strict-ai" || fn == "-audit" {
			strictActive = true
		}
	}
	if !strictActive {
		return nil
	}
	for _, tok := range sanitized {
		fn, eqVal, hasEq := strings.Cut(tok, "=")
		if fn == "-safety" || fn == "-partial" {
			if !hasEq || (eqVal != "false" && eqVal != "0" && eqVal != "f") {
				return fmt.Errorf("disallowed flag %q under -strict-ai/-audit: full-package verification of all author contracts is required", tok)
			}
		}
		if fn == "-func" {
			return fmt.Errorf("disallowed flag %q under -strict-ai/-audit: function filtering skips contracts and is not permitted", tok)
		}
	}
	return nil
}

// splitRawPathComponents splits p on path separators WITHOUT lexically
// collapsing `..` segments, so symlink resolution precedes `..` traversal
// identically to the OS kernel.
func splitRawPathComponents(p string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(p); i++ {
		if p[i] == '/' || p[i] == os.PathSeparator {
			if i > start {
				parts = append(parts, p[start:i])
			}
			start = i + 1
		}
	}
	if start < len(p) {
		parts = append(parts, p[start:])
	}
	return parts
}

// resolvePathStepByStep performs kernel-faithful left-to-right path resolution
// starting from baseDir (which must already be canonical/symlink-free, or "/"
// for absolute paths), resolving every symlink component BEFORE processing any
// following `..` component, including dangling symlink targets.
func resolvePathStepByStep(baseDir, rawPath string, maxHops int) (string, error) {
	if strings.ContainsRune(rawPath, 0) {
		return "", fmt.Errorf("NUL byte in path")
	}
	cur := baseDir
	if filepath.IsAbs(rawPath) {
		cur = string(filepath.Separator)
	}
	if cur == "" {
		cur = string(filepath.Separator)
	}
	queue := splitRawPathComponents(rawPath)
	hops := 0
	missing := false
	for len(queue) > 0 {
		comp := queue[0]
		queue = queue[1:]
		if comp == "" || comp == "." {
			continue
		}
		if comp == ".." {
			if missing {
				return "", fmt.Errorf("invalid '..' traversal past non-existent component in %q", rawPath)
			}
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, comp)
		if missing {
			cur = next
			continue
		}
		info, err := os.Lstat(next)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				hops++
				if hops > maxHops {
					return "", fmt.Errorf("too many symlink levels resolving %q", rawPath)
				}
				linkTarget, rerr := os.Readlink(next)
				if rerr != nil {
					return "", rerr
				}
				if filepath.IsAbs(linkTarget) {
					cur = string(filepath.Separator)
				}
				linkParts := splitRawPathComponents(linkTarget)
				queue = append(linkParts, queue...)
				continue
			}
			cur = next
			continue
		}
		if os.IsNotExist(err) {
			missing = true
			cur = next
			continue
		}
		return "", err
	}
	return cur, nil
}

// resolveSymlinksAllowDangling resolves every symlink component along absPath
// left-to-right (resolving symlinks before any `..` segments), including
// dangling file or directory symlinks, up to maxHops hops.
func resolveSymlinksAllowDangling(absPath string, maxHops int) (string, error) {
	if !filepath.IsAbs(absPath) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		realWD, err := filepath.EvalSymlinks(wd)
		if err != nil {
			realWD = wd
		}
		return resolvePathStepByStep(realWD, absPath, maxHops)
	}
	return resolvePathStepByStep(string(filepath.Separator), absPath, maxHops)
}

// resolvePathInRepo resolves symlinks left-to-right (resolving every symlink
// BEFORE any `..` segment, including dangling symlinks) relative to realRepo
// and confirms the resolved path remains inside realRepo.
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
	if filepath.IsAbs(p) {
		realTarget, err = resolvePathStepByStep(string(filepath.Separator), p, 40)
	} else {
		realTarget, err = resolvePathStepByStep(realRepo, p, 40)
	}
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(realRepo, realTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", fmt.Errorf("path escapes repository root: %q", p)
	}
	return realTarget, realTarget, nil
}

// resolveZ3Dir prevents arbitrary host binary execution via `z3_dir`: callers
// may not point gnoprove at an arbitrary directory containing an attacker `z3`
// executable; only a path matching the server's own trusted Z3/GNOPROVE_Z3 env
// is permitted (M-01).
func resolveZ3Dir(z3dir string) (string, error) {
	z := strings.TrimSpace(z3dir)
	if z == "" {
		return "", nil
	}
	if strings.ContainsRune(z, 0) {
		return "", fmt.Errorf("invalid z3_dir: NUL byte")
	}
	realZ, err := resolveSymlinksAllowDangling(z, 40)
	if err != nil {
		return "", fmt.Errorf("disallowed z3_dir: %v", err)
	}
	for _, envName := range []string{"Z3", "GNOPROVE_Z3"} {
		trusted := strings.TrimSpace(os.Getenv(envName))
		if trusted == "" {
			continue
		}
		realT, err := resolveSymlinksAllowDangling(trusted, 40)
		if err == nil && realZ == realT {
			return realZ, nil
		}
	}
	return "", fmt.Errorf("disallowed z3_dir %q: cannot execute untrusted host z3 binary (configure Z3 on the MCP server instead)", z3dir)
}

func validateZ3Dir(z3dir string) error {
	_, err := resolveZ3Dir(z3dir)
	return err
}

// resolveGnoRoot allows gnoroot only when it stays inside repoDir or matches
// the server's trusted GNOROOT environment variable (M-04).
func resolveGnoRoot(repoDir, gr string) (string, error) {
	g := strings.TrimSpace(gr)
	if g == "" {
		return "", nil
	}
	if strings.ContainsRune(g, 0) {
		return "", fmt.Errorf("invalid gnoroot: NUL byte")
	}
	if _, realG, err := resolvePathInRepo(repoDir, g); err == nil {
		return realG, nil
	}
	if trusted := strings.TrimSpace(os.Getenv("GNOROOT")); trusted != "" {
		realG, r1 := resolveSymlinksAllowDangling(g, 40)
		realT, r2 := resolveSymlinksAllowDangling(trusted, 40)
		if r1 == nil && r2 == nil && realG == realT {
			return realG, nil
		}
	}
	return "", fmt.Errorf("disallowed gnoroot %q: must be inside repository root or match server GNOROOT", gr)
}

func validateGnoRoot(repoDir, gr string) error {
	_, err := resolveGnoRoot(repoDir, gr)
	return err
}

func checkConfinedPath(repoDir, p string) error {
	if strings.ContainsRune(p, 0) {
		return fmt.Errorf("NUL byte in path")
	}
	clean := filepath.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path traversal disallowed: %q", p)
	}
	if repoDir == "" {
		if filepath.IsAbs(p) {
			return fmt.Errorf("absolute path disallowed: %q", p)
		}
		for _, comp := range splitRawPathComponents(p) {
			if comp == ".." {
				return fmt.Errorf("path traversal disallowed: %q", p)
			}
		}
		return nil
	}
	_, _, err := resolvePathInRepo(repoDir, p)
	return err
}

// resolveInitSpecOut constrains gnoprove_init_spec's out path to a new
// `.spec.gno` file inside repoDir (after kernel-faithful left-to-right symlink
// resolution), preventing symlink+`..` escapes, dangling-symlink escapes, or
// overwrites, and returns the canonical resolved target path.
func resolveInitSpecOut(repoDir, out string) (string, error) {
	if !strings.HasSuffix(out, ".spec.gno") {
		return "", fmt.Errorf("gnoprove_init_spec out path must end in .spec.gno: %q", out)
	}
	_, realTarget, err := resolvePathInRepo(repoDir, out)
	if err != nil {
		return "", fmt.Errorf("gnoprove_init_spec out %v", err)
	}
	if !strings.HasSuffix(realTarget, ".spec.gno") {
		return "", fmt.Errorf("gnoprove_init_spec resolved out path must end in .spec.gno: %q", out)
	}
	if _, err := os.Lstat(realTarget); err == nil {
		return "", fmt.Errorf("gnoprove_init_spec refuses to overwrite existing file or symlink: %q", out)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return realTarget, nil
}

func validateInitSpecOut(repoDir, out string) error {
	_, err := resolveInitSpecOut(repoDir, out)
	return err
}

// validateConfigFileInRepo parses a gnoprove.toml file (already confined inside
// repoDir) and ensures every target `path` and `spec` resolves inside repoDir
// without environment-variable expansion (`$VAR`), `export_spec` has no path
// separators/traversal, and `repro_run = true` is forbidden.
func validateConfigFileInRepo(repoDir, realConfigPath string) error {
	raw, err := os.ReadFile(realConfigPath)
	if err != nil {
		return fmt.Errorf("read config %q: %v", realConfigPath, err)
	}
	cfgDir, err := resolveSymlinksAllowDangling(filepath.Dir(realConfigPath), 40)
	if err != nil {
		return fmt.Errorf("resolve config dir %q: %v", realConfigPath, err)
	}
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return err
	}
	realRepo, err := filepath.EvalSymlinks(absRepo)
	if err != nil {
		return err
	}
	checkCfgPath := func(field, val string) error {
		if val == "" {
			return fmt.Errorf("disallowed empty %s in config", field)
		}
		if strings.Contains(val, "$") {
			return fmt.Errorf("disallowed environment expansion in config %s: %q", field, val)
		}
		if strings.ContainsRune(val, 0) {
			return fmt.Errorf("NUL byte in config %s", field)
		}
		var resolved string
		var rerr error
		if filepath.IsAbs(val) {
			resolved, rerr = resolvePathStepByStep(string(filepath.Separator), val, 40)
		} else {
			resolved, rerr = resolvePathStepByStep(cfgDir, val, 40)
		}
		if rerr != nil {
			return fmt.Errorf("disallowed config %s %q: %v", field, val, rerr)
		}
		rel, rerr := filepath.Rel(realRepo, resolved)
		if rerr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return fmt.Errorf("config %s escapes repository root: %q", field, val)
		}
		return nil
	}
	const (
		secNone = iota
		secDefaults
		secTarget
	)
	section := secNone
	targets := 0
	for idx, rawLine := range strings.Split(string(raw), "\n") {
		lineNum := idx + 1
		line := strings.TrimSpace(stripConfigComment(rawLine))
		if line == "" {
			continue
		}
		if line == "[defaults]" {
			section = secDefaults
			continue
		}
		if line == "[[target]]" {
			section = secTarget
			targets++
			continue
		}
		if strings.HasPrefix(line, "[") {
			return fmt.Errorf("config line %d: unsupported section %s", lineNum, line)
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return fmt.Errorf("config line %d: expected key = value", lineNum)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if section == secNone {
			return fmt.Errorf("config line %d: key %q outside [defaults] or [[target]]", lineNum, key)
		}
		switch key {
		case "repro_run":
			if val == "true" {
				return fmt.Errorf("config line %d: repro_run = true is disallowed via MCP", lineNum)
			}
			if val != "false" {
				return fmt.Errorf("config line %d: invalid boolean for repro_run: %q", lineNum, val)
			}
		case "path":
			if section != secTarget {
				return fmt.Errorf("config line %d: path only allowed inside [[target]]", lineNum)
			}
			s, perr := parseConfigString(val)
			if perr != nil {
				return fmt.Errorf("config line %d: path: %v", lineNum, perr)
			}
			if err := checkCfgPath("path", s); err != nil {
				return err
			}
		case "spec":
			if section != secTarget {
				return fmt.Errorf("config line %d: spec only allowed inside [[target]]", lineNum)
			}
			specs, perr := parseConfigStringOrArray(val)
			if perr != nil {
				return fmt.Errorf("config line %d: spec: %v", lineNum, perr)
			}
			for _, sp := range specs {
				for _, part := range strings.Split(sp, ",") {
					part = strings.TrimSpace(part)
					if part == "" {
						return fmt.Errorf("config line %d: empty path in spec list %q", lineNum, sp)
					}
					if err := checkCfgPath("spec", part); err != nil {
						return err
					}
				}
			}
		case "export_spec":
			if section != secTarget {
				return fmt.Errorf("config line %d: export_spec only allowed inside [[target]]", lineNum)
			}
			s, perr := parseConfigString(val)
			if perr != nil {
				return fmt.Errorf("config line %d: export_spec: %v", lineNum, perr)
			}
			if s == "" || strings.ContainsAny(s, "$/\\\x00") || strings.Contains(s, "..") {
				return fmt.Errorf("config line %d: disallowed export_spec %q", lineNum, s)
			}
		case "name":
			if section != secTarget {
				return fmt.Errorf("config line %d: name only allowed inside [[target]]", lineNum)
			}
			if _, perr := parseConfigString(val); perr != nil {
				return fmt.Errorf("config line %d: name: %v", lineNum, perr)
			}
		case "depends_on":
			if section != secTarget {
				return fmt.Errorf("config line %d: depends_on only allowed inside [[target]]", lineNum)
			}
			if _, perr := parseConfigStringOrArray(val); perr != nil {
				return fmt.Errorf("config line %d: depends_on: %v", lineNum, perr)
			}
		case "allow_fail":
			if section != secTarget {
				return fmt.Errorf("config line %d: allow_fail only allowed inside [[target]]", lineNum)
			}
			if val != "true" && val != "false" {
				return fmt.Errorf("config line %d: invalid boolean for allow_fail: %q", lineNum, val)
			}
		case "verify", "vacuity", "strict_ai", "check_overflow", "auto_fold", "auto_frame",
			"counterexample", "repro", "warm", "incremental", "partial", "safety":
			if val != "true" && val != "false" {
				return fmt.Errorf("config line %d: invalid boolean for %s: %q", lineNum, key, val)
			}
		default:
			return fmt.Errorf("config line %d: unknown or disallowed option %q", lineNum, key)
		}
	}
	if targets == 0 {
		return fmt.Errorf("config defines no [[target]] entries")
	}
	return nil
}

func stripConfigComment(s string) string {
	inDouble, inSingle, escaped := false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble {
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '#':
			return s[:i]
		}
	}
	return s
}

func parseConfigString(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var out strings.Builder
		escaped := false
		for i := 1; i < len(s)-1; i++ {
			c := s[i]
			if escaped {
				switch c {
				case '"', '\\':
					out.WriteByte(c)
				case 'n':
					out.WriteByte('\n')
				case 't':
					out.WriteByte('\t')
				default:
					return "", fmt.Errorf("unsupported escape \\%c", c)
				}
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			out.WriteByte(c)
		}
		if escaped {
			return "", fmt.Errorf("unterminated escape in %s", s)
		}
		return out.String(), nil
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1], nil
	}
	return "", fmt.Errorf("expected quoted string, got %q", s)
}

func parseConfigStringOrArray(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		if !strings.HasSuffix(s, "]") {
			return nil, fmt.Errorf("unterminated array %q", s)
		}
		inner := strings.TrimSpace(s[1 : len(s)-1])
		if inner == "" {
			return nil, nil
		}
		var out []string
		var cur strings.Builder
		inDouble, inSingle, escaped := false, false, false
		flush := func() error {
			part := strings.TrimSpace(cur.String())
			cur.Reset()
			if part == "" {
				return nil
			}
			str, err := parseConfigString(part)
			if err != nil {
				return err
			}
			out = append(out, str)
			return nil
		}
		for i := 0; i < len(inner); i++ {
			c := inner[i]
			if escaped {
				cur.WriteByte(c)
				escaped = false
				continue
			}
			if inDouble {
				if c == '\\' {
					escaped = true
				} else if c == '"' {
					inDouble = false
				}
				cur.WriteByte(c)
				continue
			}
			if inSingle {
				if c == '\'' {
					inSingle = false
				}
				cur.WriteByte(c)
				continue
			}
			switch c {
			case '"':
				inDouble = true
				cur.WriteByte(c)
			case '\'':
				inSingle = true
				cur.WriteByte(c)
			case ',':
				if err := flush(); err != nil {
					return nil, err
				}
			default:
				cur.WriteByte(c)
			}
		}
		if err := flush(); err != nil {
			return nil, err
		}
		return out, nil
	}
	single, err := parseConfigString(s)
	if err != nil {
		return nil, err
	}
	if single == "" {
		return nil, nil
	}
	return []string{single}, nil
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
		var realInput string
		if strings.TrimSpace(args.Input) != "" {
			var rerr error
			_, realInput, rerr = resolvePathInRepo(repoDir, strings.TrimSpace(args.Input))
			if rerr != nil {
				return errResult("disallowed input path: " + rerr.Error())
			}
		}
		var realConfig string
		if strings.TrimSpace(args.Config) != "" {
			var rerr error
			_, realConfig, rerr = resolvePathInRepo(repoDir, strings.TrimSpace(args.Config))
			if rerr != nil {
				return errResult("disallowed config path: " + rerr.Error())
			}
			if err := validateConfigFileInRepo(repoDir, realConfig); err != nil {
				return errResult("disallowed config file: " + err.Error())
			}
		}
		var realSpec string
		if strings.TrimSpace(args.Spec) != "" {
			var specParts []string
			for _, sp := range strings.Split(args.Spec, ",") {
				sp = strings.TrimSpace(sp)
				if sp == "" {
					continue
				}
				_, rSp, rerr := resolvePathInRepo(repoDir, sp)
				if rerr != nil {
					return errResult("disallowed spec path: " + rerr.Error())
				}
				specParts = append(specParts, rSp)
			}
			realSpec = strings.Join(specParts, ",")
		}
		realGnoRoot, err := resolveGnoRoot(repoDir, args.GnoRoot)
		if err != nil {
			return errResult(err.Error())
		}
		realZ3Dir, err := resolveZ3Dir(args.Z3Dir)
		if err != nil {
			return errResult(err.Error())
		}
		sanitizedExtra, err := sanitizeVerifyExtraArgsInRepo(repoDir, args.ExtraArgs)
		if err != nil {
			return errResult(err.Error())
		}
		if err := checkStrictAIExtraArgsConflict(args.StrictAI, sanitizedExtra); err != nil {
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
		// Place sanitized extra_args BEFORE structured flags so structured
		// security flags (`-verify`, `-vacuity`, `-strict-ai`, `-check-overflow`)
		// always win, and forward only canonicalized repo-confined paths.
		var flags []string
		flags = append(flags, sanitizedExtra...)
		if realConfig != "" {
			flags = append(flags, "-config", realConfig)
		}
		if realSpec != "" {
			flags = append(flags, "-spec", realSpec)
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
			return errResult("repro_run = true is disallowed via MCP")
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
		if realZ3Dir != "" {
			flags = append(flags, "-z3", realZ3Dir)
		}
		if realConfig == "" {
			flags = append(flags, "--", realInput)
		}

		env := map[string]string{"GNOPROVE_EXPERIMENTAL": "1"}
		if realGnoRoot != "" {
			env["GNOROOT"] = realGnoRoot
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
		_, realInput, err := resolvePathInRepo(repoDir, strings.TrimSpace(args.Input))
		if err != nil {
			return errResult("disallowed input path: " + err.Error())
		}
		flags := []string{"-init-spec"}
		if strings.TrimSpace(args.Out) != "" {
			realOut, err := resolveInitSpecOut(repoDir, strings.TrimSpace(args.Out))
			if err != nil {
				return errResult(err.Error())
			}
			flags = append(flags, "-o", realOut)
		}
		binPath, err := getRunnerBinPath()
		if err != nil {
			return errResult("failed to create runner temp dir: " + err.Error())
		}
		if out, code, err := execCmd(repoDir, nil, 120*time.Second, "go", "build", "-o", binPath, "."); err != nil || code != 0 {
			return errResult(fmt.Sprintf("go build failed (exit %d): %s", code, out))
		}
		flags = append(flags, "--", realInput)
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
		if enforceAllow && args.Env != nil {
			for k, v := range args.Env {
				if strings.EqualFold(k, "GNOROOT") {
					realGR, rerr := resolveGnoRoot(repoDir, v)
					if rerr != nil {
						return errResult("blocked by host permission policy: " + rerr.Error())
					}
					args.Env[k] = realGR
				}
			}
		}
		cwd := strings.TrimSpace(args.Cwd)
		if cwd == "" {
			cwd = repoDir
		} else if enforceAllow {
			_, realCwd, rerr := resolvePathInRepo(repoDir, cwd)
			if rerr != nil {
				return errResult("disallowed cwd: " + rerr.Error())
			}
			cwd = realCwd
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
		if enforceAllow && args.Env != nil {
			for k, v := range args.Env {
				if strings.EqualFold(k, "GNOROOT") {
					realGR, rerr := resolveGnoRoot(repoDir, v)
					if rerr != nil {
						return errResult("blocked by host permission policy: " + rerr.Error())
					}
					args.Env[k] = realGR
				}
			}
		}
		cwd := strings.TrimSpace(args.Cwd)
		if cwd == "" {
			cwd = repoDir
		} else if enforceAllow {
			_, realCwd, rerr := resolvePathInRepo(repoDir, cwd)
			if rerr != nil {
				return errResult("disallowed cwd: " + rerr.Error())
			}
			cwd = realCwd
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
