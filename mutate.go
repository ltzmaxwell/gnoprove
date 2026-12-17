package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Mutant describes a single-site source mutation generated for spec-strength
// (mutation) testing, similar to Certora Gambit.
type Mutant struct {
	ID          string `json:"id"`
	File        string `json:"file,omitempty"`
	Func        string `json:"func"`
	Line        int    `json:"line"`
	Kind        string `json:"kind"` // rel_boundary, arith_op, cond_polarity, drop_guard, drop_assign, bool_literal
	Before      string `json:"before"`
	After       string `json:"after"`
	Promise     string `json:"promise,omitempty"` // ensures/preserves/nopanic clauses on Func
	StartOffset int    `json:"-"`
	EndOffset   int    `json:"-"`
	Source      []byte `json:"-"`
}

// MutantOutcome records the verification result for one Mutant.
type MutantOutcome struct {
	Mutant
	Status string `json:"status"`           // KILLED, SURVIVED, REFUSED, TIMEOUT
	Reason string `json:"reason,omitempty"` // first verifier error or refusal line
}

// MutateReport summarizes a full -mutate run.
type MutateReport struct {
	Target     string          `json:"target"`
	Spec       string          `json:"spec,omitempty"`
	Total      int             `json:"total"`
	Evaluated  int             `json:"evaluated"`
	Killed     int             `json:"killed"`
	Survived   int             `json:"survived"`
	Refused    int             `json:"refused"`
	TimedOut   int             `json:"timed_out"`
	KillRate   float64         `json:"kill_rate"` // percentage 0..100 over Evaluated
	Outcomes   []MutantOutcome `json:"outcomes"`
}

type mutateOptions struct {
	Limit      int
	DryRun     bool
	Only       map[string]bool
	OnlyFiles  map[string]bool
	OutputJSON bool
	ReportMD   string
	StrictAI   bool
	Vacuity    bool
	Z3Dir      string
}

