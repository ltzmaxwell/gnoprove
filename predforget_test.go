package main

import (
	"regexp"
	"strings"
	"testing"
)

// TestPredicateForget: an opaque call forgets every predicate the file
// declares, giving each instance back exactly the permission it had (T237).
func TestPredicateForget(t *testing.T) {
	for _, file := range []string{"testdata/opq/pred1.gno", "testdata/opq/predok.gno", "testdata/opq/predraw.gno"} {
		checkPredicateForget(t, file, 0)
	}
}

// checkPredicateForget: every predicate forget carries old[] of its own label,
// and the number of groups is the opaque call sites plus extra (a loop's
// post-loop forget adds one group and no slot_reentry call).
func checkPredicateForget(t *testing.T, file string, extra int) {
	{
		vpr, _, err := translatePackage([]string{file}, false)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		declared := map[string]bool{}
		for _, m := range predDeclLine.FindAllStringSubmatch(vpr, -1) {
			declared[m[1]] = true
		}
		if len(declared) == 0 {
			t.Fatalf("%s: no predicate declared", file)
		}
		lines := strings.Split(vpr, "\n")
		calls := 0
		for _, line := range lines {
			if strings.TrimSpace(line) == "slot_reentry()" {
				calls++
			}
		}
		var preds []string
		for i := 0; i+2 < len(lines); i++ {
			label := strings.TrimSpace(lines[i])
			if !strings.HasPrefix(label, "label ") {
				continue
			}
			exhale, inhale := strings.TrimSpace(lines[i+1]), strings.TrimSpace(lines[i+2])
			m := rePredInhale.FindStringSubmatch(inhale)
			if m == nil || !strings.HasPrefix(exhale, "exhale forall") ||
				!strings.Contains(exhale, "perm("+m[4]+"(") {
				t.Errorf("%s:%d: a label is not followed by a predicate forget: %q", file, i+1, exhale)
				continue
			}
			if m[6] != strings.TrimPrefix(label, "label ") {
				t.Errorf("%s:%d: inhale names old[%s] under %s", file, i+3, m[6], label)
			}
			preds = append(preds, m[4])
			i += 2
		}
		if len(preds) == 0 {
			t.Fatalf("%s: no predicate forget emitted", file)
		}
		if len(preds)%len(declared) != 0 {
			t.Fatalf("%s: %d forgets for %d predicates", file, len(preds), len(declared))
		}
		groups := len(preds) / len(declared)
		if groups != calls+extra {
			t.Errorf("%s: %d opaque call sites (plus %d), %d predicate forgets", file, calls, extra, groups)
		}
		for g := 0; g < groups; g++ {
			got := map[string]bool{}
			for _, name := range preds[g*len(declared) : (g+1)*len(declared)] {
				got[name] = true
			}
			for name := range declared {
				if !got[name] {
					t.Errorf("%s: forget %d skips predicate %s", file, g+1, name)
				}
			}
		}
	}
}

// TestPredicateForgetLoop: an opaque call inside a loop forgets the predicates
// again after the loop, with no call site of its own (T235r2 D).
func TestPredicateForgetLoop(t *testing.T) {
	checkPredicateForget(t, "testdata/opq/predloop.gno", 1)
}

// TestPredicateForgetRefused: a predicate with no parameter type it can name
// refuses the function rather than emit a forget it cannot write.
func TestPredicateForgetRefused(t *testing.T) {
	tr := &translator{}
	tr.noteOpaquePreds("predicate Odd(,)\n")
	if tr.opqPredErr == "" {
		t.Fatalf("a parameter with no type did not refuse")
	}
	if !regexp.MustCompile(`^Odd$`).MatchString(tr.opqPredErr) {
		t.Errorf("refusal names %q, want Odd", tr.opqPredErr)
	}
}
