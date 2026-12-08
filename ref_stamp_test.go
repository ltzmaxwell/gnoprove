package main

import (
	"strings"
	"testing"
)

// TestRefStamp: &x, &x.f of an own package var, and a pointer kept in an own
// element, are stamped with the realm's context; a pointer from another realm
// keeps its own stamp, so the write through it is still checked.
func TestRefStamp(t *testing.T) {
	vpr, tr := realmRun(t, "c107a-refvar", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("refvar refused: %s", e)
		}
	}
	for _, want := range []string{
		"inhale rlm(globals().glob_x) == 1 // an own package var",
		"inhale rlm(globals().glob_bx.box_n) == 1 // an own package var",
		"inhale rlm(p) == 1 // into own package storage", // the load carries the fact too
		"assert rlm(p) == 1 // write check: cannot directly modify readonly tainted object",
		// A pointer to a basic-typed field needs its cell whole to be written,
		// and a spec over the field names the same cell the code writes.
		"acc(globals().glob_bx.box_n.ptr_Int)",
		"ensures globals().glob_bx.box_n.ptr_Int == 3",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("refvar: missing %q", want)
		}
	}

	vpr, tr = realmRun(t, "c107a-refelem", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("refelem refused: %s", e)
		}
	}
	for _, want := range []string{
		"inhale rlm(globals().glob_c) == 1 // an own package var",
		// The loaded element is stamped by the points-to result.
		"inhale rlm(globals().glob_b[0]) == 1 // into own package storage",
		"assert rlm(globals().glob_b[0]) == 1 // write check: cannot directly modify readonly tainted object",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("refelem: missing %q", want)
		}
	}

	vpr, tr = realmRun(t, "c107a-refvar_bad", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("refvar_bad refused: %s", e)
		}
	}
	if !strings.Contains(vpr, "assert rlm(p) == 1 // write check: cannot directly modify readonly tainted object") {
		t.Errorf("refvar_bad: the write through another realm's pointer is not checked:\n%s", vpr)
	}
	if strings.Contains(vpr, "inhale rlm(p) == 1") || strings.Contains(vpr, "into own package storage") {
		t.Errorf("refvar_bad: a pointer from outside was stamped")
	}
	ovpr, _ := realmRun(t, "c107a-refvar_bad", "o.gno")
	if !strings.Contains(ovpr, "inhale rlm(globals().glob_y) == 1 // an own package var") {
		t.Errorf("refvar_bad: the other realm's own pointer is not stamped")
	}
}