// generateMutants parses a Gno/Go source file and produces deterministic,
// line-preserving single-site security mutants inside function bodies.
func generateMutants(filename string, src []byte) ([]Mutant, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}

	srcLines := strings.Split(string(src), "\n")
	var curPromise string
	var mutants []Mutant
	seen := map[string]bool{}
	add := func(fn string, startOff, endOff int, kind, before, after, replacement string) {
		if startOff < 0 || endOff > len(src) || startOff >= endOff {
			return
		}
		key := fmt.Sprintf("%d:%d:%s", startOff, endOff, replacement)
		if seen[key] {
			return
		}
		seen[key] = true
		// Preserve exact newline count so every line number below the edit
		// stays identical to the original source file.
		origText := string(src[startOff:endOff])
		origNewlines := strings.Count(origText, "\n")
		repNewlines := strings.Count(replacement, "\n")
		if origNewlines > repNewlines {
			replacement += strings.Repeat("\n", origNewlines-repNewlines)
		}
		buf := make([]byte, 0, len(src)-len(origText)+len(replacement))
		buf = append(buf, src[:startOff]...)
		buf = append(buf, replacement...)
		buf = append(buf, src[endOff:]...)

		line := fset.Position(fset.File(file.Pos()).Pos(startOff)).Line
		id := fmt.Sprintf("M%03d", len(mutants)+1)
		mutants = append(mutants, Mutant{
			ID:          id,
			File:        filepath.Base(filename),
			Func:        fn,
			Line:        line,
			Kind:        kind,
			Before:      oneLineSummary(before),
			After:       oneLineSummary(after),
			Promise:     curPromise,
			StartOffset: startOff,
			EndOffset:   endOff,
			Source:      buf,
		})
	}

	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		fnName := fd.Name.Name
		if fd.Recv != nil && len(fd.Recv.List) > 0 {
			fnName = recvTypeName(fd.Recv.List[0].Type) + "." + fnName
		}
		curPromise = funcPromiseSummary(srcLines, fset.Position(fd.Pos()).Line)

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			switch x := n.(type) {
			case *ast.BinaryExpr:
				opPos := fset.Position(x.OpPos).Offset
				opStr := x.Op.String()
				opEnd := opPos + len(opStr)
				switch x.Op {
				case token.LSS:
					add(fnName, opPos, opEnd, "rel_boundary", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "<="), "<=")
				case token.LEQ:
					add(fnName, opPos, opEnd, "rel_boundary", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "<"), "<")
				case token.GTR:
					add(fnName, opPos, opEnd, "rel_boundary", nodeSnippet(fset, src, x), replaceOp(fset, src, x, ">="), ">=")
				case token.GEQ:
					add(fnName, opPos, opEnd, "rel_boundary", nodeSnippet(fset, src, x), replaceOp(fset, src, x, ">"), ">")
				case token.EQL:
					add(fnName, opPos, opEnd, "rel_boundary", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "!="), "!=")
				case token.NEQ:
					add(fnName, opPos, opEnd, "rel_boundary", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "=="), "==")
				case token.ADD:
					if !hasStringLit(x.X) && !hasStringLit(x.Y) {
						add(fnName, opPos, opEnd, "arith_op", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "-"), "-")
					}
				case token.SUB:
					add(fnName, opPos, opEnd, "arith_op", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "+"), "+")
				case token.MUL:
					add(fnName, opPos, opEnd, "arith_op", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "+"), "+")
				case token.LAND:
					add(fnName, opPos, opEnd, "cond_polarity", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "||"), "||")
				case token.LOR:
					add(fnName, opPos, opEnd, "cond_polarity", nodeSnippet(fset, src, x), replaceOp(fset, src, x, "&&"), "&&")
				}

			case *ast.IfStmt:
				// Guard deletion: `if cond { panic(...) }` or `if cond { return ... }` with no else branch.
				if x.Init == nil && x.Else == nil && isGuardBody(x.Body) {
					sOff := fset.Position(x.Pos()).Offset
					eOff := fset.Position(x.End()).Offset
					add(fnName, sOff, eOff, "drop_guard", nodeSnippet(fset, src, x), "(deleted guard)", "/* mutated: guard dropped */")
				}

			case *ast.AssignStmt:
				// Flip += <-> -= and drop non-defining assignments (not :=, which would
				// introduce unused-variable compile errors).
				if x.Tok == token.ADD_ASSIGN || x.Tok == token.SUB_ASSIGN {
					if x.Tok == token.ADD_ASSIGN && len(x.Rhs) == 1 && hasStringLit(x.Rhs[0]) {
						// String concatenation (`s += "..."`) cannot be mutated to `-=`.
					} else {
						opPos := fset.Position(x.TokPos).Offset
						opStr := x.Tok.String()
						flipped := "-="
						if x.Tok == token.SUB_ASSIGN {
							flipped = "+="
						}
						add(fnName, opPos, opPos+len(opStr), "arith_op", nodeSnippet(fset, src, x), strings.Replace(nodeSnippet(fset, src, x), opStr, flipped, 1), flipped)
					}
				}
				if x.Tok == token.ASSIGN || x.Tok == token.ADD_ASSIGN || x.Tok == token.SUB_ASSIGN {
					if !isBlankAssign(x) {
						sOff := fset.Position(x.Pos()).Offset
						eOff := fset.Position(x.End()).Offset
						add(fnName, sOff, eOff, "drop_assign", nodeSnippet(fset, src, x), "(deleted update)", "/* mutated: assignment dropped */")
					}
				}

			case *ast.ReturnStmt:
				for _, r := range x.Results {
					if id, ok := r.(*ast.Ident); ok && (id.Name == "true" || id.Name == "false") {
						sOff := fset.Position(id.Pos()).Offset
						eOff := sOff + len(id.Name)
						flipped := "false"
						if id.Name == "false" {
							flipped = "true"
						}
						add(fnName, sOff, eOff, "bool_literal", nodeSnippet(fset, src, x), strings.Replace(nodeSnippet(fset, src, x), id.Name, flipped, 1), flipped)
					}
				}

			case *ast.IncDecStmt:
				opPos := fset.Position(x.TokPos).Offset
				opStr := x.Tok.String()
				flipped := "--"
				if x.Tok == token.DEC {
					flipped = "++"
				}
				add(fnName, opPos, opPos+len(opStr), "arith_op", nodeSnippet(fset, src, x), strings.Replace(nodeSnippet(fset, src, x), opStr, flipped, 1), flipped)
			}
			return true
		})
	}
	return mutants, nil
}

func recvTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	default:
		return ""
	}
}

func isStringLit(e ast.Expr) bool {
	b, ok := e.(*ast.BasicLit)
	return ok && b.Kind == token.STRING
}

