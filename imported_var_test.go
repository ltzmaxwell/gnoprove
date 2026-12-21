package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImportedVariables: another package's variable is named by its package,
// not by what a file calls it, and stays the same only where the VM freezes it.
func TestImportedVariables(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := reexamDir(t, map[string]string{
		"gno.land/r/y/cnt":  "package cnt\n\nvar V = 0\n\nfunc Bump(cur realm) { V++ }\n",
		"gno.land/p/a/util": "package util\n\nvar V = 0\n",
		"gno.land/p/b/util": "package util\n\nvar V = 1\n",
		"gno.land/p/b/two":  "package two\n\nvar V = 2\n",
	})
	prove := func(a, b string) (string, string) {
		var paths []string
		for name, src := range map[string]string{"a.gno": a, "b.gno": b} {
			path := filepath.Join(dir, name)
			if os.Remove(path); src == "" {
				continue
			}
			if err := os.WriteFile(path, []byte("package w\n\n"+src), 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, path)
		}
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatal(err)
		}
		if bad := selfCheck(vpr); len(bad) > 0 {
			t.Errorf("broken file: %v", bad)
		}
		return vpr, strings.Join(tr.refusals(), "\n")
	}

	// Two files, two packages called util: A returns 0, so B's promise is false.
	vpr, errs := prove("import \"gno.land/p/a/util\"\n\n// @ ensures result == util.V\nfunc A() int { return util.V }\n",
		"import \"gno.land/p/b/util\"\n\n// @ ensures result == util.V\nfunc B() int { return A() }\n")
	if errs != "" || !strings.Contains(methodBlock(vpr, "A"), "ensures res0 == gno_X2Eland_p_a_util_V()") ||
		!strings.Contains(methodBlock(vpr, "B"), "ensures res0 == gno_X2Eland_p_b_util_V()") {
		t.Errorf("two packages' util.V share a name: %s\n%s\n%s", errs, methodBlock(vpr, "A"), methodBlock(vpr, "B"))
	}

	// The VM: Same returns false.
	vpr, errs = prove("import \"gno.land/r/y/cnt\"\n\n// @ ensures result\nfunc Same(cur realm) bool {\n\ta := cnt.V\n\tcnt.Bump(cross(cur))\n\treturn a == cnt.V\n}\n", "")
	if got := strings.Count(methodBlock(vpr, "Same"), ":= cnt_V()"); errs != "" || got != 2 {
		t.Errorf("two reads of another realm's variable make %d unknowns, want 2: %s\n%s", got, errs, methodBlock(vpr, "Same"))
	}

	for name, c := range map[string]struct{ src, want string }{
		"a clause over another realm's variable": {"import \"gno.land/r/y/cnt\"\n\n// @ ensures cnt.V == old(cnt.V)\nfunc Keep(cur realm) { cnt.Bump(cross(cur)) }\n", "may change it at any call"},
		"a pure function over it":                {"import \"gno.land/r/y/cnt\"\n\n// @ pure\nfunc v() int { return cnt.V }\n", "may change it at any call"},
		"an alias that is another package's name": {"import (\n\tu \"gno.land/p/a/util\"\n\tutil \"gno.land/p/b/two\"\n)\n\n// @ ensures result == util.V\nfunc A() int { return u.V }\n\nfunc Two() int { return util.V }\n",
			"`util` is this file's name for gno.land/p/b/two"},
	} {
		if _, errs := prove(c.src, ""); !strings.Contains(errs, c.want) {
			t.Errorf("%s: not refused: %q", name, errs)
		}
	}
}
