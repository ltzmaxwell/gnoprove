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
	paramDeclRe  = regexp.MustCompile(`(?m)^method [A-Za-z0-9_]+\(([^)]*)\)`)
	guardedRlmRe = regexp.MustCompile(`(?m)^\s*(?:assert|assume) (.*) ==> rlm\(([^)]*)\) ==`)
)

// guardNamesSlice reports whether the guard reads obj as a slice on the same
// line: obj.slice_len, .slice_cap or .slice_arr, with obj as a whole operand.
// An unanchored read of some other name (p matching tmp.slice_arr) is not a
// guard for obj.
func guardNamesSlice(guard, obj string) bool {
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_.])` + regexp.QuoteMeta(obj) + `\.slice_(?:len|cap|arr)([^A-Za-z0-9_]|$)`)
	return re.MatchString(guard)
}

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
		realmDir := ""
		if strings.Contains(f, string(filepath.Separator)+"realms"+string(filepath.Separator)) {
			realmDir = filepath.Dir(f)
		}
		res := cachedTranslate(realmDir, f)
		if res.err != nil || len(res.errs) > 0 {
			continue
		}
		checked++
		// Resolve parameter and local types per Viper method so a parameter
		// named `g: Obj_v` in one method does not shadow `g: Ref` in another.
		blocks := strings.Split("\n"+res.vpr, "\nmethod ")
		baseTypes := map[string]string{}
		for _, m := range declTypeRe.FindAllStringSubmatch(blocks[0], -1) {
			baseTypes[m[1]] = m[2]
		}
		for bi, blk := range blocks {
			if bi > 0 {
				blk = "method " + blk
			}
			types := map[string]string{}
			for k, v := range baseTypes {
				types[k] = v
			}
			for _, m := range declTypeRe.FindAllStringSubmatch(blk, -1) {
				types[m[1]] = m[2]
			}
			for _, m := range paramDeclRe.FindAllStringSubmatch(blk, -1) {
				for _, p := range splitParams(m[1]) {
					name, typ, ok := strings.Cut(strings.TrimSpace(p), ":")
					if ok {
						types[strings.TrimSpace(name)] = strings.TrimSpace(typ)
					}
				}
			}
			for _, m := range assertRlmRe.FindAllStringSubmatch(blk, -1) {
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
		}
		for _, m := range guardedRlmRe.FindAllStringSubmatch(res.vpr, -1) {
			// The guard must read the same slice on the same line, as
			// sliceWriteCheck emits it; a guarded rlm is never checked by
			// an unrelated .slice_* elsewhere in the file (T325 A240).
			// delete(m, k) emits a nil-map guard (m != null) ==> rlm(m) == 1.
			g := strings.TrimSpace(m[1])
			nilGuard := g == "("+m[2]+" != null)" || g == m[2]+" != null"
			if !strings.HasSuffix(m[2], ".slice_arr") && !guardNamesSlice(m[1], m[2]) && !nilGuard {
				t.Errorf("%s: guarded rlm(%s) does not read %s.slice_len/.slice_cap in its guard %q", f, m[2], m[2], m[1])
			}
			asserts++
		}
	}
	minChecked := 5
	if wantCorpus() {
		minChecked = 35
	}
	if checked < minChecked {
		t.Errorf("only %d files checked (want >= %d)", checked, minChecked)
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
		if got := tr.mayWrite(fn, []int{0}, false, true); got != want {
			t.Errorf("mayWrite(%s, 0) = %v, want %v", name, got, want)
		}
	}
	holder, _ := la.Scope().Lookup("Holder").(*types.TypeName)
	obj, _, _ := types.LookupFieldOrMethod(holder.Type(), false, la, "Tamper")
	fn, _ := obj.(*types.Func)
	if fn == nil {
		t.Fatal("Holder.Tamper is not declared")
	}
	if !tr.mayWrite(fn, []int{0}, false, true) {
		t.Error("mayWrite(Holder.Tamper, 0) = false, want true")
	}
}
