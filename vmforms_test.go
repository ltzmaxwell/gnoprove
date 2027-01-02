package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gnolang/gno/tm2/pkg/std"
)

// What the VM may leave without a type: the forms, and the places they stand in
// (X is the form). Every pair that the tool accepts must load on the VM, which
// must give each name and each switch the type Go gives it.
var (
	looseBools = []string{
		"a > b",
		"(a > b)",
		"!(a > b)",
		"!!(a < b)",
		"!(!(a > b))",
		"a > b && c",
		"c && a < b",
		"a > b && a < k",
		"a < b && b < k",
		"true || a > b",
		"true && a < b",
		"false || a < b",
		"a < b || false",
		"a < b && true",
		"!(a > b) && true",
		"!(a > b && a < b)",
		"!(true && a > b)",
		"!c",
		"!(c == d)",
		"(a > b) == (b < a)",
		`s == "ab"`,
		`!(s == "")`,
		"p == nil",
		"!(p != nil)",
		"!(a > b) == c",
		"c != (a > b)",
		"!(a > b) == !(b < a)",
		"c == true",
		"!(c && d)",
		"c || a > b",
	}
	looseNumbers = []string{
		"1 << k",
		"+(1 << k)",
		"-(1 << k)",
		"^(1 << k)",
		"1<<k + 1",
		"'a' << k",
		"-('a' << k)",
		"(1 << k)",
		"+(1 << k) + 1",
		"2 * (1 << k)",
		"-(1 << k) * 2",
		"(1 << k) >> 1",
		"-(1 << k) >> 1",
		"(1 << k) & 7",
		"1<<k + 1<<k",
		"-(1 << k) + n",
		"n + +(1 << k)",
		"-(+(1 << k))",
		"3",
		"-3",
		"n << k",
		"-(n << k)",
		"1 << 3",
		"-(8 >> k)",
		"len(s) << k",
		"^(2 >> k) + 9",
	}
	boolPlaces = []string{
		"x := X; switch x { case true: return 1; }; return 2",
		"x := X; switch x { case true: return 1; case false: return 3; }; return 2",
		"var x = X; switch x { case true: return 1; }; return 2",
		"var x bool = X; switch x { case true: return 1; }; return 2",
		"x := X; y := x; switch y { case true: return 1; }; return 2",
		"x, y := X, 1; switch x { case true: return y; }; return 2",
		"if x := X; x { return 1; }; return 2",
		"if x := X; x == c { return 1; }; return 2",
		"x, z := c, 1; x, w := X, 1; switch x { case true: return z + w - 1; }; return 2",
		"switch X { case true: return 1; }; return 2",
		"switch X { case false: return 1; }; return 2",
		"switch X { case c: return 1; }; return 2",
		"switch X { case d: return 1; }; return 2",
		"switch X { case a <= b: return 1; }; return 2",
		"switch X { case a >= b, false: return 1; case a <= b: return 3; }; return 2",
		"switch X { case is(a < b): return 1; }; return 2",
		"switch c { case X: return 1; }; return 2",
		"switch d { case X: return 1; }; return 2",
		"switch true { case X: return 1; }; return 2",
		"switch false { case X: return 1; }; return 2",
		"switch { case X: return 1; }; return 2",
		"switch is(c) { case X: return 1; }; return 2",
		"switch d { case X, a > b: return 1; }; return 2",
		"x := c; x = X; switch x { case true: return 1; }; return 2",
		"x := c; q := &x; *q = X; switch x { case true: return 1; }; return 2",
		"m := map[bool]int{true: 1, false: 2}; return m[X]",
		"m := map[bool]int{}; m[X] = 1; return m[true] + 2*m[false]",
		"m := map[bool]int{X: 1}; return m[true] + 2*m[false]",
		"xs := []bool{X}; switch xs[0] { case true: return 1; }; return 2",
		"xs := append([]bool{}, X); switch xs[0] { case true: return 1; }; return 2",
		"t := T{X}; switch t.f { case true: return 1; }; return 2",
		"t := T{}; t.f = X; switch t.f { case true: return 1; }; return 2",
		"switch is(X) { case true: return 1; }; return 2",
		"if (X) == c { return 1; }; return 2",
		"if c == (X) { return 1; }; return 2",
		"if (X) == (a < b) { return 1; }; return 2",
		"if (X) == true { return 1; }; return 2",
		"switch bool(X) { case true: return 1; }; return 2",
		"var x B = X; switch x { case true: return 1; }; return 2",
		"x := X; x = !x; switch x { case true: return 1; }; return 2",
		"x := X; switch !x { case true: return 1; }; return 2",
		"x := X; y := x && true; switch y { case true: return 1; }; return 2",
		"x := X; if x == c { return 1; }; return 2",
		"t := 0; for x := X; x; x = false { t++; }; return t",
		"x := X; y := c; y = x; switch y { case true: return 1; }; return 2",
		"x := X; m := map[bool]int{true: 1, false: 2}; return m[x]",
		"x := X; xs := []bool{x}; switch xs[0] { case true: return 1; }; return 2",
		"x := X; switch c { case x: return 1; }; return 2",
		"var i any = X; if _, ok := i.(bool); ok { return 1; }; return 2",
		"var i any = X; if i == any(c) { return 1; }; return 2",
		"return X",
		"x := X; _ = is(x); return 1",
	}
	numberPlaces = []string{
		"x := X; return int(x)",
		"x := X; if x < 5 { return 1; }; return 2",
		"x := X; x += 1; return int(x)",
		"x := X; return int(x + 1)",
		"x := X; x *= 2; return int(x)",
		"x := X; x++; return int(x)",
		"var x = X; x -= 2; return int(x)",
		"var x int = X; x -= 2; return x",
		"var x int64 = X; x -= 2; return int(x)",
		"x, y := X, 2; x += 1; return int(x) + y",
		"x := X; y := x; y += 3; return int(y)",
		"x := X; switch x { case 8, -8, 7, 9: return 1; }; return 2",
		"switch X { case 8, -8, 7, 9: return 1; }; return 2",
		"switch X { case 8 * n, -8 * n, 9 * n: return 1; }; return 2",
		"switch 8 * n { case X: return 1; }; return 2",
		"switch -8 * n { case X: return 1; }; return 2",
		"if (X) == 8*n { return 1; }; return 2",
		"if (X) < 8*n { return 1; }; return 2",
		"if (X) < 4 { return 1; }; return 2",
		"t := 0; for i := X; i < 12; i++ { t++; if t > 30 { return 30; }; }; return t",
		"return id(X)",
		"return X",
		"xs := []int{X}; xs[0] += 2; return xs[0]",
		"t := U{X}; t.n += 2; return t.n",
		"x := n; x = X; x += 1; return x",
		"x := n; x += X; return x",
		"m := map[int]int{8: 1, -8: 3, 9: 4}; return m[X]",
		"xs := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}; if j := X; j >= 0 && j < 12 { return xs[j]; }; return -1",
		"x := X; x = -x; return int(x)",
		"x := X; y := -x; return int(y)",
		"x := X; if x == 8 || x == -8 { return 1; }; return 2",
		"x := X; return int(x % 3)",
		"x := X; return int(x << 1)",
		"var i any = X; if _, ok := i.(int); ok { return 1; }; return 2",
		"var x int8 = 1; x <<= k; return int(x) + id(X)",
	}
)

