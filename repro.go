package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"context"
	"os"
	"os/exec"
	"time"
	"path/filepath"
	"sort"
	"strings"
)

// reproCase is one concrete counterexample extracted from a failing Silicon
// assertion, ready to be rendered as a runnable Gno unit test.
type reproCase struct {
	Method       string
	GnoFunc      string
	Line         int
	Assertion    string
	CheckExpr    string // optional Gno-expressible contract assertion (e.g. "claimed <= totalGrant")
	NeedsResult  bool   // true when CheckExpr references `result` (single return value)
	IsCrossing   bool   // true when the target function takes a leading `realm` parameter
	Where        string
	Params       []reproBinding
	Globals      []reproBinding
	Receiver     *reproRecv
	IsPanic      bool
}

type reproBinding struct {
	Name  string
	Type  string
	Value string
}

type reproRecv struct {
	Name   string
	Type   string
	Fields []reproBinding
}

// extractReproCase converts a failing assertion line and its Silicon resolved
// counterexample model into a concrete Gno playback test case.
func extractReproCase(sc *cxScope, vpr, errLine string, after []string) (reproCase, bool) {
	if sc == nil {
		return reproCase{}, false
	}
	ranges := methodRanges(vpr)
	m := posRe.FindStringSubmatch(errLine)
	if m == nil {
		return reproCase{}, false
	}
	n := atoiOr(m[1])
	method := methodAt(ranges, n)
	if method == "" {
		return reproCase{}, false
	}
	model := parseModel(after)
	where := strings.TrimPrefix(strings.TrimSpace(sc.whereLine(method, model)), "where: ")
	if where == "" {
		return reproCase{}, false
	}

	fn := sc.funcs[method]
	if fn == nil {
		return reproCase{}, false
	}

	// Parse `where:` entries into a map for easy lookup.
	vals := map[string]string{}
	for _, part := range strings.Split(where, ", ") {
		if k, v, ok := strings.Cut(part, " = "); ok {
			vals[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}

	// Collect parameter names in declaration order.
	paramNames := make([]string, 0, len(fn.params))
	for p := range fn.params {
		paramNames = append(paramNames, p)
	}
	sort.Slice(paramNames, func(i, j int) bool { return fn.order[paramNames[i]] < fn.order[paramNames[j]] })

	rc := reproCase{
		Method:    method,
		GnoFunc:   method,
		Assertion: sc.assertionKey(errLine, ranges),
		Where:     where,
		IsPanic:   strings.Contains(errLine, "write check") || strings.Contains(errLine, "Division by zero") || strings.Contains(errLine, "panic"),
	}
	if checkExpr, needsRes := extractGnoCheckExpr(errLine, len(fn.rtypes) == 1); checkExpr != "" {
		rc.CheckExpr = checkExpr
		rc.NeedsResult = needsRes
	}
	if pos := sc.pos[method]; pos != "" {
		if _, lnStr, ok := strings.Cut(pos, ":"); ok {
			rc.Line = atoiOr(lnStr)
		}
	}

	// Detect receiver if method is Type_Method.
	isMethod := false
	recvName := ""
	if len(paramNames) > 0 {
		first := paramNames[0]
		typ := strings.TrimPrefix(fn.typ[first], "*")
		if fnShort, ok := strings.CutPrefix(method, dblUnderscore(typ)+"_"); ok && typ != "" {
			isMethod = true
			recvName = first
			rc.GnoFunc = fmt.Sprintf("(%s).%s", fn.typ[first], fnShort)
			recv := &reproRecv{Name: first, Type: fn.typ[first]}
			for k, v := range vals {
				// Prefer entry value old(r.f) if present, else r.f.
				if f, ok := strings.CutPrefix(k, "old("+first+"."); ok && strings.HasSuffix(f, ")") {
					fname := strings.TrimSuffix(f, ")")
					recv.Fields = append(recv.Fields, reproBinding{Name: fname, Value: v})
				}
			}
			for k, v := range vals {
				if f, ok := strings.CutPrefix(k, first+"."); ok {
					exists := false
					for _, ef := range recv.Fields {
						if ef.Name == f {
							exists = true
							break
						}
					}
					if !exists {
						recv.Fields = append(recv.Fields, reproBinding{Name: f, Value: v})
					}
				}
			}
			sort.Slice(recv.Fields, func(i, j int) bool { return recv.Fields[i].Name < recv.Fields[j].Name })
			rc.Receiver = recv
		}
	}

	unnamedIdx := 0
	for _, p := range paramNames {
		if isMethod && p == recvName {
			continue
		}
		ty := fn.typ[p]
		if ty == "realm" {
			rc.IsCrossing = true
			continue
		}
		// Prefer entry value old(p) when parameter was mutated in the body.
		val := vals["old("+p+")"]
		if val == "" {
			val = vals[p]
		}
		if val == "" {
			if slLen, ok := vals["len("+p+")"]; ok && strings.HasPrefix(ty, "[]") {
				val = fmt.Sprintf("make(%s, %s)", ty, slLen)
			} else {
				val = zeroGnoLiteral(ty)
			}
		} else {
			val = typedGnoLiteral(val, ty)
		}
		varName := p
		if varName == "_" || varName == "" {
			varName = fmt.Sprintf("arg%d", unnamedIdx)
			unnamedIdx++
		}
		rc.Params = append(rc.Params, reproBinding{Name: varName, Type: ty, Value: val})
	}

	// Collect package globals (prefer old(g) as entry state).
	gnames := make([]string, 0, len(sc.globals))
	for g := range sc.globals {
		gnames = append(gnames, g)
	}
	sort.Slice(gnames, func(i, j int) bool { return sc.globals[gnames[i]] < sc.globals[gnames[j]] })
	for _, g := range gnames {
		val := vals["old("+g+")"]
		if val == "" {
			val = vals[g]
		}
		if val != "" {
			rc.Globals = append(rc.Globals, reproBinding{Name: g, Value: val})
		}
	}

	return rc, true
}

func zeroGnoLiteral(ty string) string {
	switch {
	case ty == "bool":
		return "false"
	case ty == "string":
		return `""`
	case ty == "address":
		return `address("")`
	case ty == "int" || ty == "int8" || ty == "int16" || ty == "int32" || ty == "int64" ||
		ty == "uint" || ty == "uint8" || ty == "uint16" || ty == "uint32" || ty == "uint64" ||
		ty == "byte" || ty == "rune" || ty == "float32" || ty == "float64":
		return "0"
	case strings.HasPrefix(ty, "*"), strings.HasPrefix(ty, "[]"), strings.HasPrefix(ty, "map"),
		ty == "interface", ty == "any", ty == "error", strings.HasPrefix(ty, "func"):
		return "nil"
	case ty == "" || ty == "?":
		return "0"
	default:
		return ty + "{}"
	}
}

func typedGnoLiteral(val, ty string) string {
	switch ty {
	case "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune":
		return fmt.Sprintf("%s(%s)", ty, val)
	case "address":
		if strings.HasPrefix(val, `"`) {
			return fmt.Sprintf("address(%s)", val)
		}
		return fmt.Sprintf("address(%q)", val)
	default:
		return val
	}
}

// renderReproTest formats one or more counterexample cases as a runnable
// `*_repro_test.gno` file in the same package as the verified source.
func renderReproTest(pkgName string, cases []reproCase) string {
	if pkgName == "" {
		pkgName = "main"
	}
	var b strings.Builder
	b.WriteString("// Code generated by gnoprove -repro from counterexample models.\n")
	b.WriteString("// Run with `gno test .` to execute concrete counterexamples on the GnoVM.\n\n")
	fmt.Fprintf(&b, "package %s\n\n", pkgName)
	b.WriteString("import \"testing\"\n\n")

	for i, c := range cases {
		testName := fmt.Sprintf("TestRepro_%s", sanitizeIdent(c.Method))
		if c.Line > 0 {
			testName = fmt.Sprintf("%s_L%d", testName, c.Line)
		}
		if i > 0 {
			testName = fmt.Sprintf("%s_%d", testName, i+1)
		}
		fmt.Fprintf(&b, "// Failing assertion: %s\n", c.Assertion)
		fmt.Fprintf(&b, "// Counterexample: %s\n", c.Where)
		if c.IsCrossing {
			fmt.Fprintf(&b, "func %s(cur realm, t *testing.T) {\n", testName)
		} else {
			fmt.Fprintf(&b, "func %s(t *testing.T) {\n", testName)
		}
		for _, g := range c.Globals {
			fmt.Fprintf(&b, "\t%s = %s\n", g.Name, g.Value)
		}
		callPrefix := c.Method
		if c.Receiver != nil {
			baseType := strings.TrimPrefix(c.Receiver.Type, "*")
			amp := ""
			if strings.HasPrefix(c.Receiver.Type, "*") {
				amp = "&"
			}
			var flds []string
			for _, f := range c.Receiver.Fields {
				flds = append(flds, fmt.Sprintf("%s: %s", f.Name, f.Value))
			}
			fmt.Fprintf(&b, "\t%s := %s%s{%s}\n", c.Receiver.Name, amp, baseType, strings.Join(flds, ", "))
			if fnShort, ok := strings.CutPrefix(c.Method, dblUnderscore(baseType)+"_"); ok {
				callPrefix = c.Receiver.Name + "." + fnShort
			}
		}
		var args []string
		if c.IsCrossing {
			args = append(args, "cross(cur)")
		}
		for _, p := range c.Params {
			fmt.Fprintf(&b, "\t%s := %s\n", p.Name, p.Value)
			args = append(args, p.Name)
		}
		fmt.Fprintf(&b, "\t// Invoke with counterexample inputs (check postcondition / panic behavior):\n")
		if c.CheckExpr != "" {
			if c.NeedsResult {
				fmt.Fprintf(&b, "\tresult := %s(%s)\n", callPrefix, strings.Join(args, ", "))
			} else {
				fmt.Fprintf(&b, "\t%s(%s)\n", callPrefix, strings.Join(args, ", "))
			}
			fmt.Fprintf(&b, "\tif !(%s) {\n", c.CheckExpr)
			fmt.Fprintf(&b, "\t\tt.Fatalf(\"counterexample broke contract: %s\")\n", strings.ReplaceAll(c.CheckExpr, `"`, `\"`))
			fmt.Fprintf(&b, "\t}\n")
		} else {
			fmt.Fprintf(&b, "\t%s(%s)\n", callPrefix, strings.Join(args, ", "))
		}
		b.WriteString("}\n\n")
	}
	return b.String()
}

func sanitizeIdent(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "Fn"
	}
	return b.String()
}

// writeReproFile parses the package name from paths[0] and writes the
// generated `*_repro_test.gno` file beside the input. Returns the written path.
func writeReproFile(input string, paths []string, cases []reproCase) (string, error) {
	if len(cases) == 0 {
		return "", nil
	}
	pkgName := "main"
	if len(paths) > 0 {
		fset := token.NewFileSet()
		if f, err := parser.ParseFile(fset, paths[0], nil, parser.PackageClauseOnly); err == nil && f.Name != nil {
			pkgName = f.Name.Name
		}
	}
	base := strings.TrimSuffix(input, filepath.Ext(input))
	if info, err := os.Stat(input); err == nil && info.IsDir() {
		base = filepath.Join(input, filepath.Base(input))
	}
	outPath := base + "_repro_test.gno"
	text := renderReproTest(pkgName, cases)
	// Verify the generated file parses cleanly as valid Go/Gno syntax.
	fset := token.NewFileSet()
	if _, err := parser.ParseFile(fset, outPath, text, parser.ParseComments); err != nil {
		return "", fmt.Errorf("internal: generated repro test did not parse: %w", err)
	}
	if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

// findGnoBinary locates the `gno` CLI binary from an explicit flag, GNOBIN,
// local ./bin/gno, or PATH.
func findGnoBinary(explicit string) string {
	candidates := []string{explicit, os.Getenv("GNOBIN"), filepath.Join("bin", "gno")}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	if p, err := exec.LookPath("gno"); err == nil {
		return p
	}
	return ""
}

// runReproOnGnoVM executes the generated `*_repro_test.gno` inside an isolated
// temp package directory on the GnoVM to classify whether the counterexample
// reproduces a runtime failure (`confirmed_bug`), runs without panicking
// (`executed_no_panic`), fails to compile (`compile_error`), or cannot run
// because no `gno` binary is available (`unavailable`).
func runReproOnGnoVM(gnoBin string, paths []string, reproPath string) (status, output string) {
	bin := findGnoBinary(gnoBin)
	if bin == "" {
		return "unavailable", "gno binary not found (set -gno, GNOBIN, or install gno on PATH)"
	}
	tmpDir, err := os.MkdirTemp("", "gnoprove-repro-*")
	if err != nil {
		return "unavailable", err.Error()
	}
	defer os.RemoveAll(tmpDir)

	pkgName := "repro"
	isRealm := false
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return "compile_error", err.Error()
		}
		if strings.Contains(string(data), " realm") {
			isRealm = true
		}
		if pkgName == "repro" {
			fset := token.NewFileSet()
			if f, err := parser.ParseFile(fset, p, data, parser.PackageClauseOnly); err == nil && f.Name != nil {
				pkgName = f.Name.Name
			}
		}
		if err := os.WriteFile(filepath.Join(tmpDir, filepath.Base(p)), data, 0o644); err != nil {
			return "compile_error", err.Error()
		}
	}
	reproData, err := os.ReadFile(reproPath)
	if err != nil {
		return "compile_error", err.Error()
	}
	if err := os.WriteFile(filepath.Join(tmpDir, filepath.Base(reproPath)), reproData, 0o644); err != nil {
		return "compile_error", err.Error()
	}
	modKind := "p"
	if isRealm {
		modKind = "r"
	}
	gnomod := fmt.Sprintf("module = \"gno.land/%s/gnoprove/%s\"\ngno = \"0.9\"\n", modKind, pkgName)
	if err := os.WriteFile(filepath.Join(tmpDir, "gnomod.toml"), []byte(gnomod), 0o644); err != nil {
		return "compile_error", err.Error()
	}

	args := []string{"test", "-v"}
	if root := os.Getenv("GNOROOT"); root != "" {
		args = append(args, "-root-dir", root)
	}
	args = append(args, ".")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if len(text) > 800 {
		text = text[:800] + "..."
	}
	if err == nil {
		return "executed_no_panic", text
	}
	low := strings.ToLower(text)
	if strings.Contains(low, "--- fail:") || strings.Contains(low, "panic:") || strings.Contains(low, "runtime error:") {
		return "confirmed_bug", text
	}
	return "compile_error", text
}

