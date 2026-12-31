package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// realmRun translates one realm of a fixture, with its translator.
func realmRun(t *testing.T, dir, file string) (string, *translator) {
	t.Helper()
	return realmRunAt(t, filepath.Join("testdata/realms", dir), file)
}

func realmRunAt(t *testing.T, dir, file string) (string, *translator) {
	t.Helper()
	if _, err := loadRealms(dir); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, file)}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, tr
}

// TestCapturedCellForgotten: a literal handed to a realm leaves the frame, so
// its env is lent at the later realm call (init included, once code of ours is
// in a realm), and EXPOSED names the capture; the control's y is untouched.
func TestCapturedCellForgotten(t *testing.T) {
	for _, d := range []string{"chal-initesc", "chal-initesc-fn"} {
		vpr, tr := realmRun(t, d, "v.gno")
		run := vpr[strings.Index(vpr, "chalinitc2_Run(")-200:]
		if !strings.Contains(run, "exhale ClosureEnv(tmp0)") {
			t.Errorf("%s: the closure's env is not lent at C2.Run:\n%s", d, run[:400])
		}
		if !strings.Contains(tr.exposedLine(), "x (captured by the literal at v.gno:16, handed to chalinitc1.SetClosure)") {
			t.Errorf("%s: EXPOSED %q", d, tr.exposedLine())
		}
	}
	vpr, tr := realmRun(t, "chal-initesc_ok", "v.gno")
	if strings.Contains(vpr, "y_c") || strings.Contains(tr.exposedLine(), "y (") {
		t.Errorf("the uncaptured y is forgotten: %s", tr.exposedLine())
	}
}

