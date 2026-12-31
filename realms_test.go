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

// TestForeignConversionRefused: a pointer conversion to another type is
// refused where it stands, and so is a package that does one.
func TestForeignConversionRefused(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"a.gno", "converting a *pun.Immutable to *Tamper is unsupported"},
		{"b.gno", "unsupported: Convert may run the conversion to (*Tamper) at gno.land/p/c107b/pun/pun.gno"},
	} {
		_, tr := realmRun(t, "c107b-cut", c.file)
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s errs = %q, want %q", c.file, got, c.want)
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

// TestMakingAnotherRealmsType: the ways to make a value of a type another realm
// declares; the VM stops those that allocate or convert to it.
func TestMakingAnotherRealmsType(t *testing.T) {
	const oth = "// PKGPATH: gno.land/r/demo/oth\npackage oth\n\ntype T struct{ N int }\n\ntype I interface{ M() int }\n\ntype A any\n\ntype PT *T\n\ntype L []int\n\ntype MM map[string]int\n\ntype Level int\n\ntype Fn func()\n"
	for expr, bad := range map[string]bool{
		"oth.T{}": true, "&oth.T{N: 1}": true, "oth.L{1}": true, "oth.MM{}": true,
		"new(oth.T)": true, "new(oth.Level)": true, "new(oth.L)": true,
		"make(oth.L, 1)": true, "make(oth.MM)": true,
		"oth.I(u)": true, "oth.A(u)": true, "oth.PT(nil)": true, "oth.L(xs)": true, "oth.MM(m)": true,
		"oth.Level(3)": false, "[]oth.Level{1}": false, "map[string]oth.Level{}": false, "make([]oth.T, 1)": false,
		"new([]oth.Level)": false, "[]int{1}": false, "new(U)": false,
	} {
		_, tr := runTempRealms(t, map[string]string{
			"oth.gno": oth,
			"w.gno": "// PKGPATH: gno.land/r/demo/mak\npackage mak\n\nimport \"gno.land/r/demo/oth\"\n\nvar seen oth.Level\n\ntype U struct{ n int }\n\nfunc (u *U) M() int { return 1 }\n\n" +
				"func F() {\n\tu, xs, m := &U{}, []int{1}, map[string]int{}\n\t_, _, _ = u, xs, m\n\tz := " + expr + "\n\t_ = z\n}\n",
		}, "w.gno")
		if got := strings.Contains(strings.Join(tr.errs, "\n"), "a type of another realm"); got != bad {
			t.Errorf("%s: refused %v, want %v: %v", expr, got, bad, tr.errs)
		}
	}
}
