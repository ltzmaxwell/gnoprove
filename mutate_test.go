package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateMutantsCoversAllKinds(t *testing.T) {
	src := `package demo

var total int64

func Withdraw(amt int64, ok bool) int64 {
	msg := "hello" + "world"
	_ = msg
	if amt <= 0 || !ok {
		panic("bad")
	}
	if amt > total {
		return 0
	}
	total -= amt
	x := amt + 1
	x++
	return x
}
`
	origLines := strings.Count(src, "\n")
	muts, err := generateMutants("demo.gno", []byte(src))
	if err != nil {
		t.Fatalf("generateMutants: %v", err)
	}
	if len(muts) < 8 {
		t.Fatalf("expected >= 8 mutants, got %d", len(muts))
	}

	kinds := map[string]int{}
	for _, m := range muts {
		kinds[m.Kind]++
		if got := strings.Count(string(m.Source), "\n"); got != origLines {
			t.Errorf("%s (%s) changed line count: got %d, want %d", m.ID, m.Kind, got, origLines)
		}
		if strings.Contains(m.Before, `"hello"`) {
			t.Errorf("%s unexpectedly mutated string concatenation: %s", m.ID, m.Before)
		}
		if m.Kind == "drop_assign" && strings.Contains(m.Before, ":=") {
			t.Errorf("%s unexpectedly dropped short declaration: %s", m.ID, m.Before)
		}
		if m.Func != "Withdraw" {
			t.Errorf("%s func = %q, want Withdraw", m.ID, m.Func)
		}
	}
	for _, want := range []string{"rel_boundary", "arith_op", "cond_polarity", "drop_guard", "drop_assign"} {
		if kinds[want] == 0 {
			t.Errorf("missing mutant kind %q (got kinds=%v)", want, kinds)
		}
	}
}

func TestMutateDryRunJSONAndLimit(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.gno")
	src := `package sample

// @ requires x >= 0
// @ ensures  result >= 0
func Clamp(x int) int {
	if x < 0 {
		return 0
	}
	return x + 1
}
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	rc := runMutate(p, mutateOptions{DryRun: true, Limit: 2, OutputJSON: true}, &buf)
	if rc != 0 {
		t.Fatalf("dry-run exit = %d, want 0", rc)
	}
	var rep MutateReport
	if err := json.Unmarshal(buf.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, buf.String())
	}
	if rep.Total != 2 || len(rep.Outcomes) != 2 {
		t.Fatalf("got total=%d outcomes=%d, want 2", rep.Total, len(rep.Outcomes))
	}
}

func TestMutateEndToEndWithMockProver(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "vault.gno")
	mdPath := filepath.Join(dir, "mutate.md")
	src := `package vault

// @ requires a >= 0
// @ ensures  result == a + 1
func Inc(a int) int {
	if a < 0 {
		panic("neg")
	}
	return a + 1
}
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Mock backend: baseline passes, mutant 1 is killed, mutant 2 survives.
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	call := 0
	runProver = func([]string) siliconResult {
		call++
		switch call {
		case 1: // baseline
			return siliconResult{text: "Silicon finished verification successfully in 0.10s.\n", code: 0}
		case 2: // mutant 1: killed
			return siliconResult{text: "Silicon found 1 error:\n  [0] Postcondition of Inc might not hold.\n", code: 1}
		default: // mutant 2: survived
			return siliconResult{text: "Silicon finished verification successfully in 0.10s.\n", code: 0}
		}
	}
	defer func() {
		runProver = oldRunner
		noCache = oldNoCache
	}()

	var buf bytes.Buffer
	rc := runMutate(p, mutateOptions{Limit: 2, OutputJSON: true, ReportMD: mdPath}, &buf)
	if rc != 0 {
		t.Fatalf("runMutate exit = %d, want 0", rc)
	}
	var rep MutateReport
	if err := json.Unmarshal(buf.Bytes(), &rep); err != nil {
		t.Fatalf("json decode: %v\n%s", err, buf.String())
	}
	if rep.Killed != 1 || rep.Survived != 1 || rep.Evaluated != 2 || rep.KillRate != 50.0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read report-md: %v", err)
	}
	if !strings.Contains(string(mdBytes), "50.0%") || !strings.Contains(string(mdBytes), "KILLED") || !strings.Contains(string(mdBytes), "SURVIVED") {
		t.Fatalf("unexpected markdown report:\n%s", string(mdBytes))
	}
}