func hasStringLit(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING {
			found = true
			return false
		}
		return true
	})
	return found
}

func isBlankAssign(a *ast.AssignStmt) bool {
	for _, lhs := range a.Lhs {
		if id, ok := lhs.(*ast.Ident); !ok || id.Name != "_" {
			return false
		}
	}
	return true
}

func isGuardBody(body *ast.BlockStmt) bool {
	if body == nil || len(body.List) == 0 || len(body.List) > 2 {
		return false
	}
	last := body.List[len(body.List)-1]
	switch s := last.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" {
				return true
			}
		}
	}
	return false
}

func nodeSnippet(fset *token.FileSet, src []byte, n ast.Node) string {
	s := fset.Position(n.Pos()).Offset
	e := fset.Position(n.End()).Offset
	if s < 0 || e > len(src) || s >= e {
		return ""
	}
	return string(src[s:e])
}

func replaceOp(fset *token.FileSet, src []byte, x *ast.BinaryExpr, newOp string) string {
	s := fset.Position(x.Pos()).Offset
	e := fset.Position(x.End()).Offset
	opS := fset.Position(x.OpPos).Offset
	opE := opS + len(x.Op.String())
	if s < 0 || e > len(src) || opS < s || opE > e {
		return newOp
	}
	return string(src[s:opS]) + newOp + string(src[opE:e])
}

func oneLineSummary(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 64 {
		return s[:61] + "..."
	}
	return s
}

// funcPromiseSummary joins the ensures/preserves/nopanic clauses directly
// above line (1-based) so surviving mutants are reported next to the promise
// that failed to catch them.
func funcPromiseSummary(lines []string, line int) string {
	var parts []string
	for _, c := range ogenBlock(lines, line) {
		if strings.HasPrefix(c, "ensures ") || strings.HasPrefix(c, "preserves ") ||
			c == "nopanic" || strings.HasPrefix(c, "nopanic ") {
			parts = append(parts, strings.Join(strings.Fields(c), " "))
		}
	}
	if len(parts) == 0 {
		return "(no ensures/nopanic promise)"
	}
	return strings.Join(parts, "; ")
}

// collectMutateSources resolves target (either a single .gno file or a package
// directory) into its package directory, sorted non-test .gno files for
// translation, and the subset of files to generate mutants from.
func collectMutateSources(target string, onlyFiles map[string]bool) (srcDir string, pkgFiles, mutateFiles []string, err error) {
	info, err := os.Stat(target)
	if err != nil {
		return "", nil, nil, fmt.Errorf("stat %s: %w", target, err)
	}
	isDir := info.IsDir()
	if isDir {
		srcDir = target
	} else {
		srcDir = filepath.Dir(target)
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return "", nil, nil, fmt.Errorf("readdir %s: %w", srcDir, err)
	}
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(name, ".gno") ||
			strings.HasSuffix(name, "_test.gno") ||
			strings.HasSuffix(name, "_filetest.gno") ||
			strings.HasSuffix(name, ".spec.gno") {
			continue
		}
		pkgFiles = append(pkgFiles, name)
	}
	sort.Strings(pkgFiles)
	if len(pkgFiles) == 0 {
		return "", nil, nil, fmt.Errorf("no non-test .gno files in %s", srcDir)
	}
	if !isDir {
		mutateFiles = []string{filepath.Base(target)}
		return srcDir, pkgFiles, mutateFiles, nil
	}
	for _, name := range pkgFiles {
		if len(onlyFiles) > 0 && !onlyFiles[name] {
			continue
		}
		mutateFiles = append(mutateFiles, name)
	}
	return srcDir, pkgFiles, mutateFiles, nil
}

