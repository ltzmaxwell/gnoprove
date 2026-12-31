package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"
)

// TestVMTypes: the types the VM gives and Go does not.
func TestVMTypes(t *testing.T) {
	const flag, pair = "type Flag bool\n\n", "type Pair [2]int\n\nfunc two() (Pair, error) { return Pair{}, nil }\n\nfunc raw() ([2]int, error) { return [2]int{}, nil }\n\n"
	for src, want := range map[string]string{
		flag + "func F(x int) Flag { return x > 2 }":                                 "the comparison x > 2 put where a Flag goes",
		flag + "func F(f Flag, x int) bool { return f == (x > 2) }":                  "the comparison x > 2 put where a Flag goes",
		flag + "func F(m map[Flag]int, x int) int { return m[x > 2] }":               "the comparison x > 2 put where a Flag goes",
		flag + "func F(x int) Flag { return Flag(x > 2) }":                           "",
		flag + "func F(x int) Flag { var f Flag = x > 2; return f }":                 "",
		flag + "func F(x int) bool { return x > 2 }":                                 "",
		pair + "func F(m map[int][2]int) Pair { var p Pair; p, _ = m[1]; return p }": "taken from several values at once",
		pair + "func F() (Pair, error) { return raw() }":                             "taken from several values at once",
		pair + "func F(m map[int][2]int) Pair { var p Pair; p = m[1]; return p }":    "",
		pair + "func F() (Pair, error) { return two() }":                             "",
		"func F(n int) bool { return 1<<n > 0 }":                                     "1 << n > 0 is unsupported",
		"func F(n int) int { switch 1 << n { case 0: return 1 }; return 0 }":         "a switch on 1 << n is unsupported",
		"func F(n int) bool { return 1<<n == 0 }":                                    "",
		"func F(n int) bool { return 'a'<<n == 0 }":                                  "'a' << n == 0 is unsupported",
		"func F(n int) bool { return 1<<n+1 == 0 }":                                  "1 << n + 1 == 0 is unsupported",
		"func F(n int) bool { return int(1<<n) > 0 }":                                "",
		"func F(n int) bool { x := 1 << n; return x > 0 }":                           "",
	} {
		refusedWith(t, want, src, nil)
	}
}

// TestRuleNames: a name in a rule that could mean two things is refused.
func TestRuleNames(t *testing.T) {
	for src, want := range map[string]string{
		"const lim = 10\n\nfunc F() int {\n\tconst lim = 3\n\t// @ assert lim == 10\n\treturn lim\n}":                                           "both declare lim",
		"const lim = 10\n\nfunc F() int {\n\tconst lim = 3\n\tg := func() int {\n\t\t// @ assert lim == 10\n\t\treturn 1\n\t}\n\treturn g()\n}": "both declare lim",
		"func F() int {\n\tconst lim = 3\n\t// @ assert lim == 3\n\treturn lim\n}":                                                              "",
		"func F() int {\n\tMaxInt64 := 5\n\t// @ assert MaxInt64 > 100\n\treturn MaxInt64\n}":                                                   "MaxInt64 is a word of the contract language",
		"func F() int {\n\tMaxInt64 := 5\n\treturn MaxInt64\n}":                                                                                 "",
		"func G() (int, int) {\n\tresult2 := 7\n\t// @ assert result2 == 3\n\treturn 1, result2\n}":                                             "result2 is a word of the contract language",
		"func A(n int) int { return n }; func B(n int) int { return n }":                                                                        "B begins on the line where another declaration ends",
		"// @ Ensures result == 8\nfunc F() int { return 7 }":                                                                                   "no contract line begins with `Ensures`",
		"// @ nopanik\n// @ ensures result == 7\nfunc F() int { return 7 }":                                                                     "no contract line begins with `nopanik`",
		"// @alice wrote this\nfunc F() int { return 7 }":                                                                                       "would go on with the clause above it",
	} {
		refusedWith(t, want, src, nil)
	}
}

// TestSwallowedPanic: code that stops a panic of this package goes on with
// what was half written.
func TestSwallowedPanic(t *testing.T) {
	const head = "// @ invariant total == 0\nvar total int\n\ntype R interface{ Run() }\n\nfunc Set() {\n\ttotal = 5\n\tpanic(\"x\")\n}\n\n"
	const whole = "// @ invariant total >= 0\nvar total int\n\ntype R interface{ Run() }\n\nfunc Set() {\n\ttotal = 5\n}\n\n"
	for src, want := range map[string]string{
		"func F(f func()) int { defer f(); return 1 }":                                            "defer f is unsupported",
		"func F(f func()) int { defer func() { f() }(); return 1 }":                               "",
		head + "func Do(r R) { r.Run() }":                                                         "it may run Set, stop its panic at line",
		head + "func Do(f func(func()), g func()) { f(g) }":                                       "it may run Set, stop its panic at line",
		head + "func Do(f func(address), a address) { f(a) }":                                     "",
		head + "func Do(f func(error), e error) { f(e) }":                                         "it may run Set, stop its panic at line",
		head + "type A address\n\nfunc (a A) Run() { Set() }\n\nfunc Do(f func(A), a A) { f(a) }": "it may run Set, stop its panic at line",
		head + "func Do() int { return 1 }":                                                       "",
		whole + "func Do(r R) { r.Run() }":                                                        "",
	} {
		refusedWith(t, want, src, nil)
	}
}

