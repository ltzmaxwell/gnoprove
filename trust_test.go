package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestTrustIntWidthBounds pins the integer-width trust boundary: default
// translation wraps sized arithmetic without overflow assertions, while
// -check-overflow emits bounds checks; parameters get width bounds while heap
// field reads do not assume width bounds unless specified.
func TestTrustIntWidthBounds(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "w.gno")
	src := `package w

type Box struct{ val int8 }

// @ requires reads(b.val)
// @ ensures  reads(b.val)
func Add(b *Box, x int8) int8 {
	return b.val + x
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	oldOverflow := checkOverflow
	defer func() { checkOverflow = oldOverflow }()

	checkOverflow = false
	vprWrap, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translate default: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	addIdx := strings.Index(vprWrap, "method Add(")
	if addIdx < 0 {
		t.Fatalf("missing method Add in emitted Viper")
	}
	addBodyWrap := vprWrap[addIdx:]
	if !strings.Contains(addBodyWrap, "wrapI8(") {
		t.Errorf("default mode should emit wrapI8 for int8 addition:\n%s", addBodyWrap)
	}
	if strings.Contains(addBodyWrap, "assert ") {
		t.Errorf("default mode should not emit overflow assert in Add:\n%s", addBodyWrap)
	}
	// Entry inhales inI8(x) for parameter x and guarded inI8(b.Box_val) for held pointee.
	if !strings.Contains(addBodyWrap, "inhale inI8(x)") {
		t.Errorf("expected parameter width inhale inI8(x):\n%s", addBodyWrap)
	}
	if !strings.Contains(addBodyWrap, "inhale perm(b.Box_val) > none ==> inI8(b.Box_val)") {
		t.Errorf("expected guarded field width inhale for held pointee b.Box_val:\n%s", addBodyWrap)
	}

	checkOverflow = true
	vprChk, tr2, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translate -check-overflow: %v", err)
	}
	if len(tr2.errs) > 0 {
		t.Fatalf("unexpected refusals under -check-overflow: %v", tr2.errs)
	}
	addIdx2 := strings.Index(vprChk, "method Add(")
	if addIdx2 < 0 {
		t.Fatalf("missing method Add under -check-overflow")
	}
	addBodyChk := vprChk[addIdx2:]
	if !strings.Contains(addBodyChk, "assert inI8(") && !strings.Contains(addBodyChk, "assert -128 <=") {
		t.Errorf("-check-overflow must assert int8 bounds in Add:\n%s", addBodyChk)
	}
}

// extractViperDomain returns the text inside `domain <name> { ... }`.
func extractViperDomain(vpr, name string) (string, bool) {
	hdr := "domain " + name + " {"
	idx := strings.Index(vpr, hdr)
	if idx < 0 {
		return "", false
	}
	rest := vpr[idx+len(hdr):]
	depth := 1
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return rest[:i], true
			}
		}
	}
	return "", false
}

// TestTrustFloatsUninterpreted pins that floats translate to uninterpreted
// domain Flt with zero axioms (no reflexivity on fEq, no arithmetic axioms) and
// that min/max on floats is refused by name.
func TestTrustFloatsUninterpreted(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "f.gno")
	src := `package f

