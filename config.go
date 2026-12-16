package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// projectConfig holds the parsed contents of a gnoprove.toml file.
type projectConfig struct {
	Defaults targetOptions
	Targets  []targetEntry
}

// targetOptions holds inheritable verification flags. Nil bool pointers mean
// "unset (inherit from [defaults] or built-in default)".
type targetOptions struct {
	Verify         *bool
	Vacuity        *bool
	StrictAI       *bool
	CheckOverflow  *bool
	AutoFold       *bool
	AutoFrame      *bool
	Counterexample *bool
	Repro          *bool
	ReproRun       *bool
	Warm           *bool
	Incremental    *bool
	Partial        *bool
	Safety         *bool
}

// targetEntry describes one [[target]] section in gnoprove.toml.
type targetEntry struct {
	Name       string
	Path       string
	Specs      []string
	ExportSpec string
	DependsOn  []string
	AllowFail  bool
	Options    targetOptions
}

// resolvedTarget is a targetEntry after inheriting [defaults] and CLI overrides.
type resolvedTarget struct {
	Name           string
	Path           string
	DisplayPath    string
	Specs          []string
	ExportSpec     string
	DependsOn      []string
	AllowFail      bool
	Verify         bool
	Vacuity        bool
	StrictAI       bool
	CheckOverflow  bool
	AutoFold       bool
	AutoFrame      bool
	Counterexample bool
	Repro          bool
	ReproRun       bool
	Warm           bool
	Incremental    bool
	Partial        bool
	Safety         bool
}

type configJSONReport struct {
	Version string              `json:"version"`
	Config  string              `json:"config"`
	Verdict string              `json:"verdict"`
	Passed  int                 `json:"passed"`
	Failed  int                 `json:"failed"`
	Allowed int                 `json:"allowed_fail,omitempty"`
	Targets []configTargetEntry `json:"targets"`
}

type configTargetEntry struct {
	Name       string     `json:"name"`
	Path       string     `json:"path"`
	AllowFail  bool       `json:"allow_fail,omitempty"`
	ExitCode   int        `json:"exit_code"`
	DurationMs int64      `json:"duration_ms"`
	Report     jsonReport `json:"report"`
}

func loadProjectConfig(path string) (*projectConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	return parseProjectConfig(string(raw), path)
}

// parseProjectConfig parses a strict, zero-dependency TOML subset supporting
// [defaults] and [[target]] tables with booleans, strings, and string arrays.
func parseProjectConfig(src, filename string) (*projectConfig, error) {
	cfg := &projectConfig{}
	const (
		secNone = iota
		secDefaults
		secTarget
	)
	section := secNone
	var cur *targetEntry

	lines := strings.Split(src, "\n")
	for idx, rawLine := range lines {
		lineNum := idx + 1
		line := strings.TrimSpace(stripTOMLComment(rawLine))
		if line == "" {
			continue
		}
		if line == "[defaults]" {
			section = secDefaults
			cur = nil
			continue
		}
		if line == "[[target]]" {
			cfg.Targets = append(cfg.Targets, targetEntry{})
			cur = &cfg.Targets[len(cfg.Targets)-1]
			section = secTarget
			continue
		}
		if strings.HasPrefix(line, "[") {
			return nil, fmt.Errorf("%s:%d: unsupported section %s (supported: [defaults], [[target]])", filename, lineNum, line)
		}

		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, fmt.Errorf("%s:%d: expected key = value, got %q", filename, lineNum, line)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" {
			return nil, fmt.Errorf("%s:%d: empty key", filename, lineNum)
		}

		switch section {
		case secNone:
			return nil, fmt.Errorf("%s:%d: key %q must appear inside [defaults] or [[target]]", filename, lineNum, key)
		case secDefaults:
			if err := applyTOMLOption(&cfg.Defaults, key, val); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", filename, lineNum, err)
			}
		case secTarget:
			switch key {
			case "name":
				s, err := parseTOMLString(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: name: %w", filename, lineNum, err)
				}
				cur.Name = s
			case "path":
				s, err := parseTOMLString(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: path: %w", filename, lineNum, err)
				}
				cur.Path = s
			case "spec":
				specs, err := parseTOMLStringOrArray(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: spec: %w", filename, lineNum, err)
				}
				cur.Specs = specs
			case "export_spec":
				s, err := parseTOMLString(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: export_spec: %w", filename, lineNum, err)
				}
				cur.ExportSpec = s
			case "depends_on":
				deps, err := parseTOMLStringOrArray(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: depends_on: %w", filename, lineNum, err)
				}
				cur.DependsOn = deps
			case "allow_fail":
				b, err := parseTOMLBool(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: allow_fail: %w", filename, lineNum, err)
				}
				cur.AllowFail = b
			default:
				if err := applyTOMLOption(&cur.Options, key, val); err != nil {
					return nil, fmt.Errorf("%s:%d: %w", filename, lineNum, err)
				}
			}
		}
	}

	if len(cfg.Targets) == 0 {
		return nil, fmt.Errorf("%s: no [[target]] entries defined", filename)
	}
	for i := range cfg.Targets {
		if strings.TrimSpace(cfg.Targets[i].Path) == "" {
			return nil, fmt.Errorf("%s: [[target]] #%d is missing required `path`", filename, i+1)
		}
		if cfg.Targets[i].Name == "" {
			cfg.Targets[i].Name = cfg.Targets[i].Path
		}
	}
	return cfg, nil
}