const looseHead = `package demo

type B bool

type T struct{ f bool }

type U struct{ n int }

func is(b bool) bool { return b }
func id(n int) int   { return n }
`

func TestFormsWithoutType(t *testing.T) {
	var funcs []string
	place := regexp.MustCompile(`\bX\b`)
	add := func(forms, places []string) {
		for _, p := range places {
			for _, f := range forms {
				result := "int"
				if p == "return X" && len(forms) == len(looseBools) {
					result = "bool"
				}
				funcs = append(funcs, fmt.Sprintf("func F%d(a, b, k, n int, c, d bool, s string, p *int) %s { %s }\n", len(funcs), result, place.ReplaceAllLiteralString(p, f)))
			}
		}
	}
	add(looseBools, boolPlaces)
	add(looseNumbers, numberPlaces)
	all := len(funcs)

	without := func(bad map[int]bool) {
		var l []string
		for i, f := range funcs {
			if !bad[i+1+strings.Count(looseHead, "\n")] {
				l = append(l, f)
			}
		}
		funcs = l
	}
	source := func() string { return looseHead + strings.Join(funcs, "") }

	// Some pairs are no Go at all: 1 << k in a map of bools.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "demo.gno", source(), 0)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[int]bool{}
	conf := types.Config{Error: func(err error) { bad[fset.Position(err.(types.Error).Pos).Line] = true }}
	_, _ = conf.Check("demo", fset, []*ast.File{f}, nil)
	without(bad)
	valid := len(funcs)

	check := func() *packageCheck {
		c := checkPackage("demo.gno", []*std.MemFile{{Name: "demo.gno", Body: source()}})
		if c.info == nil || c.errs > 0 {
			t.Fatal("does not type-check")
		}
		return c
	}
	c := check()
	bad = map[int]bool{}
	for _, m := range otherOnVM(c.gofs, c.gofset, c.info, c.pkg, "demo.gno") {
		bad[m.line] = true
	}
	without(bad)
	t.Logf("%d pairs, %d are Go, %d accepted", all, valid, len(funcs))
	if valid < all*9/10 || len(funcs) < valid/2 {
		t.Error("too few pairs are left to say anything")
	}
	// The load check of a full run finds what the VM does not take; here such a
	// pair is left out, so that the types of the others can be read.
	at := regexp.MustCompile(`demo\.gno:(\d+)`)
	stopped := 0
	for ; ; stopped++ {
		why, typed := check().refusedByVM()
		if typed != "" {
			t.Errorf("accepted, yet on the VM %s", typed)
		}
		if why == "" {
			break
		}
		line := 0
		if m := at.FindStringSubmatch(why); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		if n := line - 1 - strings.Count(looseHead, "\n"); n < 0 || n >= len(funcs) || stopped > 20 {
			t.Fatal(why)
		} else {
			t.Logf("does not load: %s", funcs[n])
		}
		without(map[int]bool{line: true})
	}
	t.Logf("%d of them do not load", stopped)
}