func Calc(a, b float64) bool {
	c := float32(a + b)
	return c == c
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	dom, ok := extractViperDomain(vpr, "Flt")
	if !ok {
		t.Fatalf("expected domain Flt in emitted Viper")
	}
	// Only the exact [-2^53, 2^53] int->float64->int round-trip axiom is allowed;
	// arithmetic, ordering, rounding, and equality must remain axiom-free.
	axRe := regexp.MustCompile(`^\s*axiom\s+([A-Za-z0-9_]+)`)
	for _, line := range strings.Split(dom, "\n") {
		if m := axRe.FindStringSubmatch(line); m != nil && m[1] != "fltFromIntRoundTrip" {
			t.Errorf("domain Flt has unexpected axiom %q (only fltFromIntRoundTrip is allowed):\n%s", m[1], dom)
		}
	}
	for _, want := range []string{"fAdd(", "fRound32(", "fEq("} {
		if !strings.Contains(vpr, want) {
			t.Errorf("expected uninterpreted float helper %q in emitted Viper", want)
		}
	}

	minPath := filepath.Join(dir, "fmin.gno")
	minSrc := "package fmin\n\nfunc F(a, b float64) float64 { return min(a, b) }\n"
	if err := os.WriteFile(minPath, []byte(minSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, trMin, err := translatePackage([]string{minPath}, false)
	if err != nil {
		t.Fatalf("translate min: %v", err)
	}
	if len(trMin.errs) == 0 || !strings.Contains(strings.Join(trMin.errs, "\n"), "min and max of floats are unsupported") {
		t.Errorf("expected float min/max refusal, got %v", trMin.errs)
	}
}

// TestTrustBitsUninterpreted pins that bitwise operators translate to
// uninterpreted domain Bits functions with zero axioms.
func TestTrustBitsUninterpreted(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "b.gno")
	src := `package b

func Mix(a, b uint64) uint64 {
	return ((a & b) | (a ^ b) | (a &^ b) | ^a) << 1 >> 1
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	dom, ok := extractViperDomain(vpr, "Bits")
	if !ok {
		t.Fatalf("expected domain Bits in emitted Viper")
	}
	if strings.Contains(dom, "axiom ") {
		t.Errorf("domain Bits must remain axiom-free (uninterpreted), found axiom:\n%s", dom)
	}
	for _, want := range []string{"bAnd(", "bOr(", "bXor(", "bAndNot(", "bNot(", "bShl(", "bShr("} {
		if !strings.Contains(vpr, want) {
			t.Errorf("expected uninterpreted bit helper %q in emitted Viper", want)
		}
	}
}

// TestTrustGasAndPersistenceCaveat pins that every certificate records the
// explicit model caveats for gas, realms, and persistence.
func TestTrustGasAndPersistenceCaveat(t *testing.T) {
	wantCaveats := []string{
		"the generated Viper is a model of Gno; if the model is wrong the prover proves the wrong thing",
		"realms, gas and persistence are not modelled at all",
		"a proof is only as good as its specification",
	}
	for _, want := range wantCaveats {
		if !slices.Contains(modelCaveats, want) {
			t.Errorf("modelCaveats missing %q (have %v)", want, modelCaveats)
		}
	}
}

// TestTrustRecoverRefused pins that recover() is always refused by name.
func TestTrustRecoverRefused(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "rec.gno")
	src := `package rec

func Catch() {
	defer func() { _ = recover() }()
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	joined := strings.Join(tr.errs, "\n")
	if !strings.Contains(joined, "recover() is unsupported") {
		t.Errorf("expected recover() refusal, got %v", tr.errs)
	}
}

// TestP41TrustDocLinksExist enforces the Phase 4 exit gate:
//  1. docs/trust.md exists and covers every required trust boundary.
//  2. Every row in its trust boundary table names an output/certificate line
//     and links to at least one existing Go test.
//  3. Every markdown link in docs/trust.md resolves to an existing file (note:
//     SECURITY.md is checked once present or skipped only if not yet created;
//     every *_test.go link is always checked and parsed with go/parser to verify
//     the exact Test* function exists in that file).
func TestP41TrustDocLinksExist(t *testing.T) {
	raw, err := os.ReadFile("docs/trust.md")
	if err != nil {
		t.Fatalf("read docs/trust.md: %v", err)
	}
	doc := string(raw)

	// 1. Required trust boundaries from plans/2026-12-14-industry-grade.md (P4-1).
	requiredTopics := []string{
		"integer width",
		"floats",
		"bit operations",
		"gas",
		"storage",
		"whether a function finishes",
		"sibling files",
		"library contracts",
		"backend",
		"docker image",
	}
	lowerDoc := strings.ToLower(doc)
	for _, topic := range requiredTopics {
		if !strings.Contains(lowerDoc, topic) {
			t.Errorf("docs/trust.md missing required trust topic %q", topic)
		}
	}

	// 2. Parse every table row under "## Trust boundary summary".
	linkRe := regexp.MustCompile(`\[` + "`" + `(Test[A-Za-z0-9_]+)` + "`" + `\]\(([^)]+)\)`)
	anyLinkRe := regexp.MustCompile(`\[[^\]]+\]\(([^)#]+)(?:#[^)]*)?\)`)

	// Cache parsed top-level Test* functions per *_test.go file.
	fileTests := map[string]map[string]bool{}
	loadTests := func(relPath string) map[string]bool {
		if m, ok := fileTests[relPath]; ok {
			return m
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, relPath, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", relPath, err)
		}
		m := map[string]bool{}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				m[fn.Name.Name] = true
			}
		}
		fileTests[relPath] = m
		return m
	}

	rowsChecked := 0
	totalTestLinks := 0
	inTable := false
	for lineNo, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "## Trust boundary summary") {
			inTable = true
			continue
		}
		if inTable && strings.HasPrefix(line, "## ") {
			inTable = false
			continue
		}
		if !inTable || !strings.HasPrefix(line, "| ") {
			continue
		}
		// Skip header and separator rows.
		if strings.HasPrefix(line, "| Trust assumption ") || strings.HasPrefix(line, "| --- ") {
			continue
		}
		// Split on unescaped '|' (markdown tables escape literal pipes as '\|').
		trimmed := strings.Trim(line, "|")
		var cols []string
		var cur strings.Builder
		for i := 0; i < len(trimmed); i++ {
			if trimmed[i] == '\\' && i+1 < len(trimmed) && trimmed[i+1] == '|' {
				cur.WriteByte('|')
				i++
				continue
			}
			if trimmed[i] == '|' {
				cols = append(cols, cur.String())
				cur.Reset()
				continue
			}
			cur.WriteByte(trimmed[i])
		}
		cols = append(cols, cur.String())
		if len(cols) != 4 {
			t.Errorf("docs/trust.md:%d: expected 4 table columns, got %d: %s", lineNo+1, len(cols), line)
			continue
		}
		rowsChecked++
		topicCol := strings.TrimSpace(cols[0])
		outCol := strings.TrimSpace(cols[2])
		testCol := strings.TrimSpace(cols[3])
		if outCol == "" {
			t.Errorf("docs/trust.md:%d (%s): missing output/certificate line", lineNo+1, topicCol)
		}
		matches := linkRe.FindAllStringSubmatch(testCol, -1)
		if len(matches) == 0 {
			t.Errorf("docs/trust.md:%d (%s): row has no [`Test...`](../..._test.go) link", lineNo+1, topicCol)
			continue
		}
		for _, m := range matches {
			totalTestLinks++
			fnName, target := m[1], m[2]
			resolved := filepath.Clean(filepath.Join("docs", target))
			if _, err := os.Stat(resolved); err != nil {
				t.Errorf("docs/trust.md:%d (%s): linked test file %q -> %q does not exist: %v", lineNo+1, topicCol, target, resolved, err)
				continue
			}
			funcs := loadTests(resolved)
			if !funcs[fnName] {
				t.Errorf("docs/trust.md:%d (%s): test function %s not found in %s", lineNo+1, topicCol, fnName, resolved)
			}
		}
	}
	if rowsChecked < 10 {
		t.Errorf("expected at least 10 trust boundary rows in docs/trust.md, got %d", rowsChecked)
	}
	if totalTestLinks < 10 {
		t.Errorf("expected at least 10 verified test links in docs/trust.md, got %d", totalTestLinks)
	}

	// 3. Check every markdown file link in docs/trust.md (ignoring external http links).
	for _, m := range anyLinkRe.FindAllStringSubmatch(doc, -1) {
		target := m[1]
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
			continue
		}
		resolved := filepath.Clean(filepath.Join("docs", target))
		if _, err := os.Stat(resolved); err != nil {
			t.Errorf("docs/trust.md: broken relative link %q -> %q: %v", target, resolved, err)
		}
	}
}