func TestMutateLiveGrantVesting(t *testing.T) {
	requireProver(t)

	origSpec := sidecarSpecFlag
	origOverflow := checkOverflow
	origAutoFold := autoFold
	sidecarSpecFlag = "examples/ai-workflow/grant_vesting/specs/vesting.spec.gno"
	checkOverflow = true
	autoFold = true
	defer func() {
		sidecarSpecFlag = origSpec
		checkOverflow = origOverflow
		autoFold = origAutoFold
	}()

	var buf bytes.Buffer
	rc := runMutate("examples/ai-workflow/grant_vesting/vesting.gno", mutateOptions{
		Only:       map[string]bool{"Revoke": true, "Remaining": true},
		StrictAI:   true,
		Vacuity:    false,
		OutputJSON: true,
	}, &buf)
	if rc != 0 {
		t.Fatalf("live mutate failed (exit=%d):\n%s", rc, buf.String())
	}
	var rep MutateReport
	if err := json.Unmarshal(buf.Bytes(), &rep); err != nil {
		t.Fatalf("json decode: %v\n%s", err, buf.String())
	}
	if rep.Evaluated == 0 || rep.Killed < 4 {
		t.Fatalf("expected >=4 live mutants killed on Revoke+Remaining, got %+v", rep)
	}
	t.Logf("grant_vesting Revoke+Remaining live mutation kill rate: %.1f%% (%d killed / %d evaluated, %d survived)",
		rep.KillRate, rep.Killed, rep.Evaluated, rep.Survived)
}

