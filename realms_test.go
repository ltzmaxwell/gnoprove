package main

import (
	"strings"
	"testing"
)

// TestCurCallRefused: another realm's crossing function called with the
// caller's own cur is refused, directly, through a parameter interface, and
// through a stored interface value.
func TestCurCallRefused(t *testing.T) {
	for _, d := range []string{"c118-curcall-direct", "c118-curcall-iface", "c118-curcall-stored_bad"} {
		_, tr := realmRun(t, d, "v.gno")
		if !strings.Contains(strings.Join(tr.errs, "\n"), "unsupported: cannot cur-call") {
			t.Errorf("%s: not refused: %v", d, tr.errs)
		}
	}
}

// TestForeignConstructionRefused: a composite literal, new, and a conversion
// producing a value of a type another /r/ realm declares are refused (§6 row 6).
func TestForeignConstructionRefused(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"a.gno", "unsupported: constructing a value of gno.land/r/c107b/constructv.Box, a type of another realm (gno.land/r/c107b/constructv)"},
		{"r.gno", "unsupported: constructing a value of gno.land/r/c107b/constructv.Box, a type of another realm (gno.land/r/c107b/constructv)"},
		{"n.gno", "unsupported: constructing a value of gno.land/r/c107b/constructv.Box, a type of another realm (gno.land/r/c107b/constructv)"},
		{"d.gno", "unsupported: constructing a value of gno.land/r/c107b/constructv.Bag, a type of another realm (gno.land/r/c107b/constructv)"},
	} {
		_, tr := realmRun(t, "c107b-construct", c.file)
		if !strings.Contains(strings.Join(tr.errs, "\n"), c.want) {
			t.Errorf("%s: not refused: %v", c.file, tr.errs)
		}
	}
	// The declaring realm constructs its own type, and /p/ literals are allowed.
	_, tr := realmRun(t, "c107b-construct", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "constructing a value") {
			t.Errorf("own type refused: %s", e)
		}
	}
	_, tr = realmRun(t, "c107b-construct_ok", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("own and /p/ literals refused: %s", e)
		}
	}
}

// TestFrozenStateRefused: a call into a /p/ package whose body, directly or
// through its own callee, writes a package variable is refused (§6 row 3).
func TestFrozenStateRefused(t *testing.T) {
	_, tr := realmRun(t, "c107b-frozen", "v.gno")
	if !strings.Contains(strings.Join(tr.errs, "\n"),
		"unsupported: frozenhelper.Bump writes the frozen state of gno.land/p/c107b/frozenhelper") {
		t.Errorf("not refused: %v", tr.errs)
	}
	_, tr = realmRun(t, "c107b-frozen", "w.gno")
	if !strings.Contains(strings.Join(tr.errs, "\n"),
		"unsupported: p.Touch writes the frozen state of gno.land/p/c107b/frozenhelper") {
		t.Errorf("method on frozen state not refused: %v", tr.errs)
	}
	_, tr = realmRun(t, "c107b-frozen_ok", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("a read of /p/ state refused: %s", e)
		}
	}
}

// TestConversionCutReported: a conversion from a value that may be another
// realm's readonly object is reported as a CUT at its site.
func TestConversionCutReported(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"a.gno", "conversion at a.gno:12 from a value that may be another realm's object cuts the path"},
		{"b.gno", "conversion at b.gno:12 from a value that may be another realm's object cuts the path"},
	} {
		_, tr := realmRun(t, "c107b-cut", c.file)
		if got := strings.Join(tr.cuts, "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s cuts = %q, want %q", c.file, got, c.want)
		}
	}
}

// TestCurCallOk: an own crossing function takes cur (row 3), another realm's
// takes cross(cur), and a crossing-method value handed to another realm is
// not refused (whether it cur-calls it is that realm's code).
func TestCurCallOk(t *testing.T) {
	for _, d := range []string{"c118-curcall_ok", "c118-curcall-stored_ok"} {
		_, tr := realmRun(t, d, "v.gno")
		for _, e := range tr.errs {
			if strings.Contains(e, "unsupported") {
				t.Errorf("%s: refused: %s", d, e)
			}
		}
	}
}
