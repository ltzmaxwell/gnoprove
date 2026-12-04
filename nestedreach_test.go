package main

import (
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// nestedShapeType translates a one-function source and returns the type of
// the callback's own argument: the value a nested reach is handed.
func nestedShapeType(t *testing.T, src string) (*translator, types.Type) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shape.gno")
	if err := os.WriteFile(path, []byte("package shape\n"+src), 0o644); err != nil {
		t.Fatal(err)
	}
	tr, fds := opaqueFixture(t, path)
	ft := fds["F"].Type
	cb, ok := ft.Params[0].Type.(*gnolang.FuncTypeExpr)
	if !ok {
		t.Fatalf("F's first parameter is not a function")
	}
	return tr, tr.ti.at(cb.Params[0].Type.GetSpan())
}

// nestedWalks runs the five walks on one type: which refused, the wide set,
// and the fields the two nested sites recorded.
func nestedWalks(tr *translator, typ types.Type) (refused [5]bool, wide, noted, ptrNoted []string) {
	refusable := func(f func()) bool {
		n := len(tr.errs)
		f()
		return len(tr.errs) > n
	}
	pending := func() []string {
		var out []string
		for f := range tr.widePending {
			out = append(out, f)
		}
		tr.widePending = nil
		return out
	}
	var ok bool
	wide, ok, _ = tr.wideFields(typ)
	refused[0] = !ok
	refused[1] = refusable(func() {
		if p, is := typ.(*types.Pointer); is {
			tr.ptrReach("x", p, nil)
		}
	})
	ptrNoted = pending()
	noted = append(noted, ptrNoted...)
	refused[2] = refusable(func() { tr.ifaceCandidateElemReach("x", typ, nil) })
	noted = append(noted, pending()...)
	refused[3] = refusable(func() { tr.argFieldLocs("x", typ, nil, nil, false) })
	refused[4] = refusable(func() { tr.ifaceCandidateReach(nil, "x", typ, nil, nil, false) })
	return refused, wide, noted, ptrNoted
}

// TestNestedReachSites: the five walks agree on every witness's nested
// pointer, slice or map (all forget type-wide, or all refuse), and the
// witnesses translate with the closure's fields forgotten type-wide.
// Reverting either nested site refuses them again and fails this test.
func TestNestedReachSites(t *testing.T) {
	const role = "type Role struct{ X int }\n"
	// The last flag: the top-level candidate walk refuses **T, a longer
	// standing rule of its own; the nested reach of *T is still covered.
	accepted := []struct {
		src     string
		deepPtr bool
	}{
		{role + "func F(cb func(ps []*[]int)) {}\n", false},
		{role + "func F(cb func(ps []*[]*Role)) {}\n", false},
		{"func F(cb func(ps []*[][]byte)) {}\n", false},
		{"func F(cb func(ps []**string)) {}\n", true},
		{"func F(cb func(ps []**int)) {}\n", true},
		{"func F(cb func(ps []*map[string]int)) {}\n", false},
	}
	for i, c := range accepted {
		tr, typ := nestedShapeType(t, c.src)
		if typ == nil {
			t.Fatalf("shape %d: no indexed type", i)
		}
		ptr, ok := typ.Underlying().(*types.Slice).Elem().(*types.Pointer)
		if !ok {
			t.Fatalf("shape %d: %s's element is not a pointer", i, typ)
		}
		refused, wide, noted, ptrNoted := nestedWalks(tr, ptr)
		for k, r := range refused {
			if r && (k != 4 || !c.deepPtr) {
				t.Fatalf("shape %d %s: walk %d refused, the five must agree", i, ptr, k)
			}
		}
		if len(wide) == 0 {
			t.Fatalf("shape %d: wideFields(%s) names nothing", i, ptr)
		}
		for _, f := range noted {
			covered := false
			for _, w := range wide {
				covered = covered || w == f
			}
			if !covered {
				t.Fatalf("shape %d: the nested sites forget %s, wideFields(%s) does not", i, f, ptr)
			}
		}
		// A callee can re-aim the pointer itself (*p = ...), so the nested
		// arm must forget its own cell, not just the pointee's fields.
		if !slices.Contains(wide, "ptr_Ref") {
			t.Fatalf("shape %d: wideFields(%s) does not name ptr_Ref", i, ptr)
		}
		if !slices.Contains(ptrNoted, "ptr_Ref") {
			t.Fatalf("shape %d: ptrReach does not forget %s's own cell", i, ptr)
		}
		// The ptrReach site forgets the pointee, which wideFields(P) covers.
		pw, pok, _ := tr.wideFields(ptr.Elem())
		if !pok {
			t.Fatalf("shape %d: wideFields(%s) refused", i, ptr.Elem())
		}
		for _, f := range pw {
			covered := false
			for _, w := range wide {
				covered = covered || w == f
			}
			if !covered {
				t.Fatalf("shape %d: %s forgets %s, wideFields(%s) does not", i, ptr.Elem(), f, ptr)
			}
		}
	}

	// A *float64 pointee now has a ptr_Flt cell (all five walks accept it);
	// a *[1]S pointee (Seq[S_v]) has no cell in this encoding, so all five refuse.
	tr, typ := nestedShapeType(t, "type S struct{ X int }\nfunc F(cb func(ps []*[1]S)) {}\n")
	ptr := typ.Underlying().(*types.Slice).Elem().(*types.Pointer)
	refused, _, _, _ := nestedWalks(tr, ptr)
	for k, r := range refused {
		if !r {
			t.Fatalf("%s: walk %d accepted, the five must refuse", ptr, k)
		}
	}
	// A *[N] candidate has no cell either, and stays refused (B2).
	tr, typ = nestedShapeType(t, "func F(cb func(ps []*[1]int)) {}\n")
	arr := typ.Underlying().(*types.Slice).Elem().(*types.Pointer)
	n := len(tr.errs)
	tr.ifaceCandidateElemReach("x", arr, nil)
	if len(tr.errs) == n {
		t.Fatalf("%s: the candidate walk accepted a pointer to an array", arr)
	}

	// End to end: the accepted witnesses forget the closure's fields
	// type-wide; *float64 now forgets ptr_Flt cleanly too.
	cases := []struct{ file, field string }{
		{"testdata/opq/nr_reaim.gno", "elem_Int"},
		{"testdata/opq/nr_role.gno", "Role_X"},
		{"testdata/opq/nr_bytes.gno", "elem_Int"},
		{"testdata/opq/nr_ptrstr.gno", "ptr_Str"},
		{"testdata/opq/nr_alias.gno", "slice_arr"},
	}
	for _, c := range cases {
		vpr, tr, err := translatePackage([]string{c.file}, false)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		for _, e := range tr.errs {
			if strings.Contains(e, "whose reach the model cannot bound") ||
				strings.Contains(e, "self-referring") {
				t.Fatalf("%s still refuses: %s", c.file, e)
			}
		}
		if !reWideForgetField(c.field).MatchString(vpr) {
			t.Fatalf("%s: no type-wide forget of %s", c.file, c.field)
		}
	}
	vpr, tr, err := translatePackage([]string{"testdata/opq/nr_float.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.errs) > 0 || !strings.Contains(vpr, "field ptr_Flt: Flt") {
		t.Fatalf("nr_float.gno: expected ptr_Flt translation with no refusals, got errs=%v", tr.errs)
	}
}
