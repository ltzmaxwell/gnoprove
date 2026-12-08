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