// TestP42SecurityPolicyPresent pins that SECURITY.md exists and documents how
// wrong proofs are reported, disclosed via advisory + version bump, and which
// earlier certificates become void (P4-2).
func TestP42SecurityPolicyPresent(t *testing.T) {
	raw, err := os.ReadFile("SECURITY.md")
	if err != nil {
		t.Fatalf("read SECURITY.md: %v", err)
	}
	doc := string(raw)
	lower := strings.ToLower(doc)
	for _, required := range []string{
		"wrong proof",
		"security advisory",
		"version bump",
		"void",
		"-recheck",
		"prover.commit",
		"backend.image",
		"docs/trust.md",
	} {
		if !strings.Contains(lower, required) {
			t.Errorf("SECURITY.md missing required section/term %q", required)
		}
	}
	anyLinkRe := regexp.MustCompile(`\[[^\]]+\]\(([^)#]+)(?:#[^)]*)?\)`)
	for _, m := range anyLinkRe.FindAllStringSubmatch(doc, -1) {
		target := m[1]
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
			continue
		}
		resolved := filepath.Clean(target)
		if _, err := os.Stat(resolved); err != nil {
			t.Errorf("SECURITY.md: broken relative link %q: %v", target, err)
		}
	}
}

// TestReentrancyExpandsLetInHeldTerms pins that heldTerms unwraps `(let qN ==
// (expr) in ...)` before extracting quantified permissions so re-entry havocs
// never emit unbound `qN` binders (the ValidateNymFormat / GovDAO CI fault).
func TestReentrancyExpandsLetInHeldTerms(t *testing.T) {
	head := "requires acc(glob_xs().slice_arr) && (let q74 == (glob_xs()) in (forall q73: Int :: { aloc(q74.slice_arr, q73) } q74.slice_off <= q73 && q73 < q74.slice_off + q74.slice_cap ==> acc(aloc(q74.slice_arr, q73).elem_Str)))"
	terms := heldTerms(head)
	foundQuant := false
	for _, term := range terms {
		if strings.Contains(term, "q74") {
			t.Errorf("heldTerms leaked unbound let binder q74 in term %q", term)
		}
		if strings.HasPrefix(term, quantPrefix) && strings.Contains(term, "aloc(glob_xs().slice_arr, q73)") {
			foundQuant = true
		}
	}
	if !foundQuant {
		t.Errorf("expected expanded quantifier over glob_xs() in heldTerms, got %v", terms)
	}
}

// TestRefusedGhostDeclarationFailsCallersCleanly pins that when a ghost pure
// func or predicate is refused, contracts referencing it fail cleanly instead
// of emitting calls to an undeclared Viper symbol (the statusOf/membersOwner
// TestProbesAreWellFormed CI fault).
func TestRefusedGhostDeclarationFailsCallersCleanly(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "g.gno")
	src := `package g

type S struct{ n int }

/*@
pure func badGhost(s *S) int
@*/

// @ requires badGhost(s) > 0
// @ ensures  result == 1
func Use(s *S) int {
	return 1
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{gnoPath}, true)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(tr.errs) < 2 {
		t.Fatalf("expected refusals for both badGhost and Use, got %v", tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Errorf("partial Viper emitted selfcheck faults for refused ghost caller: %v", faults)
	}
}