// TestEscapedAddressForgotten: &x handed to a realm call is forgotten at the
// next one; &x kept in the frame is not.
func TestEscapedAddressForgotten(t *testing.T) {
	src := "// PKGPATH: gno.land/r/gnoprove/realms/addrv\npackage addrv\n\nimport \"gno.land/r/gnoprove/realms/chalinitc1\"\n\n" +
		"var seen int\n\nfunc Do(cur realm) {\n\tx := 0\n\tp := &x\n\t*p = 1\n\ty := 0\n\tq := &y\n\tchalinitc1.Keep(q)\n\tchalinitc1.SetClosure(nil)\n\tseen = x + y\n}\n"
	c1 := "// PKGPATH: gno.land/r/gnoprove/realms/chalinitc1\npackage chalinitc1\n\nvar Closure func()\n\nvar P *int\n\n" +
		"func SetClosure(f func()) {\n\tClosure = f\n}\n\nfunc Keep(p *int) {\n\tP = p\n}\n"
	dir := t.TempDir()
	write(t, filepath.Join(dir, "c.gno"), c1)
	write(t, filepath.Join(dir, "v.gno"), src)
	if _, err := loadRealms(dir); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "v.gno")}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("%v %v", err, tr.errs)
	}
	// T228: the lend forgets y's slot alone; the opaque forget (F1) forgets
	// both cells, x's too, since &x makes x not private
	lend := regexp.MustCompile(`exhale acc\((\w+)_c\.ptr_Int, tmp\d+\) // y's address left the frame`)
	if m := lend.FindAllStringSubmatch(vpr, -1); len(m) == 0 || slices.ContainsFunc(m, func(s []string) bool { return s[1] != "y" }) ||
		!strings.Contains(vpr, ") // opaque call: only private locals keep their facts") ||
		!regexp.MustCompile(`exhale acc\(y_c\.ptr_Int, held\d+\) // opaque call`).MatchString(vpr) ||
		!regexp.MustCompile(`exhale acc\(x_c\.ptr_Int, held\d+\) // opaque call`).MatchString(vpr) {
		t.Errorf("want y's slot lent, and both cells forgotten by the opaque forget:\n%s", vpr[strings.Index(vpr, "method Do("):])
	}
	if !strings.Contains(tr.exposedLine(), "y (its address, taken at v.gno:13, handed to chalinitc1.Keep)") {
		t.Errorf("EXPOSED %q", tr.exposedLine())
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestExposedSet: E by flow (a result, a store into an exposed tree, a
// subslice's backing array), Ew by type, and what of it the havoc forgets.
func TestExposedSet(t *testing.T) {
	_, tr := realmRun(t, "handout_ok", "v.gno")
	if got := tr.ewHeld([]string{"acc(Tree(glob_tree()), 1/2)", "acc(globals().glob_count)", "acc(globals().glob_tree)"}); len(got) != 1 || got[0] != "Tree(glob_tree())" {
		t.Errorf("Ew held: %v", got)
	}
	if !strings.Contains(tr.exposedLine(), "tree (returned by Ledger)") {
		t.Errorf("EXPOSED %q", tr.exposedLine())
	}
	_, tr = realmRun(t, "handout_store", "v.gno")
	if len(tr.errs) == 0 || !strings.Contains(tr.errs[0], "names box, which left the realm by stored into tree by Add") {
		t.Errorf("handout_store: %v", tr.errs)
	}
	_, tr = realmRun(t, "handout_subslice", "v.gno")
	if !strings.Contains(tr.exposedLine(), "g (returned by GetFirst)") ||
		len(tr.ewHeld([]string{quantPrefix + "(forall q: Int :: { aloc(glob_g().slice_arr, q) } 0 <= q ==> acc(aloc(glob_g().slice_arr, q).elem_Int))"})) != 1 {
		t.Errorf("subslice: %q", tr.exposedLine())
	}
	// len reads the header, a comparison the pointer: only sum reads the object
	if objs := tr.clauseObjects("len(g) == 3 && g != nil && sum(g) >= 0", nil); len(objs) != 1 || objs[0].spelled != "g" {
		t.Errorf("clause objects %v", objs)
	}
}

// TestTypeInvariantOverEw: a type invariant of the realm's own type is refused
// when an exposed object of that type reaches an Ew object it names.
func TestTypeInvariantOverEw(t *testing.T) {
	_, tr := realmRun(t, "tinv_ew", "v.gno")
	if !strings.Contains(strings.Join(tr.errs, "\n"), "names r.Tree, which left the realm by returned by Make") {
		t.Errorf("%v", tr.errs)
	}
}

// TestExposedByObject: the challenger's three holes. An alias of the tree
// (a second variable, an interface field) exposes the tree itself; a method
// value hands out its receiver; &x handed to a library call leaves the frame.
func TestExposedByObject(t *testing.T) {
	for _, d := range []string{"chal104-alias", "chal104-anyfield"} {
		_, tr := realmRun(t, d, "v.gno")
		if len(tr.errs) == 0 || !strings.Contains(tr.errs[0], "names tree, which left the realm by ") {
			t.Errorf("%s: %v", d, tr.errs)
		}
	}
	vpr, tr := realmRun(t, "chal104-methval", "v.gno")
	if !strings.Contains(vpr, "exhale acc(c_c.ctr_n") || !strings.Contains(tr.exposedLine(), "c (the receiver of the method value c.inc") {
		t.Errorf("methval: %q", tr.exposedLine())
	}
	vpr, tr = realmRun(t, "chal104-libstore", "v.gno")
	if !strings.Contains(vpr, "exhale acc(x_c.ptr_Int") || !strings.Contains(tr.exposedLine(), "x (its address, taken at v.gno:30, handed to s.m.Set)") {
		t.Errorf("libstore: %q", tr.exposedLine())
	}
}

// TestGenFindingsRefused: the generator's F1 shapes (a held object's exported
// method, an unexported method value) and F2 shapes (a literal returned
// through an own function) refuse the invariant naming the tree.
func TestGenFindingsRefused(t *testing.T) {
	for _, d := range []string{"gen-f1-getter", "gen-f1-methval", "gen-f2-capture", "gen-f2-global"} {
		_, tr := realmRun(t, d, "v.gno")
		if !strings.Contains(strings.Join(tr.errs, "\n"), "unsupported: invariant sum(tree) == total names tree") {
			t.Errorf("%s: not refused: %q", d, tr.errs)
		}
	}
}
