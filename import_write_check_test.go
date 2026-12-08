package main

import (
	"strings"
	"testing"
)

// TestWriteCheckFirst: the stamp check for a write is the first thing
// evaluated for it, and names only the reference -- never a field, which
// would need a permission the check itself must not require (T108).
func TestWriteCheckFirst(t *testing.T) {
	vpr, tr := realmRun(t, "c108-writekind", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("writekind refused: %s", e)
		}
	}
	// A check line reads only the reference: no field on it.
	for _, l := range strings.Split(vpr, "\n") {
		if i := strings.Index(l, "// write check: "); i >= 0 {
			check := l[:i]
			if strings.Contains(check, ".slice_arr") || strings.Contains(check, ".Box_N") ||
				strings.Contains(check, ".ptr_Int") {
				t.Errorf("a write check reads a field, not the reference: %s", l)
			}
		}
	}
	write := func(label, check, stmt string) {
		t.Helper()
		i, j := strings.Index(vpr, check), strings.Index(vpr, stmt)
		switch {
		case i < 0:
			t.Errorf("%s: no stamp check %q in:\n%s", label, check, vpr)
		case j < 0:
			t.Errorf("%s: no write %q in:\n%s", label, stmt, vpr)
		case i > j:
			t.Errorf("%s: the stamp check comes after the write it guards", label)
		}
	}
	write("field", "assert rlm(p) == 1 // write check: ", "p.Box_N := 1")
	write("element", "assert rlm(xs_l) == 1 // write check: ", "aloc(xs_l.slice_arr")
	write("append", "==> rlm(xs_l) == 1 // write check: ", "tmp0 := appendInt(")
	write("copy", "==> rlm(xs_l) == 1 // write check: ", "tmp1 := copyInt(")
	write("pointee", "assert rlm(n) == 1 // write check: ", "n.ptr_Int := 4")
}

// TestImportWrite: an imported realm s foreign write is checked at the
// stamp, before the permission the body lacks, and a read-only callee
// carries no write check (T108; fixtures c108-import-write*).
func TestImportWrite(t *testing.T) {
	vpr, tr := realmRun(t, "c108-import-write", "r.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("importr refused: %s", e)
		}
	}
	i := strings.Index(vpr, "assert rlm(p) == 1 // write check: ")
	j := strings.Index(vpr, "p.tests_TestRealmObject2_Field := s")
	if i < 0 || j < 0 || i > j {
		t.Errorf("the imported write is not checked by a stamp assertion first:\n%s", vpr)
	}
	if strings.Contains(vpr, "rlm(p.tests_TestRealmObject2_Field)") {
		t.Errorf("the write check reads the field, which needs the permission it lacks")
	}
	vpr, tr = realmRun(t, "c108-import-write", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("importv refused: %s", e)
		}
	}
	if !strings.Contains(vpr, "r_Set(globals().glob_b, Seq(120))") {
		t.Errorf("importv does not hand its object to the imported realm:\n%s", vpr)
	}
	vpr, tr = realmRun(t, "c108-import-write_ok", "r.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("okimportr refused: %s", e)
		}
	}
	if !strings.Contains(vpr, "res0 := p.tests_TestRealmObject2_Field") {
		t.Errorf("the read-only callee does not read the field:\n%s", vpr)
	}
	if strings.Contains(vpr, "// write check: ") {
		t.Errorf("the read-only callee carries a write check:\n%s", vpr)
	}
}
