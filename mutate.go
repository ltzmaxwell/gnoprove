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
	"strings"
)

// Mutant describes a single-site source mutation generated for spec-strength
// (mutation) testing, similar to Certora Gambit.
type Mutant struct {
	ID          string `json:"id"`
	Func        string `json:"func"`
	Line        int    `json:"line"`
	Kind        string `json:"kind"` // rel_boundary, arith_op, cond_polarity, drop_guard, drop_assign
	Before      string `json:"before"`
	After       string `json:"after"`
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
			Func:        fn,
			Line:        line,
			Kind:        kind,
			Before:      oneLineSummary(before),
			After:       oneLineSummary(after),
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
					if !isStringLit(x.X) && !isStringLit(x.Y) {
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
					opPos := fset.Position(x.TokPos).Offset
					opStr := x.Tok.String()
					flipped := "-="
					if x.Tok == token.SUB_ASSIGN {
						flipped = "+="
					}
					add(fnName, opPos, opPos+len(opStr), "arith_op", nodeSnippet(fset, src, x), strings.Replace(nodeSnippet(fset, src, x), opStr, flipped, 1), flipped)
				}
				if x.Tok == token.ASSIGN || x.Tok == token.ADD_ASSIGN || x.Tok == token.SUB_ASSIGN {
					if !isBlankAssign(x) {
						sOff := fset.Position(x.Pos()).Offset
						eOff := fset.Position(x.End()).Offset
						add(fnName, sOff, eOff, "drop_assign", nodeSnippet(fset, src, x), "(deleted update)", "/* mutated: assignment dropped */")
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

// runMutate verifies the baseline file, then tests generated single-site
// source mutants one at a time against the Viper backend to measure how
// effectively the specification catches real code bugs.
func runMutate(target string, opts mutateOptions, out io.Writer) int {
	src, err := os.ReadFile(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mutate: read %s: %v\n", target, err)
		return 1
	}

	mutants, err := generateMutants(target, src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mutate: %v\n", err)
		return 1
	}
	if len(opts.Only) > 0 {
		var filtered []Mutant
		for _, m := range mutants {
			if opts.Only[m.Func] {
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
		fmt.Fprintf(out, "Dry run: %d mutants generated for %s\n", len(mutants), target)
		for _, m := range mutants {
			fmt.Fprintf(out, "  %-4s  line %-4d  %-18s  [%-13s]  %s  ->  %s\n",
				m.ID, m.Line, m.Func, m.Kind, m.Before, m.After)
		}
		return 0
	}

	// Copy the target package directory into an isolated temp directory so the
	// original files on disk are never touched.
	workDir, err := os.MkdirTemp("", "gnoprove-mutate-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mutate: tempdir: %v\n", err)
		return 1
	}
	defer os.RemoveAll(workDir)

	srcDir := filepath.Dir(target)
	baseName := filepath.Base(target)
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mutate: readdir %s: %v\n", srcDir, err)
		return 1
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".gno") || strings.HasSuffix(ent.Name(), "_test.gno") || strings.HasSuffix(ent.Name(), ".spec.gno") {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(srcDir, ent.Name()))
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "mutate: read sibling %s: %v\n", ent.Name(), rerr)
			return 1
		}
		if werr := os.WriteFile(filepath.Join(workDir, ent.Name()), data, 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "mutate: write copy %s: %v\n", ent.Name(), werr)
			return 1
		}
	}
	workTarget := filepath.Join(workDir, baseName)

	// Step 1: verify baseline first (must pass before running mutants).
	if !opts.OutputJSON {
		fmt.Fprintf(out, "Mutation testing: %s (%d mutants)\n", target, len(mutants))
		fmt.Fprintf(out, "  Checking baseline... ")
	}
	baseStatus, baseReason := verifyMutantFile(workTarget, workDir, opts)
	if baseStatus != "VERIFIED" {
		if !opts.OutputJSON {
			fmt.Fprintf(out, "FAILED (%s: %s)\n", baseStatus, baseReason)
		} else {
			fmt.Fprintf(os.Stderr, "mutate: baseline failed (%s): %s\n", baseStatus, baseReason)
		}
		return 1
	}
	if !opts.OutputJSON {
		fmt.Fprintf(out, "VERIFIED\n")
	}

	// Step 2: run each mutant sequentially (one prover at a time).
	rep := MutateReport{
		Target: target,
		Spec:   sidecarSpecFlag,
		Total:  len(mutants),
	}
	for i, m := range mutants {
		if werr := os.WriteFile(workTarget, m.Source, 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "mutate: write %s: %v\n", m.ID, werr)
			return 1
		}
		st, reason := verifyMutantFile(workTarget, workDir, opts)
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
			fmt.Fprintf(out, "  [%d/%d] %-4s  %-8s  line %-4d  %-16s  [%-13s]  %s -> %s\n",
				i+1, len(mutants), m.ID, outStatus, m.Line, m.Func, m.Kind, m.Before, m.After)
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
				fmt.Fprintf(out, "  %s  %s:%d  in %s  [%s]  %s  ->  %s\n",
					o.ID, filepath.Base(target), o.Line, o.Func, o.Kind, o.Before, o.After)
			}
		}
	}
	return 0
}

// verifyMutantFile translates and verifies a single mutated copy of target.
// Returns ("VERIFIED"|"FAILED"|"REFUSED"|"TIMEOUT", shortReason).
func verifyMutantFile(workTarget, workDir string, opts mutateOptions) (string, string) {
	vpr, tr, err := translatePackage([]string{workTarget}, false)
	if err != nil {
		return "REFUSED", oneLineSummary(err.Error())
	}
	if opts.StrictAI {
		if violations := checkStrictAI([]string{workTarget}, tr, false); len(violations) > 0 {
			return "REFUSED", oneLineSummary(violations[0].Message)
		}
	}
	if refs := tr.refusals(); len(refs) > 0 {
		return "REFUSED", oneLineSummary(refs[0])
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		return "REFUSED", oneLineSummary(faults[0])
	}

	vp := filepath.Join(workDir, "check.vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		return "REFUSED", err.Error()
	}

	res := backendRun(vp, opts.Z3Dir)
	if res.timedOut {
		return "TIMEOUT", "verifier timed out"
	}
	if res.code != 0 || !strings.Contains(res.text, "finished verification successfully") {
		return "FAILED", firstVerifierError(res.text)
	}

	if opts.Vacuity {
		vacText, vacProbes := vacuityProbe(vpr, tr.pureEmitted())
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
	b.WriteString("| ID | Status | Line | Function | Kind | Change |\n")
	b.WriteString("| --- | --- | ---: | --- | --- | --- |\n")
	for _, o := range rep.Outcomes {
		fmt.Fprintf(&b, "| %s | **%s** | %d | `%s` | `%s` | `%s` → `%s` |\n",
			o.ID, o.Status, o.Line, o.Func, o.Kind,
			strings.ReplaceAll(o.Before, "|", "\\|"),
			strings.ReplaceAll(o.After, "|", "\\|"))
	}
	return b.String()
}