func applyTOMLOption(o *targetOptions, key, val string) error {
	b, err := parseTOMLBool(val)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	bp := new(bool)
	*bp = b
	switch key {
	case "verify":
		o.Verify = bp
	case "vacuity":
		o.Vacuity = bp
	case "strict_ai":
		o.StrictAI = bp
	case "check_overflow":
		o.CheckOverflow = bp
	case "auto_fold":
		o.AutoFold = bp
	case "auto_frame":
		o.AutoFrame = bp
	case "counterexample":
		o.Counterexample = bp
	case "repro":
		o.Repro = bp
	case "repro_run":
		o.ReproRun = bp
	case "warm":
		o.Warm = bp
	case "incremental":
		o.Incremental = bp
	case "partial":
		o.Partial = bp
	case "safety":
		o.Safety = bp
	default:
		return fmt.Errorf("unknown option %q", key)
	}
	return nil
}

func stripTOMLComment(s string) string {
	inDouble := false
	inSingle := false
	escaped := false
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

func parseTOMLBool(s string) (bool, error) {
	switch strings.TrimSpace(s) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("expected true or false, got %q", s)
	}
}

func parseTOMLString(s string) (string, error) {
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

func parseTOMLStringOrArray(s string) ([]string, error) {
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
		// Split on commas outside quotes.
		var cur strings.Builder
		inDouble := false
		inSingle := false
		escaped := false
		flush := func() error {
			part := strings.TrimSpace(cur.String())
			cur.Reset()
			if part == "" {
				return nil
			}
			str, err := parseTOMLString(part)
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
	single, err := parseTOMLString(s)
	if err != nil {
		return nil, err
	}
	if single == "" {
		return nil, nil
	}
	return []string{single}, nil
}

func resolveBool(override, target, def *bool, fallback bool) bool {
	if override != nil {
		return *override
	}
	if target != nil {
		return *target
	}
	if def != nil {
		return *def
	}
	return fallback
}

func resolveConfigTargets(cfg *projectConfig, configPath string, cliOverrides targetOptions) []resolvedTarget {
	baseDir := filepath.Dir(configPath)
	resolvePath := func(p string) string {
		p = os.ExpandEnv(p)
		if p == "" || filepath.IsAbs(p) || baseDir == "." || baseDir == "" {
			return filepath.Clean(p)
		}
		return filepath.Clean(filepath.Join(baseDir, p))
	}

	out := make([]resolvedTarget, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		specs := make([]string, 0, len(t.Specs))
		for _, sp := range t.Specs {
			specs = append(specs, resolvePath(sp))
		}
		rt := resolvedTarget{
			Name:           t.Name,
			Path:           resolvePath(t.Path),
			DisplayPath:    t.Path,
			Specs:          specs,
			ExportSpec:     t.ExportSpec,
			DependsOn:      t.DependsOn,
			AllowFail:      t.AllowFail,
			Verify:         resolveBool(cliOverrides.Verify, t.Options.Verify, cfg.Defaults.Verify, true),
			Vacuity:        resolveBool(cliOverrides.Vacuity, t.Options.Vacuity, cfg.Defaults.Vacuity, true),
			StrictAI:       resolveBool(cliOverrides.StrictAI, t.Options.StrictAI, cfg.Defaults.StrictAI, false),
			CheckOverflow:  resolveBool(cliOverrides.CheckOverflow, t.Options.CheckOverflow, cfg.Defaults.CheckOverflow, true),
			AutoFold:       resolveBool(cliOverrides.AutoFold, t.Options.AutoFold, cfg.Defaults.AutoFold, true),
			AutoFrame:      resolveBool(cliOverrides.AutoFrame, t.Options.AutoFrame, cfg.Defaults.AutoFrame, false),
			Counterexample: resolveBool(cliOverrides.Counterexample, t.Options.Counterexample, cfg.Defaults.Counterexample, true),
			Repro:          resolveBool(cliOverrides.Repro, t.Options.Repro, cfg.Defaults.Repro, false),
			ReproRun:       resolveBool(cliOverrides.ReproRun, t.Options.ReproRun, cfg.Defaults.ReproRun, false),
			Warm:           resolveBool(cliOverrides.Warm, t.Options.Warm, cfg.Defaults.Warm, false),
			Incremental:    resolveBool(cliOverrides.Incremental, t.Options.Incremental, cfg.Defaults.Incremental, false),
			Partial:        resolveBool(cliOverrides.Partial, t.Options.Partial, cfg.Defaults.Partial, false),
			Safety:         resolveBool(cliOverrides.Safety, t.Options.Safety, cfg.Defaults.Safety, false),
		}
		if rt.ReproRun {
			rt.Repro = true
		}
		if rt.Repro {
			rt.Counterexample = true
		}
		out = append(out, rt)
	}
	return out
}

// runConfig executes every [[target]] in gnoprove.toml sequentially (never
// running two Silicon containers concurrently) and emits either a human
// summary table, a merged SARIF 2.1.0 report, or a structured JSON suite report.
func runConfig(configPath string, cliOverrides targetOptions, z3dir, gnoBin string, outputJSON, asSARIF bool, reportMD string, stdout, stderr io.Writer) int {
	cfg, err := loadProjectConfig(configPath)
	if err != nil {
		fmt.Fprintf(stderr, "gnoprove: %v\n", err)
		return 2
	}
	targets := resolveConfigTargets(cfg, configPath, cliOverrides)
	targets, err = toposortTargets(targets)
	if err != nil {
		fmt.Fprintf(stderr, "gnoprove: %v\n", err)
		return 2
	}
	structured := outputJSON || asSARIF

	suite := configJSONReport{
		Version: proverVersion(),
		Config:  filepath.ToSlash(configPath),
		Targets: make([]configTargetEntry, 0, len(targets)),
	}
	var sarifReports []jsonReport
	exitCode := 0

	// Save global translator flags so each target runs isolated and leaves clean state.
	origSpec := sidecarSpecFlag
	origOverflow := checkOverflow
	origAutoFold := autoFold
	origAutoFrame := autoFrame
	origWarm := warmMode
	origIncremental := incrementalMode
	origComposed := composedSpeclib
	defer func() {
		sidecarSpecFlag = origSpec
		checkOverflow = origOverflow
		autoFold = origAutoFold
		autoFrame = origAutoFrame
		warmMode = origWarm
		incrementalMode = origIncremental
		composedSpeclib = origComposed
	}()
	origConfigMode := configMode
	configMode = true
	defer func() { configMode = origConfigMode }()

	vprTmpDir, err := os.MkdirTemp("", "gnoprove-config-*")
	if err != nil {
		fmt.Fprintf(stderr, "gnoprove: %v\n", err)
		return 2
	}
	defer os.RemoveAll(vprTmpDir)

	composeDir := filepath.Join(vprTmpDir, "composed-speclib")
	hasCompose := false
	for _, rt := range targets {
		if rt.ExportSpec != "" || len(rt.DependsOn) > 0 {
			hasCompose = true
			break
		}
	}
	origAllowed := composedAllowed
	origStrict := composedStrict
	defer func() {
		composedAllowed = origAllowed
		composedStrict = origStrict
	}()
	if hasCompose {
		if err := os.MkdirAll(composeDir, 0o755); err != nil {
			fmt.Fprintf(stderr, "gnoprove: %v\n", err)
			return 2
		}
		composedSpeclib = composeDir
		composedStrict = map[string]bool{}
	}

	passedTarget := map[string]bool{}
	strictTarget := map[string]bool{}
	exportedByTarget := map[string]string{}
	for i, rt := range targets {
		if !structured {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintf(stdout, "=== [%d/%d] %s (%s) ===\n", i+1, len(targets), rt.Name, rt.Path)
		}
		// Never verify a dependent target against an unverified dependency!
		var failedDep string
		var failedReason string
		for _, dep := range rt.DependsOn {
			if !passedTarget[dep] {
				failedDep = dep
				failedReason = fmt.Sprintf("dependency %q failed verification; skipping %q so unverified contracts are never assumed", dep, rt.Name)
				break
			}
			if rt.StrictAI && !strictTarget[dep] {
				failedDep = dep
				failedReason = fmt.Sprintf("dependency %q did not verify under strict_ai = true; skipping strict_ai target %q", dep, rt.Name)
				break
			}
		}
		if failedDep != "" {
			msg := failedReason
			if !structured {
				fmt.Fprintf(stdout, "BLOCKED: %s\n", msg)
			}
			rep := jsonReport{
				Version:     proverVersion(),
				Input:       filepath.ToSlash(rt.Path),
				Verdict:     "blocked",
				Diagnostics: []jsonDiagnostic{{File: filepath.ToSlash(rt.Path), Kind: "dependency_failed", Message: msg}},
			}
			suite.Targets = append(suite.Targets, configTargetEntry{
				Name:      rt.Name,
				Path:      filepath.ToSlash(rt.Path),
				AllowFail: rt.AllowFail,
				ExitCode:  1,
				Report:    rep,
			})
			sarifReports = append(sarifReports, rep)
			if rt.AllowFail {
				suite.Allowed++
			} else {
				suite.Failed++
				if exitCode == 0 {
					exitCode = 1
				}
			}
			continue
		}

		// Restrict composed spec imports for this target strictly to modules
		// exported by targets explicitly listed in rt.DependsOn.
		if hasCompose {
			allowed := map[string]bool{}
			for _, dep := range rt.DependsOn {
				if exp := exportedByTarget[dep]; exp != "" {
					allowed[exp] = true
				}
			}
			composedAllowed = allowed
		}

		start := time.Now()
		rep, rc := runSingleTarget(singleTargetOpts{
			input:          rt.Path,
			out:            filepath.Join(vprTmpDir, fmt.Sprintf("target_%d.vpr", i)),
			z3dir:          z3dir,
			gnoBin:         gnoBin,
			specFlag:       strings.Join(rt.Specs, ","),
			verify:         rt.Verify,
			vacuity:        rt.Vacuity,
			strictAI:       rt.StrictAI,
			checkOverflow:  rt.CheckOverflow,
			autoFold:       rt.AutoFold,
			autoFrame:      rt.AutoFrame,
			counterexample: rt.Counterexample,
			repro:          rt.Repro,
			reproRun:       rt.ReproRun,
			warm:           rt.Warm,
			incremental:    rt.Incremental,
			partial:        rt.Partial,
			safety:         rt.Safety,
			structured:     structured,
		})
		durMs := time.Since(start).Milliseconds()

		if rc == 0 {
			passedTarget[rt.Name] = true
			if rt.StrictAI {
				strictTarget[rt.Name] = true
			}
			if rt.ExportSpec != "" {
				if err := validateExportSpecName(rt.ExportSpec); err != nil {
					fmt.Fprintf(stderr, "gnoprove: export_spec for %s: %v\n", rt.Name, err)
					rc = 1
					passedTarget[rt.Name] = false
				} else if !rt.Verify || !rt.Vacuity || rt.Safety || rt.Partial ||
					rep.Record == nil || rep.Record.Backend != backendStatusVerified ||
					rep.Record.Filter != "full" || rep.Record.FunctionsDropped != 0 || rep.Record.exitCode() != 0 {
					fmt.Fprintf(stderr, "gnoprove: export_spec for %s requires full verification (-verify -vacuity, without safety or partial)\n", rt.Name)
					rc = 1
					passedTarget[rt.Name] = false
				} else if specText, serr := emitVerifiedSpecWithPremises(rt.Path, rt.Specs, reportUntestedPremises(rep)); serr != nil {
					fmt.Fprintf(stderr, "gnoprove: export_spec for %s: %v\n", rt.Name, serr)
					rc = 1
					passedTarget[rt.Name] = false
				} else {
					dest := filepath.Join(composeDir, filepath.FromSlash(rt.ExportSpec)+".spec")
					rel, rerr := filepath.Rel(composeDir, dest)
					if rerr != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
						fmt.Fprintf(stderr, "gnoprove: export_spec %q escapes compose directory\n", rt.ExportSpec)
						rc = 1
						passedTarget[rt.Name] = false
					} else if merr := os.MkdirAll(filepath.Dir(dest), 0o755); merr != nil {
						fmt.Fprintf(stderr, "gnoprove: mkdir export_spec: %v\n", merr)
						rc = 1
						passedTarget[rt.Name] = false
					} else if werr := os.WriteFile(dest, []byte(specText), 0o644); werr != nil {
						fmt.Fprintf(stderr, "gnoprove: write export_spec: %v\n", werr)
						rc = 1
						passedTarget[rt.Name] = false
					} else {
						exportedByTarget[rt.Name] = rt.ExportSpec
						composedStrict[rt.ExportSpec] = rt.StrictAI
						if !structured {
							fmt.Fprintf(stdout, "COMPOSE: exported verified contracts for %s -> use %q\n", rt.Name, rt.ExportSpec)
						}
					}
				}
			}
		}

		suite.Targets = append(suite.Targets, configTargetEntry{
			Name:       rt.Name,
			Path:       filepath.ToSlash(rt.Path),
			AllowFail:  rt.AllowFail,
			ExitCode:   rc,
			DurationMs: durMs,
			Report:     rep,
		})
		sarifReports = append(sarifReports, rep)

		if rc == 0 {
			suite.Passed++
		} else if rt.AllowFail {
			suite.Allowed++
		} else {
			suite.Failed++
			if rc > exitCode {
				exitCode = rc
			}
		}
	}

	if suite.Failed > 0 {
		suite.Verdict = "failed"
	} else {
		suite.Verdict = "passed"
	}
	for i := range suite.Targets {
		enrichReportDiagnostics(&suite.Targets[i].Report)
		sarifReports[i] = suite.Targets[i].Report
	}
	if reportMD != "" {
		mdReports := make([]jsonReport, len(suite.Targets))
		for i, entry := range suite.Targets {
			mdReports[i] = entry.Report
			if entry.Name != "" {
				mdReports[i].Input = entry.Name
			}
		}
		md := renderMarkdownReport(mdReports, fmt.Sprintf("gnoprove Audit (%s)", filepath.ToSlash(configPath)))
		if err := os.WriteFile(reportMD, []byte(md), 0o644); err != nil {
			fmt.Fprintf(stderr, "gnoprove: write -report-md %s: %v\n", reportMD, err)
		}
	}

	if asSARIF {
		_ = writeMergedSARIFReport(stdout, sarifReports)
		return exitCode
	}
	if outputJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(suite)
		return exitCode
	}

	fmt.Fprintf(stdout, "\n--- gnoprove config summary (%s) ---\n", configPath)
	for _, entry := range suite.Targets {
		status := "PASS"
		if entry.ExitCode != 0 {
			if entry.AllowFail {
				status = "ALLOW-FAIL"
			} else {
				status = "FAIL"
			}
		}
		fmt.Fprintf(stdout, "  %-10s %-28s %s (covered=%d, %dms)\n",
			status, entry.Name, entry.Report.Verdict, entry.Report.Covered, entry.DurationMs)
	}
	fmt.Fprintf(stdout, "total: %d passed, %d failed", suite.Passed, suite.Failed)
	if suite.Allowed > 0 {
		fmt.Fprintf(stdout, ", %d allowed-fail", suite.Allowed)
	}
	fmt.Fprintln(stdout)
	return exitCode
}

// validateExportSpecName rejects empty, absolute, backslash, or parent-traversing
// export_spec module names (same discipline as speclib.go).
func validateExportSpecName(name string) error {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") ||
		strings.Contains(name, "..") || filepath.IsAbs(name) {
		return fmt.Errorf("%q is not a valid export_spec module name", name)
	}
	return nil
}