// runMutate verifies the baseline file or package directory, then tests
// generated single-site source mutants one at a time against the Viper backend
// to measure how effectively the specification catches real code bugs.
func runMutate(target string, opts mutateOptions, out io.Writer) int {
	srcDir, pkgFiles, mutateFiles, err := collectMutateSources(target, opts.OnlyFiles)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mutate: %v\n", err)
		return 1
	}

	origBytes := make(map[string][]byte, len(pkgFiles))
	for _, name := range pkgFiles {
		data, rerr := os.ReadFile(filepath.Join(srcDir, name))
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "mutate: read %s: %v\n", name, rerr)
			return 1
		}
		origBytes[name] = data
	}

	var mutants []Mutant
	for _, name := range mutateFiles {
		fileMuts, merr := generateMutants(filepath.Join(srcDir, name), origBytes[name])
		if merr != nil {
			fmt.Fprintf(os.Stderr, "mutate: %v\n", merr)
			return 1
		}
		mutants = append(mutants, fileMuts...)
	}
	// Renumber globally across multi-file packages cleanly.
	for i := range mutants {
		mutants[i].ID = fmt.Sprintf("M%03d", i+1)
	}

	if len(opts.Only) > 0 {
		var filtered []Mutant
		for _, m := range mutants {
			if opts.Only[m.Func] || opts.Only[strings.ReplaceAll(m.Func, ".", "_")] {
				filtered = append(filtered, m)
			}
		}
		mutants = filtered
	}
	if opts.Limit > 0 && len(mutants) > opts.Limit {
		mutants = mutants[:opts.Limit]
	}

	if opts.DryRun {
		if opts.OutputJSON {
			rep := MutateReport{
				Target: target,
				Spec:   sidecarSpecFlag,
				Total:  len(mutants),
			}
			for _, m := range mutants {
				rep.Outcomes = append(rep.Outcomes, MutantOutcome{Mutant: m, Status: "DRY_RUN"})
			}
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			_ = enc.Encode(rep)
			return 0
		}
		fmt.Fprintf(out, "Dry run: %d mutants generated for %s (%d file(s))\n", len(mutants), target, len(mutateFiles))
		for _, m := range mutants {
			fmt.Fprintf(out, "  %-4s  %s:%-4d  %-18s  [%-13s]  %s  ->  %s\n",
				m.ID, m.File, m.Line, m.Func, m.Kind, m.Before, m.After)
		}
		return 0
	}

	// Copy the target package directory (all .gno files + gnomod.toml) into an
	// isolated temp directory so the original files on disk are never touched
	// and go/types sees sibling declarations even in single-file mode.
	workDir, err := os.MkdirTemp("", "gnoprove-mutate-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mutate: tempdir: %v\n", err)
		return 1
	}
	defer os.RemoveAll(workDir)

	workPaths := make([]string, 0, len(pkgFiles))
	for _, name := range pkgFiles {
		wp := filepath.Join(workDir, name)
		if werr := os.WriteFile(wp, origBytes[name], 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "mutate: write copy %s: %v\n", name, werr)
			return 1
		}
		workPaths = append(workPaths, wp)
	}
	// When target is a single file, translate only that file (matching -verify file.gno)
	// while keeping sibling files on disk for go/types. When target is a directory,
	// translate the whole package.
	translatePaths := workPaths
	if fi, serr := os.Stat(target); serr == nil && !fi.IsDir() {
		translatePaths = []string{filepath.Join(workDir, filepath.Base(target))}
	}
	if gnomod, err := os.ReadFile(filepath.Join(srcDir, "gnomod.toml")); err == nil {
		_ = os.WriteFile(filepath.Join(workDir, "gnomod.toml"), gnomod, 0o644)
	}
	// Preserve third-party repo domain roots when verifying the copied package in workDir.
	if drs := detectDomainRoots(srcDir); len(drs) > 0 {
		origGP, hadGP := os.LookupEnv("GNOPATH")
		var extra []string
		for _, dr := range drs {
			extra = append(extra, dr.dir)
		}
		if origGP != "" {
			extra = append(extra, origGP)
		}
		_ = os.Setenv("GNOPATH", strings.Join(extra, string(filepath.ListSeparator)))
		defer func() {
			if hadGP {
				_ = os.Setenv("GNOPATH", origGP)
			} else {
				_ = os.Unsetenv("GNOPATH")
			}
		}()
	}

	// Step 1: verify full baseline package first (must pass before running mutants).
	if !opts.OutputJSON {
		fmt.Fprintf(out, "Mutation testing: %s (%d file(s), %d mutants)\n", target, len(translatePaths), len(mutants))
		fmt.Fprintf(out, "  Checking baseline... ")
	}
	baseStatus, baseReason := verifyMutantPackage(translatePaths, workDir, "", opts)
	if baseStatus != "VERIFIED" {
		if !opts.OutputJSON {
			fmt.Fprintf(out, "FAILED (%s: %s)\n", baseStatus, baseReason)
		} else {
			fmt.Fprintf(os.Stderr, "mutate: baseline failed (%s): %s\n", baseStatus, baseReason)
		}
		return 1
	}
	if !opts.OutputJSON {
		fmt.Fprintf(out, "BASELINE PASS\n")
	}

	// Step 2: run each mutant sequentially (one prover at a time), focusing
	// Viper verification on the mutated function (plus closures/fits) for speed.
	rep := MutateReport{
		Target: target,
		Spec:   sidecarSpecFlag,
		Total:  len(mutants),
	}
	for i, m := range mutants {
		targetPath := filepath.Join(workDir, m.File)
		if werr := os.WriteFile(targetPath, m.Source, 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "mutate: write %s: %v\n", m.ID, werr)
			return 1
		}
		st, reason := verifyMutantPackage(translatePaths, workDir, m.Func, opts)
		// Restore original file before next mutant.
		if werr := os.WriteFile(targetPath, origBytes[m.File], 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "mutate: restore %s: %v\n", m.File, werr)
			return 1
		}
		var outStatus string
		switch st {
		case "VERIFIED":
			outStatus = "SURVIVED"
			rep.Survived++
			rep.Evaluated++
		case "FAILED":
			outStatus = "KILLED"
			rep.Killed++
			rep.Evaluated++
		case "TIMEOUT":
			outStatus = "TIMEOUT"
			rep.TimedOut++
		default:
			outStatus = "REFUSED"
			rep.Refused++
		}
		rep.Outcomes = append(rep.Outcomes, MutantOutcome{
			Mutant: m,
			Status: outStatus,
			Reason: reason,
		})
		if !opts.OutputJSON {
			fmt.Fprintf(out, "  [%d/%d] %-4s  %-8s  %s:%-4d  %-16s  [%-13s]  %s -> %s\n",
				i+1, len(mutants), m.ID, outStatus, m.File, m.Line, m.Func, m.Kind, m.Before, m.After)
		}
	}

	if rep.Evaluated > 0 {
		rep.KillRate = float64(rep.Killed) * 100.0 / float64(rep.Evaluated)
	}

	if opts.ReportMD != "" {
		if werr := os.WriteFile(opts.ReportMD, []byte(formatMutateMarkdown(rep)), 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "mutate: write report-md: %v\n", werr)
			return 1
		}
	}

	if opts.OutputJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return 0
	}

	fmt.Fprintf(out, "\nSummary for %s:\n", target)
	fmt.Fprintf(out, "  Mutants:   %d total — %d killed, %d survived, %d refused, %d timed out\n",
		rep.Total, rep.Killed, rep.Survived, rep.Refused, rep.TimedOut)
	if rep.Evaluated > 0 {
		fmt.Fprintf(out, "  Kill rate: %.1f%% (%d / %d evaluated)\n", rep.KillRate, rep.Killed, rep.Evaluated)
	} else {
		fmt.Fprintf(out, "  Kill rate: N/A (0 evaluated mutants)\n")
	}
	if rep.Survived > 0 {
		fmt.Fprintf(out, "\nSurviving mutants (spec did not catch these changes):\n")
		for _, o := range rep.Outcomes {
			if o.Status == "SURVIVED" {
				if o.Promise != "" {
					fmt.Fprintf(out, "  %s  %s:%d  in %s  [%s]  %s  ->  %s  | promise: %s\n",
						o.ID, o.File, o.Line, o.Func, o.Kind, o.Before, o.After, o.Promise)
				} else {
					fmt.Fprintf(out, "  %s  %s:%d  in %s  [%s]  %s  ->  %s\n",
						o.ID, o.File, o.Line, o.Func, o.Kind, o.Before, o.After)
				}
			}
		}
	}
	return 0
}

