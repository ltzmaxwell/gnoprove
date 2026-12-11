package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanDetectsAllVulnerabilityClasses(t *testing.T) {
	dir := t.TempDir()
	vuln := `package vuln

var (
	owner   string
	holders []string
	tree    *avl.Tree
)

// 1. Unchecked type assertion (panics on mismatch)
func BadAssert(v any) int {
	return v.(int)
}

// Safe comma-ok type assertion (must NOT trigger)
func GoodAssert(v any) int {
	if n, ok := v.(int); ok {
		return n
	}
	return 0
}

// 2. Unbounded full-tree iteration & unbounded package-slice range in exported Render
func Render(path string) string {
	out := ""
	tree.Iterate("", "", func(k string, v any) bool {
		out += k
		return false
	})
	for _, h := range holders {
		out += h
	}
	return out
}

// 3. Nil map write
func BadMap() {
	var m map[string]int
	m["k"] = 1
}

// 4. Ignored error return
func BadErr() {
	_, _ = ParseAmount("100")
}

// 5. Unguarded division by non-constant
func BadDiv(a, b int) int {
	return a / b
}

// Guarded division (must NOT trigger)
func GoodDiv(a, b int) int {
	if b == 0 {
		return 0
	}
	return a / b
}

// 6. Unauthenticated state write in exported crossing function
func Hijack(cur realm, next string) {
	owner = next
}

// Authenticated crossing function (must NOT trigger)
func SafeSet(cur realm, next string) {
	if cur.Previous().Address().String() != owner {
		panic("unauthorized")
	}
	owner = next
}

// Delegated realm auth via cur argument (must NOT trigger, e.g. foo20.Transfer)
func DelegatedSet(cur realm, to address, amount int64) {
	tree.Transfer(0, cur, to, amount)
}

// Genesis-only guard via ChainHeight() (must NOT trigger, e.g. r/sys/users.AddControllerAtGenesis)
func GenesisOnly(_ realm, next string) {
	if runtime.ChainHeight() > 0 {
		panic("genesis only")
	}
	owner = next
}

// A same-package helper that checks the cur it is handed (must NOT trigger)
func checkCaller(c realm) {
	if c.Previous().Address().String() != owner {
		panic("unauthorized")
	}
}

func HelperChecked(cur realm, next string) {
	checkCaller(cur)
	owner = next
}

// A same-package helper that ignores cur (MUST trigger)
func ignore(c realm) {}

func NoopDelegate(cur realm, next string) {
	ignore(cur)
	owner = next
}

// A height guard that never fires (MUST trigger)
func NeverGuard(_ realm, next string) {
	if runtime.ChainHeight() < 0 {
		panic("never")
	}
	owner = next
}
`
	p := filepath.Join(dir, "vuln.gno")
	if err := os.WriteFile(p, []byte(vuln), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := scanTarget(dir)
	if err != nil {
		t.Fatalf("scanTarget: %v", err)
	}
	if !rep.Advisory {
		t.Fatalf("expected Advisory=true in ScanReport")
	}
	if rep.High != 0 {
		t.Fatalf("pure AST heuristics must never emit HIGH, got %d HIGH: %+v", rep.High, rep.Findings)
	}
	rules := map[string]int{}
	for _, f := range rep.Findings {
		if f.Severity == "HIGH" {
			t.Errorf("finding %+v emitted HIGH severity; pure AST heuristics must be MEDIUM or LOW", f)
		}
		rules[f.RuleID]++
		if f.Func == "GoodAssert" || f.Func == "GoodDiv" || f.Func == "SafeSet" || f.Func == "DelegatedSet" || f.Func == "GenesisOnly" || f.Func == "HelperChecked" {
			t.Errorf("false positive on safe function %s: %+v", f.Func, f)
		}
	}
	flagged := map[string]bool{}
	for _, f := range rep.Findings {
		if f.RuleID == "unauthenticated_state_write" {
			flagged[f.Func] = true
		}
	}
	for _, fn := range []string{"Hijack", "NoopDelegate", "NeverGuard"} {
		if !flagged[fn] {
			t.Errorf("%s writes state unchecked and was not flagged", fn)
		}
	}
	for _, want := range []string{
		"unchecked_type_assert",
		"unbounded_iteration_dos",
		"nil_map_write_risk",
		"unchecked_error_return",
		"unguarded_div_zero",
		"unauthenticated_state_write",
	} {
		if rules[want] == 0 {
			t.Errorf("missing expected finding rule %q (got rules=%v)", want, rules)
		}
	}

	// Verify JSON & SARIF output formatting (advisory exit code 0).
	var jbuf, sbuf bytes.Buffer
	if rc := runScan(dir, true, false, &jbuf); rc != 0 {
		t.Fatalf("runScan JSON exit = %d, want 0 (advisory heuristics)", rc)
	}
	var decoded ScanReport
	if err := json.Unmarshal(jbuf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if !decoded.Advisory || decoded.High != 0 || decoded.Medium == 0 {
		t.Fatalf("unexpected JSON advisory report: %+v", decoded)
	}
	if rc := runScan(dir, false, true, &sbuf); rc != 0 {
		t.Fatalf("runScan SARIF exit = %d, want 0 (advisory heuristics)", rc)
	}
	if !strings.Contains(sbuf.String(), `"version": "2.1.0"`) || !strings.Contains(sbuf.String(), "unchecked_type_assert") || !strings.Contains(sbuf.String(), "[advisory/") {
		t.Fatalf("unexpected SARIF output:\n%s", sbuf.String())
	}
}

func TestScanUpstreamFoo20AndUsersNoFalsePositives(t *testing.T) {
	root := gnoRoot(".")
	if root == "" {
		t.Skip("gno root not found")
	}
	foo20Dir := filepath.Join(root, "examples/gno.land/r/demo/defi/foo20")
	if _, err := os.Stat(foo20Dir); err == nil {
		rep, err := scanTarget(foo20Dir)
		if err != nil {
			t.Fatalf("scanTarget(foo20): %v", err)
		}
		if rep.High != 0 {
			t.Errorf("foo20: got %d HIGH findings, want 0: %+v", rep.High, rep.Findings)
		}
		for _, f := range rep.Findings {
			if f.RuleID == "unauthenticated_state_write" && f.Func == "Transfer" {
				t.Errorf("foo20.Transfer falsely flagged as unauthenticated_state_write: %+v", f)
			}
		}
	}
	usersDir := filepath.Join(root, "examples/gno.land/r/sys/users")
	if _, err := os.Stat(usersDir); err == nil {
		rep, err := scanTarget(usersDir)
		if err != nil {
			t.Fatalf("scanTarget(r/sys/users): %v", err)
		}
		if rep.High != 0 {
			t.Errorf("r/sys/users: got %d HIGH findings, want 0: %+v", rep.High, rep.Findings)
		}
		for _, f := range rep.Findings {
			if f.RuleID == "unauthenticated_state_write" && f.Func == "AddControllerAtGenesis" {
				t.Errorf("r/sys/users.AddControllerAtGenesis falsely flagged as unauthenticated_state_write: %+v", f)
			}
		}
	}
}

func TestScanRealUpstreamProfileBug(t *testing.T) {
	gnoRoot := os.Getenv("GNOROOT")
	if gnoRoot == "" {
		t.Skip("GNOROOT not set")
	}
	profileDir := filepath.Join(gnoRoot, "examples/gno.land/r/demo/profile")
	if _, err := os.Stat(profileDir); err != nil {
		t.Skip("r/demo/profile not found")
	}
	rep, err := scanTarget(profileDir)
	if err != nil {
		t.Fatalf("scanTarget(r/demo/profile): %v", err)
	}
	assertHits := 0
	for _, f := range rep.Findings {
		if f.RuleID == "unchecked_type_assert" {
			assertHits++
		}
	}
	if assertHits < 3 {
		t.Fatalf("expected >=3 unchecked_type_assert findings on r/demo/profile (GetString/Bool/IntField), got %d: %+v", assertHits, rep.Findings)
	}
}
