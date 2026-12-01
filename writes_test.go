package main

import (
	"go/types"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLaunderCalls: a contract-less /p/ call that writes through a foreign
// pointer asserts it is this realm's, directly, through a method on an own
// receiver, and never on an own object or a callee the scan proves reads.
func TestLaunderCalls(t *testing.T) {
	for _, d := range []string{"c107c-launder-direct", "c107c-launder-recv"} {
		vpr, tr := realmRun(t, d, "v.gno")
		if !strings.Contains(vpr, "may write its argument") {
			t.Errorf("%s: no write check at the /p/ call:\n%s", d, vpr)
		}
		if len(tr.launderWrites) == 0 {
			t.Errorf("%s: no WRITES-THROUGH note", d)
		}
	}
	vpr, tr := realmRun(t, "c107c-launder_ok", "v.gno")
	if strings.Contains(vpr, "may write its argument") {
		t.Errorf("c107c-launder_ok: an own object or a read-only callee owes no check:\n%s", vpr)
	}
	if len(tr.errs) > 0 {
		t.Errorf("c107c-launder_ok: refused: %v", tr.errs)
	}
	// A foreign list passed to a stdlib function and to a read-only /p/
	// helper owes no check either: the stubs are contracted, the scan
	// proves the helper reads only.
	vpr, tr = realmRun(t, "c107c-readonly_ok", "v.gno")
	if strings.Contains(vpr, "may write its argument") {
		t.Errorf("c107c-readonly_ok: a read-only callee owes no check:\n%s", vpr)
	}
	if len(tr.errs) > 0 {
		t.Errorf("c107c-readonly_ok: refused: %v", tr.errs)
	}
	// A library result and an own allocation owe no check even when a
	// contract-less /p/ writer writes through them: neither is foreign.
	vpr, tr = realmRun(t, "c107c-libresult_ok", "v.gno")
	if strings.Contains(vpr, "may write its argument") {
		t.Errorf("c107c-libresult_ok: a library result or own object owes no check:\n%s", vpr)
	}
	if len(tr.errs) > 0 {
		t.Errorf("c107c-libresult_ok: refused: %v", tr.errs)
	}
}

// TestMayBeForeign: only a points-to cell holding ext is another realm's
// object; a library result, an own allocation, ext:fresh and an empty cell
// are not.
func TestMayBeForeign(t *testing.T) {
	for _, c := range []struct {
		name string
		cell []string
		want bool
	}{
		{"own allocation", []string{"t1"}, false},
		{"library result", []string{"t2", "call:realm_1:4:0"}, false},
		{"ext:fresh", []string{extFresh}, false},
		{"ext", []string{extObj}, true},
		{"empty", nil, false},
	} {
		if got := mayBeForeign(c.cell); got != c.want {
			t.Errorf("%s: mayBeForeign(%v) = %v, want %v", c.name, c.cell, got, c.want)
		}
	}
}

// TestLaunderSliceGuard: a slice assertion cannot read a backing array the
// frame has no permission to, so the check is guarded by permission.
func TestLaunderSliceGuard(t *testing.T) {
	_, tr := realmRun(t, "c107c-readonly_ok", "v.gno")
	var pre []string
	tr.launderCheck("glob_names()", true, "f", "names", &pre, "  ")
	want := "  assert perm(glob_names().slice_arr) > none ==> rlm(glob_names().slice_arr) == 1" +
		" // write check: a /p/ call may write its argument names: the VM rejects a write to another realm's object"
	if len(pre) != 1 || pre[0] != want {
		t.Errorf("slice check = %q, want %q", pre, want)
	}
}

var (
	declTypeRe   = regexp.MustCompile(`(?m)^\s*(?:var\s+)?([A-Za-z_]\w*): ([^,\s)]+)`)
	assertRlmRe  = regexp.MustCompile(`assert rlm\(([^)]*)\) ==`)
	guardedRlmRe = regexp.MustCompile(`==> rlm\(([^)]*)\) ==`)
)

// TestLaunderAssertionsAreRef: every write-through assertion the corpus
// emits names an operand the Viper declares as a Ref (or a slice's backing
// array), so a struct value's ADT can never reach rlm again.
func TestLaunderAssertionsAreRef(t *testing.T) {
	files := corpusExcerpts()
	for _, d := range []string{"c107c-launder-direct", "c107c-launder-recv", "c107c-launder_ok"} {
		more, _ := filepath.Glob(filepath.Join("testdata/realms", d, "*.gno"))
		files = append(files, more...)
	}
	checked, asserts := 0, 0
	for _, f := range files {
		if strings.Contains(f, string(filepath.Separator)+"realms"+string(filepath.Separator)) {
			if _, err := loadRealms(filepath.Dir(f)); err != nil {
				continue
			}
		} else {
			realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil || len(tr.errs) > 0 {
			continue
		}
		checked++
		types := map[string]string{}
		for _, m := range declTypeRe.FindAllStringSubmatch(vpr, -1) {
			types[m[1]] = m[2]
		}
		for _, m := range assertRlmRe.FindAllStringSubmatch(vpr, -1) {
			asserts++
			obj := m[1]
			base := obj
			if i := strings.IndexAny(obj, ".("); i >= 0 {
				base = obj[:i]
			}
			typ, ok := types[base]
			if !ok {
				t.Errorf("%s: cannot resolve the rlm operand %s", f, obj)
				continue
			}
			if strings.HasSuffix(obj, ".slice_arr") {
				if !strings.HasPrefix(typ, "Seq[") {
					t.Errorf("%s: rlm(%s) reads .slice_arr of %s, which is %s", f, obj, base, typ)
				}
				continue
			}
			if typ != "Ref" {
				t.Errorf("%s: rlm(%s) where %s is %s, not Ref", f, obj, base, typ)
			}
		}
		for _, m := range guardedRlmRe.FindAllStringSubmatch(vpr, -1) {
			// The permission guard reads a slice's backing array, never
			// anything else.
			if !strings.HasSuffix(m[1], ".slice_arr") {
				t.Errorf("%s: guarded rlm(%s) is not a slice's array", f, m[1])
			}
			asserts++
		}
	}
	if checked < 35 {
		t.Errorf("only %d files checked", checked)
	}
	if asserts == 0 {
		t.Error("no write-through assertion was checked; the test would be vacuous")
	}
}

// TestWriteThroughScan: the scan tells a function writing through its
// parameter from one that only reads it.
func TestWriteThroughScan(t *testing.T) {
	_, tr := realmRun(t, "c107c-launder_ok", "v.gno")
	var la *types.Package
	for _, imp := range tr.ti.pkg.Imports() {
		if strings.HasSuffix(imp.Path(), "/launderattack") {
			la = imp
		}
	}
	if la == nil {
		t.Fatal("the launderattack import is not in the type index")
	}
	for name, want := range map[string]bool{"Peek": false, "TamperDirect": true} {
		fn, _ := la.Scope().Lookup(name).(*types.Func)
		if fn == nil {
			t.Fatalf("%s is not declared", name)
		}
		if got := tr.writesThrough(fn, 0); got != want {
			t.Errorf("writesThrough(%s, 0) = %v, want %v", name, got, want)
		}
	}
	holder, _ := la.Scope().Lookup("Holder").(*types.TypeName)
	obj, _, _ := types.LookupFieldOrMethod(holder.Type(), false, la, "Tamper")
	fn, _ := obj.(*types.Func)
	if fn == nil {
		t.Fatal("Holder.Tamper is not declared")
	}
	if !tr.writesThrough(fn, 0) {
		t.Error("writesThrough(Holder.Tamper, 0) = false, want true")
	}
}