// extractGnoCheckExpr extracts a standalone Gno boolean assertion from a
// Silicon failure line such as "Assertion globals().glob_claimed <= globals().glob_totalGrant might not hold."
// Returns ("", false) whenever the assertion uses Viper-only constructs (old,
// quantifiers, permissions, implications) or cannot be parsed as valid Go/Gno.
func extractGnoCheckExpr(errLine string, singleReturn bool) (expr string, needsResult bool) {
	// Only check postcondition / assertion failures, not precondition/panic/division failures.
	if !strings.Contains(errLine, "Postcondition") {
		return "", false
	}
	const prefix = "Assertion "
	const suffix = " might not hold."
	i := strings.Index(errLine, prefix)
	if i < 0 {
		return "", false
	}
	rest := errLine[i+len(prefix):]
	j := strings.Index(rest, suffix)
	if j < 0 {
		return "", false
	}
	raw := strings.TrimSpace(humanizeViper(rest[:j]))
	if raw == "" || raw == "false" || raw == "true" {
		return "", false
	}
	for _, bad := range []string{
		"old(", "forall ", "exists ", "acc(", "==>", "globals(", "::",
		"unfolding ", "Seq(", "Set(", "Map(", "null", "|", "perm(", "wildcard",
		"read(", "owns(", "reads(", "res1", "res2",
	} {
		if strings.Contains(raw, bad) {
			return "", false
		}
	}
	if strings.Contains(raw, "res0") {
		if !singleReturn {
			return "", false
		}
		raw = strings.ReplaceAll(raw, "res0", "result")
		needsResult = true
	}
	if strings.Contains(raw, "result") {
		if !singleReturn {
			return "", false
		}
		needsResult = true
	}
	// Require a comparison/boolean operator so we don't assert arbitrary values.
	if !strings.ContainsAny(raw, "<>=") && !strings.HasPrefix(raw, "!") {
		return "", false
	}
	if _, err := parser.ParseExpr(raw); err != nil {
		return "", false
	}
	return raw, needsResult
}
