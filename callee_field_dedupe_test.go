package main

import (
	"strings"
	"testing"
)

// TestCalleeFieldDedupe: a callee-derived field term is added only when the
// method's contract does not already hold that location through another
// clause (a package-invariant holder, an entry permission, an element path).
// Two permissions to one location would ask for more than the location has.
func TestCalleeFieldDedupe(t *testing.T) {
	vpr, _, err := translatePackage([]string{"corpus/gno.land/r/gov/dao/excerpt/proxy.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(vpr, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "requires ") && !strings.HasPrefix(trimmed, "ensures ") {
			continue
		}
		locs := map[string]bool{}
		for i := 0; i < len(line); {
			j := strings.Index(line[i:], "acc(")
			if j < 0 {
				break
			}
			j += i
			loc, ok := accTermLoc(line[j:])
			if !ok {
				break
			}
			if locs[loc] {
				t.Errorf("proxy.gno:%d: contract line grants %s twice:\n%s", n+1, loc, line)
			}
			locs[loc] = true
			i = j + len("acc(") + len(loc) + 1
		}
	}
}

// TestOwnVarStamp: an own package variable carries the realm's stamp at
// every inferred-owned call site that passes it -- auto-addressed struct
// values (init, main and closure literals) and pointer variables whose cell
// holds only own literal sites. A pointer from another realm gets nothing.
func TestOwnVarStamp(t *testing.T) {
	vpr, tr := realmRun(t, "c119-autoaddr", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("autoaddr refused: %s", e)
		}
	}
	if got := strings.Count(vpr, "inhale rlm(globals().glob_gTree) == 1 // an own package var"); got != 5 {
		t.Errorf("autoaddr: got %d own-var stamps, want 5 (init, main's Set and Size, two literals):\n%s", got, vpr)
	}
	if got := strings.Count(vpr, "acc(globals().glob_gTree.Tree_size)"); got < 4 {
		t.Errorf("autoaddr: got %d callee-field terms, want >= 4 (init, main, two literals):\n%s", got, vpr)
	}

	vpr, tr = realmRun(t, "c119-ptrlit", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("ptrlit refused: %s", e)
		}
	}
	if got := strings.Count(vpr, "inhale rlm(globals().glob_sb) == 1 // an own package var"); got != 1 {
		t.Errorf("ptrlit: got %d own-var stamps, want 1:\n%s", got, vpr)
	}
	if got := strings.Count(vpr, "acc(globals().glob_sb.StructB_n)"); got < 2 {
		t.Errorf("ptrlit: got %d callee-field terms, want >= 2 (main requires and ensures):\n%s", got, vpr)
	}

	vpr, tr = realmRun(t, "c119-autoaddr_bad", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("autoaddr_bad refused: %s", e)
		}
	}
	if strings.Contains(vpr, "inhale rlm(globals().glob_sb) == 1 // an own package var") {
		t.Errorf("autoaddr_bad: a pointer whose cell may hold ext was stamped:\n%s", vpr)
	}
	if !strings.Contains(vpr, "requires rlm(b) == 1 // inferred: owned(b)") {
		t.Errorf("autoaddr_bad: the own method lost its inferred owned receiver:\n%s", vpr)
	}
	if got := strings.Count(vpr, "acc(globals().glob_sb.StructB_n)"); got < 2 {
		t.Errorf("autoaddr_bad: main did not gain the callee's field permission (requires and ensures):\n%s", vpr)
	}
}