// A predicate or a method value that says what a field holds is not given
// back by a call nobody knows; one that only owns the field is.
func TestClaimsAcrossACall(t *testing.T) {
	const src = `package a

type T struct{ n int }

type I interface{ Go() }

/*@
predicate Own(t *T) { acc(t.n) }
predicate Good(t *T) { acc(t.n) && t.n == 0 }
predicate Deep(t *T) { Good(t) }

contract Zero() int
  requires acc(self.n) && SAYS
  ensures  acc(self.n) && SAYS
@*/

// @ requires f is Zero
// @ ensures true
func call(i I, f func() int) {
	i.Go()
	f()
}

// @ requires acc(t.n) && t.n == 0
// @ ensures acc(t.n) && t.n == 0
func (t *T) Get() int { return t.n }

func (t *T) Set(n int) { t.n = n }

// @ ensures true
func R(i I) {
	t := &T{}
	call(i, t.Get)
}
`
	for says, want := range map[string]bool{"self.n == 0": true, "true": false} {
		vpr, _ := translateOneBlind(t, strings.ReplaceAll(src, "SAYS", says))
		if got := strings.Contains(vpr, "closureTag(opq_q0) != 1 ==> acc("); got != want {
			t.Errorf("%s: method value kept back=%v, want %v", says, got, want)
		}
		// The caller still gets the receiver's fields back, at any value.
		if got := strings.Contains(vpr, "==> acc(fval.mv1_self, 1/2) && acc(fval.mv1_self.T_n))\n}") && strings.Contains(vpr, "unfold ClosureOwn("); got != want {
			t.Errorf("%s: fields given back alone=%v, want %v", says, got, want)
		}
		for name, claims := range map[string]bool{"Own": false, "Good": true, "Deep": true} {
			if got := !strings.Contains(vpr, "} acc("+name+"(opq_q0), old["); got != claims {
				t.Errorf("%s: kept back=%v, want %v", name, got, claims)
			}
		}
	}
}

// A field nothing sets after its struct is built stays what it is, so a
// predicate that says what it holds survives a call to unknown code.
func TestClaimsOnAFixedField(t *testing.T) {
	const src = `// PKGPATH: gno.land/r/x/a
package a

type tt struct{ n int }

type I interface{ Go() }

/*@
predicate Good(t *tt) { acc(t.n) && t.n == 0 }
@*/

func other(t *tt) { EDIT }

// @ requires acc(Good(t))
// @ ensures true
func run(i I, t *tt) { i.Go() }
`
	for edit, want := range map[string]bool{"_ = t.n": true, "t.n = 1": false} {
		vpr, _ := translateOneBlind(t, strings.ReplaceAll(src, "EDIT", edit))
		if got := strings.Contains(vpr, "} acc(Good(opq_q0), old["); got != want {
			t.Errorf("%s: given back=%v, want %v", edit, got, want)
		}
	}
}

func TestSetFields(t *testing.T) {
	const src = `package a

type In struct{ k int }

func (i *In) Bump()    { _ = i }
func (i In) Read() int { return i.k }

type T struct {
	n   int
	in  In
	arr [2]int
	ptr *In
}

type Twin T

type E struct{ T }

type D struct{ In }

func other(t, u *T, e *E, d *D, ts []T, v T) {
	EDIT
}
`
	for edit, want := range map[string]string{
		"_ = t.n":                        "",
		"_ = &T{n: 1}":                   "",
		"t.in.Read()":                    "",
		"d.Read()":                       "",
		"t.ptr.Bump()":                   "",
		"w := *t; _ = w.n":               "",
		"for _, w := range ts { _ = w }": "",
		"t.ptr.k = 1":                    "k",
		"t.ptr = nil":                    "ptr",
		"t.n = 1":                        "n",
		"t.n++":                          "n",
		"(*t).n += 2":                    "n",
		"e.n = 1":                        "T n",
		"p := &t.n; _ = p":               "n",
		"for t.n = range ts {}":          "n",
		"t.in.Bump()":                    "in k",
		"f := t.in.Bump; _ = f":          "in k",
		"d.Bump()":                       "In",
		"t.in.k = 1":                     "in k",
		"t.arr[0] = 1":                   "arr",
		"s := t.arr[:]; _ = s":           "arr",
		"*t = *u":                        "arr in k n ptr",
		"v = *u":                         "arr in k n ptr",
		"p := &v; _ = p":                 "arr in k n ptr",
		"ts[0] = T{}":                    "arr in k n ptr",
		"for _, *t = range ts {}":        "arr in k n ptr",
		"_ = append(ts[:0], T{})":        "arr in k n ptr",
		"_, _ = len(ts), cap(ts)":        "",
		"clear(ts)":                      "arr in k n ptr",
		"copy(ts, ts[1:])":               "arr in k n ptr",
		"p := (*Twin)(t); _ = p":         "arr in k n ptr",
		"e.T = T{}":                      "T arr in k n ptr",
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "a.gno", strings.ReplaceAll(src, "EDIT", edit), 0)
		if err != nil {
			t.Fatal(edit, err)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
			Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
		if _, err := new(types.Config).Check("a", fset, []*ast.File{f}, info); err != nil {
			t.Fatal(edit, err)
		}
		set := map[types.Object]bool{}
		noteSet([]*ast.File{f}, info, set)
		var got []string
		for o := range set {
			got = append(got, o.Name())
		}
		slices.Sort(got)
		if g := strings.Join(got, " "); g != want {
			t.Errorf("%s: set %q, want %q", edit, g, want)
		}
	}
}