func TestMutateMultiFileDirectoryAndBoolLiteral(t *testing.T) {
	dir := t.TempDir()
	fileA := `package multi

// @ requires x >= 0
// @ ensures  result == (x > 0)
func IsPos(x int) bool {
	if x > 0 {
		return true
	}
	return false
}
`
	fileB := `package multi

// @ requires x >= 0
// @ ensures  result >= 0
func DoubleIfPos(x int) int {
	if IsPos(x) {
		return x + x
	}
	return 0
}
`
	if err := os.WriteFile(filepath.Join(dir, "a.gno"), []byte(fileA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.gno"), []byte(fileB), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify multi-file dry-run collects mutants from BOTH a.gno and b.gno, including bool_literal.
	var dryBuf bytes.Buffer
	if rc := runMutate(dir, mutateOptions{DryRun: true, OutputJSON: true}, &dryBuf); rc != 0 {
		t.Fatalf("dry-run exit = %d", rc)
	}
	var dryRep MutateReport
	if err := json.Unmarshal(dryBuf.Bytes(), &dryRep); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	seenFile := map[string]bool{}
	seenBool := false
	for _, o := range dryRep.Outcomes {
		seenFile[o.File] = true
		if o.Kind == "bool_literal" {
			seenBool = true
		}
	}
	if !seenFile["a.gno"] || !seenFile["b.gno"] {
		t.Fatalf("expected mutants from both a.gno and b.gno, got files=%v", seenFile)
	}
	if !seenBool {
		t.Fatalf("expected bool_literal mutant in IsPos, got %+v", dryRep.Outcomes)
	}

	// Verify end-to-end directory mutation with mock prover (checking per-function pruning + file restoration).
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	call := 0
	runProver = func(args []string) siliconResult {
		call++
		if call == 1 {
			return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
		}
		return siliconResult{text: "Silicon found 1 error:\n  [0] Postcondition might not hold.\n", code: 1}
	}
	defer func() {
		runProver = oldRunner
		noCache = oldNoCache
	}()

	var runBuf bytes.Buffer
	mdPath := filepath.Join(dir, "multi_mutate.md")
	if rc := runMutate(dir, mutateOptions{Limit: 3, OutputJSON: true, ReportMD: mdPath}, &runBuf); rc != 0 {
		t.Fatalf("runMutate(dir) exit = %d", rc)
	}
	var rep MutateReport
	if err := json.Unmarshal(runBuf.Bytes(), &rep); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if rep.Killed != 3 || rep.KillRate != 100.0 {
		t.Fatalf("expected 3/3 killed, got %+v", rep)
	}
	// Original files in dir must remain untouched.
	gotA, _ := os.ReadFile(filepath.Join(dir, "a.gno"))
	if string(gotA) != fileA {
		t.Fatal("runMutate modified original a.gno on disk")
	}
}

func TestFuncFilterAndProfile(t *testing.T) {
	vpr := `method A(x: Int) returns (res0: Int)
  ensures res0 == x
{
  res0 := x
}

method Box_B(x: Int) returns (res0: Int)
  ensures res0 == x
{
  res0 := x
}

method lit1(x: Int)
{
  assert true
}
`
	filt := parseFuncFilter("Box.B")
	pruned, kept, total := filterViperMethods(vpr, filt, true)
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if len(kept) != 2 || kept[0] != "Box_B" || kept[1] != "lit1" {
		t.Fatalf("kept = %v, want [Box_B lit1]", kept)
	}
	// Exact line count must be preserved.
	if strings.Count(pruned, "\n") != strings.Count(vpr, "\n") {
		t.Fatalf("line count changed: %d vs %d", strings.Count(pruned, "\n"), strings.Count(vpr, "\n"))
	}
	// Method A's body must be stripped, while Box_B keeps its body.
	spans := parseMethodBodies(pruned)
	if len(spans) != 2 || spans[0].Name != "Box_B" || spans[1].Name != "lit1" {
		t.Fatalf("remaining bodied spans = %+v, want [Box_B lit1]", spans)
	}

	// Test runBackendProfiled with mock prover.
	oldRunner := runProver
	oldNoCache := noCache
	oldCacheOut := cacheOut
	noCache = true
	var profOut bytes.Buffer
	cacheOut = &profOut
	runProver = func([]string) siliconResult {
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	defer func() {
		runProver = oldRunner
		noCache = oldNoCache
		cacheOut = oldCacheOut
	}()

	vp := filepath.Join(t.TempDir(), "p.vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runBackendProfiled(vp, vpr, "", parseFuncFilter("A,Box.B"))
	if res.code != 0 {
		t.Fatalf("profiled run failed: %+v", res)
	}
	if !strings.Contains(profOut.String(), "Solver Profile (2 methods") || !strings.Contains(profOut.String(), "Box_B") {
		t.Fatalf("unexpected profile output:\n%s", profOut.String())
	}
}

func TestDecodeSeqStringCounterexample(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"Seq()", `""`, true},
		{"Seq(100, 101, 110, 111, 109)", `"denom"`, true},
		{"[97, 98, 99]", `"abc"`, true},
		{"Seq(10, 999)", "", false},
		{"Seq((- 1))", "", false},
		{"unknown", "", false},
	}
	for _, tc := range cases {
		got, ok := gnoValue(tc.in, "Seq[Int]")
		if ok != tc.ok || got != tc.want {
			t.Errorf("gnoValue(%q, Seq[Int]) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// TestMutateSingleFileIgnoresUnsupportedSibling verifies that passing a single
// .gno file to -mutate translates only that file (matching -verify file.gno),
// even when another file in the same directory uses an unsupported construct.
func TestMutateSingleFileIgnoresUnsupportedSibling(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.gno")
	bad := filepath.Join(dir, "bad.gno")
	goodSrc := `package mix

// @ ensures result == a + 1
func Inc(a int) int {
	return a + 1
}
`
	badSrc := `package mix

func UsesAsmArray() int {
	var arr [2]int
	return arr[0]
}
`
	if err := os.WriteFile(good, []byte(goodSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	call := 0
	runProver = func([]string) siliconResult {
		call++
		if call == 1 {
			return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
		}
		return siliconResult{text: "Silicon found 1 error:\n  [0] Postcondition might not hold.\n", code: 1}
	}
	defer func() {
		runProver = oldRunner
		noCache = oldNoCache
	}()

	var buf bytes.Buffer
	if rc := runMutate(good, mutateOptions{Limit: 1, OutputJSON: true}, &buf); rc != 0 {
		t.Fatalf("runMutate(good) exit = %d\n%s", rc, buf.String())
	}
	var rep MutateReport
	if err := json.Unmarshal(buf.Bytes(), &rep); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if rep.Killed != 1 {
		t.Fatalf("expected 1 killed mutant, got %+v", rep)
	}
}

func TestMutateReportsSurvivingWithPromise(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "weak.gno")
	src := `package weak

// @ ensures true
func Weak(x int) int {
	return x + 1
}
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	runProver = func([]string) siliconResult {
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	defer func() {
		runProver = oldRunner
		noCache = oldNoCache
	}()

	var txt bytes.Buffer
	mdPath := filepath.Join(dir, "m.md")
	if rc := runMutate(p, mutateOptions{Limit: 1, ReportMD: mdPath}, &txt); rc != 0 {
		t.Fatalf("runMutate exit = %d, want 0 (report only)\n%s", rc, txt.String())
	}
	if !strings.Contains(txt.String(), "promise: ensures true") {
		t.Errorf("text report did not list surviving mutant's promise:\n%s", txt.String())
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mdBytes), "`ensures true`") {
		t.Errorf("markdown report did not list surviving mutant's promise:\n%s", mdBytes)
	}
	var jbuf bytes.Buffer
	if rc := runMutate(p, mutateOptions{Limit: 1, OutputJSON: true}, &jbuf); rc != 0 {
		t.Fatalf("runMutate JSON exit = %d", rc)
	}
	var rep MutateReport
	if err := json.Unmarshal(jbuf.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Survived != 1 || len(rep.Outcomes) != 1 || rep.Outcomes[0].Promise != "ensures true" {
		t.Fatalf("JSON report did not record surviving promise: %+v", rep)
	}
}
