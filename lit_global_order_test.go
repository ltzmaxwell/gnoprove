package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestLitGlobal: a lifted literal whose body reads or writes package
// variables carries the entry permissions of those variables, and the
// fnvalue trampoline forwards the same terms per tag.
func TestLitGlobal(t *testing.T) {
	vpr, tr := realmRun(t, "c123-litglobal", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("litglobal refused: %s", e)
		}
	}
	for _, want := range []string{
		"acc(globals().glob_count)",
		"acc(globals().glob_history)",
		"closureTag(fval) == 1 ==> acc(globals().glob_count)",
		"closureTag(fval) == 2 ==> acc(globals().glob_history)",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("litglobal: missing %q", want)
		}
	}
	// main holds the slice header its fnvalue trampoline requires (T123 r2).
	if i := strings.Index(vpr, "method main"); i >= 0 {
		j := strings.Index(vpr[i:], "\n{\n")
		if j < 0 || !strings.Contains(vpr[i:i+j], "acc(globals().glob_history.slice_arr") {
			t.Errorf("litglobal: main contract missing the slice header its trampoline requires")
		}
	}
	// lit2 inhales the slice header bounds before appendInt (T123 r2).
	if i := strings.Index(vpr, "method lit2"); i >= 0 {
		if !strings.Contains(vpr[i:], "inhale globals().glob_history.slice_off >= 0") {
			t.Errorf("litglobal: lit2 body missing the slice header bounds inhale")
		}
	}

	vpr, tr = realmRun(t, "c123-litglobal2", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("litglobal2 v refused: %s", e)
		}
	}
	t.Logf("LITGLOBAL2 V VPR:\n%s", vpr)

	vpr, tr = realmRun(t, "c123-litglobal2", "o.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("litglobal2 o refused: %s", e)
		}
	}
	t.Logf("LITGLOBAL2 O VPR:\n%s", vpr)
}

// TestContractOrder: Viper's grammar takes every requires before the first
// ensures, so no method header may put a requires line after an ensures line
// (T123 round 3).
func TestContractOrder(t *testing.T) {
	for _, file := range []string{"corpus/gno.land/r/sys/users/store.gno"} {
		vpr, _, err := translatePackage([]string{file}, false)
		if err != nil {
			t.Fatal(err)
		}
		checkContractOrder(t, file, vpr)
	}
}

func checkContractOrder(t *testing.T, file, vpr string) {
	t.Helper()
	method, header, seenEns := "", false, false
	for n, line := range strings.Split(vpr, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "method ") || strings.HasPrefix(trimmed, "function ") || strings.HasPrefix(trimmed, "predicate ") {
			method, header, seenEns = trimmed, true, false
			continue
		}
		if !header {
			continue
		}
		if trimmed == "{" {
			header = false
			continue
		}
		if strings.HasPrefix(trimmed, "ensures") {
			seenEns = true
		} else if strings.HasPrefix(trimmed, "requires") && seenEns {
			t.Errorf("%s:%d: %s puts a requires line after an ensures line:\n%s", file, n+1, method, line)
			return
		}
	}
}

// TestNoDuplicateAcc: the entry-permission inference for lifted literals must
// not restate a permission the literal's contract already carries (T123). No
// requires/ensures line grants one location twice, and no contract grants one
// location on two lines; requires and ensures are checked separately because
// a location appears in both by design.
func TestNoDuplicateAcc(t *testing.T) {
	for _, file := range []string{"corpus/gno.land/r/sys/users/store.gno", "corpus/gno.land/r/gov/dao/excerpt/proxy.gno"} {
		vpr, _, err := translatePackage([]string{file}, false)
		if err != nil {
			t.Fatal(err)
		}
		checkNoDuplicateAcc(t, file, vpr)
	}
}

func checkNoDuplicateAcc(t *testing.T, file, vpr string) {
	t.Helper()
	type grant struct{ line, share string }
	var method string
	var req, ens map[string][]grant
	flush := func() {
		if method == "" {
			return
		}
		for kind, bucket := range map[string]map[string][]grant{"requires": req, "ensures": ens} {
			for loc, grants := range bucket {
				lines := map[string]bool{}
				for _, g := range grants {
					lines[g.line] = true
				}
				if len(lines) > 1 {
					t.Errorf("%s: %s %s grants %s on %d lines", file, method, kind, loc, len(lines))
				}
			}
		}
	}
	for n, line := range strings.Split(vpr, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "method ") || strings.HasPrefix(trimmed, "function ") {
			flush()
			method = trimmed
			req = map[string][]grant{}
			ens = map[string][]grant{}
			continue
		}
		if method == "" {
			continue
		}
		terms, ok := pureAccTerms(trimmed)
		if !ok {
			continue
		}
		prefix, _, _ := splitClauseLine(trimmed)
		bucket := req
		if prefix == "ensures" {
			bucket = ens
		}
		seen := map[string]bool{}
		for _, term := range terms {
			if seen[term.loc] {
				t.Errorf("%s:%d: %s line grants %s twice:\n%s", file, n+1, method, term.loc, line)
			}
			seen[term.loc] = true
			bucket[term.loc] = append(bucket[term.loc], grant{line: fmt.Sprint(n + 1), share: term.share})
		}
	}
	flush()
}
