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
`
	p := filepath.Join(dir, "vuln.gno")
	if err := os.WriteFile(p, []byte(vuln), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := scanTarget(dir)
	if err != nil {
		t.Fatalf("scanTarget: %v", err)
	}
	rules := map[string]int{}
	for _, f := range rep.Findings {
		rules[f.RuleID]++
		if f.Func == "GoodAssert" || f.Func == "GoodDiv" || f.Func == "SafeSet" {
			t.Errorf("false positive on safe function %s: %+v", f.Func, f)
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

	// Verify JSON & SARIF output formatting.
	var jbuf, sbuf bytes.Buffer
	if rc := runScan(dir, true, false, &jbuf); rc != 1 {
		t.Fatalf("runScan JSON exit = %d, want 1 (HIGH findings present)", rc)
	}
	var decoded ScanReport
	if err := json.Unmarshal(jbuf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if decoded.High == 0 {
		t.Fatalf("expected HIGH findings in JSON report: %+v", decoded)
	}
	if rc := runScan(dir, false, true, &sbuf); rc != 1 {
		t.Fatalf("runScan SARIF exit = %d, want 1", rc)
	}
	if !strings.Contains(sbuf.String(), `"version": "2.1.0"`) || !strings.Contains(sbuf.String(), "unchecked_type_assert") {
		t.Fatalf("unexpected SARIF output:\n%s", sbuf.String())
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