// verifyMutantPackage translates and verifies a full package copy. When
// focusFunc is non-empty (and not "init"), non-target method bodies are
// stripped to blank lines (keeping their contracts as modular assumptions,
// while retaining lifted closures litN and fit_* checks) so multi-function
// packages evaluate mutants 5-10x faster with identical modular soundness.
func verifyMutantPackage(workPaths []string, workDir, focusFunc string, opts mutateOptions) (string, string) {
	vpr, tr, err := translatePackage(workPaths, false)
	if err != nil {
		return "REFUSED", oneLineSummary(err.Error())
	}
	if opts.StrictAI {
		if violations := checkStrictAI(workPaths, tr, false); len(violations) > 0 {
			return "REFUSED", oneLineSummary(violations[0].Message)
		}
	}
	if refs := tr.refusals(); len(refs) > 0 {
		return "REFUSED", oneLineSummary(refs[0])
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		return "REFUSED", oneLineSummary(faults[0])
	}

	checkVpr := vpr
	if focusFunc != "" && focusFunc != "init" {
		if filt := parseFuncFilter(focusFunc); len(filt) > 0 {
			if pruned, kept, _ := filterViperMethods(vpr, filt, true); len(kept) > 0 {
				checkVpr = pruned
			}
		}
	}

	vp := filepath.Join(workDir, "check.vpr")
	if err := os.WriteFile(vp, []byte(checkVpr), 0o644); err != nil {
		return "REFUSED", err.Error()
	}

	res := backendRun(vp, opts.Z3Dir)
	if res.timedOut {
		return "TIMEOUT", "verifier timed out"
	}
	if !backendVerified(res) {
		return "FAILED", firstVerifierError(res.text)
	}

	if opts.Vacuity {
		vacText, vacProbes := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
		if len(vacProbes) > 0 {
			vacPath := filepath.Join(workDir, "vac.vpr")
			if err := os.WriteFile(vacPath, []byte(vacText), 0o644); err == nil {
				vr := backendRun(vacPath, opts.Z3Dir)
				if vr.timedOut {
					return "TIMEOUT", "vacuity probe timed out"
				}
				if vacuous, _, _ := vacuityVerdict(vr.text, vacProbes, nil); len(vacuous) > 0 {
					return "FAILED", "vacuous contract: " + vacuous[0]
				}
			}
		}
	}

	return "VERIFIED", ""
}

