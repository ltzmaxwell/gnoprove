package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRangeDestructorGuard translates a range over a slice field of a
// struct VALUE. Its subject is an ADT destructor, which perm()/acc() cannot
// hold, so the loop permission must be skipped; without that guard the
// emitted Viper carries a permission on a part of a value.
func TestRangeDestructorGuard(t *testing.T) {
	const src = `package p

type T struct{ S []int }

func RangeField(t T) int {
	n := 0
	for _, v := range t.S {
		n += v
	}
	return n
}
`
	path := filepath.Join(t.TempDir(), "guard.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	for _, bad := range []string{
		"perm(t.T_v_S.slice_off)",
		"acc(t.T_v_S.slice_off",
		"aloc(t.T_v_S.slice_arr, q",
	} {
		if strings.Contains(vpr, bad) {
			t.Errorf("a slice field of a struct value is an ADT destructor, not a location; the loop permission must not name it, found %q", bad)
		}
	}
}

// TestRangeMapIndexScope: the subject is evaluated once into a temp before the
// loop, so the loop permission is keyed on that temp and every case carries it,
// whatever the subject expression was.
func TestRangeMapIndexScope(t *testing.T) {
	cases := []struct {
		name string
		body string
		perm bool
	}{
		{"chain", "for _, v := range m[\"a\"][0] {\n\t\tn += v\n\t}", true},
		{"make", "for _, v := range make([]int, mi[\"k\"]) {\n\t\tn += v\n\t}", true},
		{"lit", "for _, v := range []int{mi[\"k\"], 1} {\n\t\tn += v\n\t}", true},
		{"namedlit", "for _, v := range (Ints{mi[\"k\"], 1}) {\n\t\tn += v\n\t}", true},
		{"arrlit", "for _, v := range ss[[2]int{mi[\"k\"], 0}[0]] {\n\t\tn += len(v)\n\t}", true},
		{"structlit", "for _, v := range ss[S{I: mi[\"k\"]}.I] {\n\t\tn += len(v)\n\t}", true},
		{"maplit", "for _, v := range ss[len(map[int]int{0: mi[\"k\"]})] {\n\t\tn += len(v)\n\t}", true},
		{"ptrlit", "for _, v := range ss[(&S{A: [2]int{mi[\"k\"], 0}}).A[0]] {\n\t\tn += len(v)\n\t}", true},
		{"elem", "for _, v := range ss[0] {\n\t\tn += len(v)\n\t}", true},
		{"elemadd", "for _, v := range ss[mi[\"k\"]+g(1)] {\n\t\tn += len(v)\n\t}", true},
		{"elemneg", "for _, v := range ss[-(mi[\"k\"]+g(1))] {\n\t\tn += len(v)\n\t}", true},
		{"arrlenpf", "for _, v := range ss[len([2]int{mi[\"k\"], pf(1)})] {\n\t\tn += len(v)\n\t}", true},
		{"arrleng", "for _, v := range ss[len([2]int{mi[\"k\"], g(1)})] {\n\t\tn += len(v)\n\t}", true},
		{"convert", "for _, v := range []int(ms[\"a\"]) {\n\t\tn += v\n\t}", true},
		{"idxadd", "for _, v := range s[mi[\"k\"]+1] {\n\t\tn += v\n\t}", true},
		{"idxneg", "for _, v := range s[-mi[\"k\"]] {\n\t\tn += v\n\t}", true},
		{"idxlen", "for _, v := range s[len(ms[\"k\"])] {\n\t\tn += v\n\t}", true},
		{"idxpure", "for _, v := range s[pf(mi[\"k\"])] {\n\t\tn += v\n\t}", true},
	}
	for _, c := range cases {
		src := "package p\n\ntype S struct{ I int; A [2]int }\n\ntype Ints []int\n\n// @ pure\nfunc pf(x int) int { return x }\n\nfunc g(x int) int { return x }\n\nfunc F(m map[string][][]int, mi map[string]int, ms map[string][]int, s [][]int, ss [][][]int) int {\n\tn := 0\n\t" + c.body + "\n\treturn n\n}\n"
		path := filepath.Join(t.TempDir(), "scope.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, _, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatalf("%s: translate: %v", c.name, err)
		}
		if got := strings.Contains(vpr, ": Perm"); got != c.perm {
			t.Errorf("%s: loop permission carried = %v, want %v", c.name, got, c.perm)
		}
	}
}

// TestWholeAssignOverHeldPart: a whole struct or array assigned gives the
// variable a new one, wherever the assignment stands.
func TestWholeAssignOverHeldPart(t *testing.T) {
	for body, bad := range map[string]bool{
		"func F() (r int) {\n\tt := T{1, 2}\n\tp := &t.X\n\tdefer func() { r = *p }()\n\tdefer func() { t = T{5, 6} }()\n\treturn 0\n}":             true,
		"func F() (r int) {\n\ta := [2]int{1, 2}\n\ts := a[:]\n\tdefer func() { r = s[0] }()\n\tdefer func() { a = [2]int{5, 6} }()\n\treturn 0\n}": true,
		"func F() (r int) {\n\ta := [2]int{1, 2}\n\tdefer func() {\n\t\ts := a[:]\n\t\ta = [2]int{5, 6}\n\t\tr = s[0]\n\t}()\n\treturn 0\n}":        true,
		"func F() (r T) {\n\tp := &r.X\n\tdefer func() { *p = 7 }()\n\treturn T{5, 6}\n}":                                                           true,
		"func F() int {\n\ta := [2]int{1, 2}\n\ts := a[:]\n\tfor _, a = range [][2]int{{5, 6}} {\n\t}\n\treturn s[0]\n}":                            true,
		"func F() (r T) {\n\tp := &r.X\n\tdefer func() { *p = 7 }()\n\treturn\n}":                                                                   false,
		"func F() (r T) {\n\tp := &r\n\tdefer func() { p.X = 7 }()\n\treturn T{5, 6}\n}":                                                            false,
		"func F() T {\n\tt := T{1, 2}\n\tp := &t.X\n\t*p = 5\n\treturn t\n}":                                                                        false,
	} {
		_, errs := translateSrc(t, "package p\n\ntype T struct{ X, Y int }\n\n"+body+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "assigning a whole "); got != bad || !bad && len(errs) > 0 {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, body)
		}
	}
}