func firstVerifierError(text string) string {
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "[0]") || strings.Contains(l, "might not hold") || strings.Contains(l, "might fail") {
			return oneLineSummary(l)
		}
	}
	return "verification failed"
}

func formatMutateMarkdown(rep MutateReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Mutation Testing Report — `%s`\n\n", rep.Target)
	if rep.Spec != "" {
		fmt.Fprintf(&b, "- **Spec:** `%s`\n", rep.Spec)
	}
	fmt.Fprintf(&b, "- **Kill Rate:** **%.1f%%** (`%d` killed / `%d` evaluated; `%d` survived, `%d` refused, `%d` timed out)\n\n",
		rep.KillRate, rep.Killed, rep.Evaluated, rep.Survived, rep.Refused, rep.TimedOut)

	// Per-function summary table for quick audit triage.
	type fnStat struct{ killed, eval int }
	byFn := map[string]*fnStat{}
	var fnOrder []string
	for _, o := range rep.Outcomes {
		st := byFn[o.Func]
		if st == nil {
			st = &fnStat{}
			byFn[o.Func] = st
			fnOrder = append(fnOrder, o.Func)
		}
		if o.Status == "KILLED" {
			st.killed++
			st.eval++
		} else if o.Status == "SURVIVED" {
			st.eval++
		}
	}
	if len(fnOrder) > 1 {
		b.WriteString("## Per-Function Kill Rate\n\n")
		b.WriteString("| Function | Killed | Evaluated | Kill Rate |\n")
		b.WriteString("| --- | ---: | ---: | ---: |\n")
		for _, fn := range fnOrder {
			st := byFn[fn]
			rate := "N/A"
			if st.eval > 0 {
				rate = fmt.Sprintf("%.1f%%", float64(st.killed)*100.0/float64(st.eval))
			}
			fmt.Fprintf(&b, "| `%s` | %d | %d | %s |\n", fn, st.killed, st.eval, rate)
		}
		b.WriteString("\n## Mutant Details\n\n")
	}

	b.WriteString("| ID | Status | Location | Function | Kind | Change | Promise |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, o := range rep.Outcomes {
		loc := fmt.Sprintf("%d", o.Line)
		if o.File != "" {
			loc = fmt.Sprintf("`%s:%d`", o.File, o.Line)
		}
		prom := strings.ReplaceAll(o.Promise, "|", "\\|")
		fmt.Fprintf(&b, "| %s | **%s** | %s | `%s` | `%s` | `%s` → `%s` | `%s` |\n",
			o.ID, o.Status, loc, o.Func, o.Kind,
			strings.ReplaceAll(o.Before, "|", "\\|"),
			strings.ReplaceAll(o.After, "|", "\\|"),
			prom)
	}
	return b.String()
}
