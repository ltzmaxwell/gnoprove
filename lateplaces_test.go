package main

import (
	"strings"
	"testing"
)

const placeHead = `package p

type T struct{ X int }
type G struct {
	In  T
	Arr [2]int
	Q   *T
}

var g T
var gg G

func set(p *T) int          { p.X = 9; return 2 }
func get(p *T) T            { return *p }
func thru(p *T) T           { return get(p) }
func anyOf(p *T) any        { return *p }
func fresh(p *T) T          { return T{p.X} }
func local(p *T) T          { t := *p; return t }
func named(p *T) (r T)      { r = *p; return }
func byVal(t T) T           { return t }
func renew(p *T) int        { *p = T{3}; return 7 }
func deep(p *T) int         { return renew(p) }
func renewG() int           { g = T{3}; return 7 }
func renewGG() int          { gg = G{}; return 7 }
func renewArr() int         { gg.Arr = [2]int{3, 3}; return 7 }
func field() int            { g.X = 3; gg.In.X = 3; gg.Arr[0] = 1; return 7 }
func other() int            { t := T{}; t = T{4}; return t.X }
func two(p *T) (int, int)   { *p = T{3}; return 7, 8 }
func num(n int) int         { return n }
func (p *G) inner() int     { p.In = T{3}; return 7 }
func (p *G) pointer() int   { p.Q = &T{3}; return 7 }

`

func checkPlaces(t *testing.T, want string, refused, allowed map[string]string) {
	t.Helper()
	for name, body := range refused {
		if _, errs := translateSrc(t, placeHead+body+"\n"); !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%s: not refused: %v", name, errs)
		}
	}
	for name, body := range allowed {
		if _, errs := translateSrc(t, placeHead+body+"\n"); strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%s: refused: %v", name, errs)
		}
	}
}

// TestLateCallResultRefused: a call's struct result may still be the one its
// argument points to, and a list copies it only once a later call has run.
func TestLateCallResultRefused(t *testing.T) {
	checkPlaces(t, "copies a struct or array only once the whole list is read", map[string]string{
		"call result":    "func F(p *T) int { a, _ := get(p), set(p); return a.X }",
		"through a call": "func F(p *T) int { a, _ := thru(p), set(p); return a.X }",
		"interface":      "func F(p *T) int { a, _ := anyOf(p), set(p); return a.(T).X }",
		"asserted":       "func F(p *T) int { a, _ := any(*p).(T), set(p); return a.X }",
		"argument":       "func h(a T, n int) int { return a.X }\nfunc F(p *T) int { return h(get(p), set(p)) }",
		"returned":       "func F(p *T) (T, int) { return get(p), set(p) }",
		"compared":       "func mk(p *T) T { p.X = 9; return T{1} }\nfunc F(p *T) bool { return get(p) == mk(p) }",
		"switched":       "func mk(p *T) T { p.X = 9; return T{1} }\nfunc F(p *T) int { switch get(p) { case mk(p): return 1 }; return 2 }",
		"var list":       "func F(p *T) int { var a, _ = *p, set(p); return a.X }",
		"var call":       "func F(p *T) int { var a, _ = get(p), set(p); return a.X }",
		"map key":        "func F(p *T) int { m := map[T]int{}; m[*p] = set(p); return m[T{1}] }",
		"map key call":   "func F(p *T) int { m := map[T]int{}; m[get(p)] = set(p); return m[T{1}] }",
		"map key op":     "func F(p *T) int { m := map[T]int{}; m[*p] += set(p); return m[T{1}] }",
		"map literal":    "func F(p *T) int { m := map[T]int{*p: set(p)}; return m[T{1}] }",
		"slice literal":  "func mk(p *T) T { p.X = 9; return T{1} }\nfunc F(p *T) int { s := []T{get(p), mk(p)}; return s[0].X }",
	}, map[string]string{
		"new value":   "func F(p *T) int { a, _ := fresh(p), set(p); return a.X }",
		"own local":   "func F(p *T) int { a, _ := local(p), set(p); return a.X }",
		"named":       "func F(p *T) int { a, _ := named(p), set(p); return a.X }",
		"parameter":   "func F(p *T) int { a, _ := byVal(*p), set(p); return a.X }",
		"no later":    "func F(p *T) int { a, _ := set(p), get(p); return a }",
		"map key new": "func F(p *T) int { m := map[T]int{}; m[T{p.X}] = set(p); return m[T{1}] }",
		"number":      "func F(p *T) int { var a, _ = p.X, set(p); return a }",
	})
}

// TestSharedReturnRefused: what a function returns is copied by its caller,
// after its deferred calls.
func TestSharedReturnRefused(t *testing.T) {
	checkPlaces(t, "from a function with a defer", map[string]string{
		"global":        "func F() T { defer func() { g.X = 0 }(); return g }",
		"pointer":       "func F(p *T) T { defer set(p); return *p }",
		"call":          "func F(p *T) T { defer set(p); return get(p) }",
		"named":         "func F() (r T) { defer func() { r.X = 9 }(); return g }",
		"interface":     "func F(p *T) any { defer set(p); return *p }",
		"held local":    "func F() T { t := T{1}; defer func() { t.X = 9 }(); return t }",
		"second result": "func F(p *T) (int, T) { defer set(p); return 1, *p }",
	}, map[string]string{
		"no defer":     "func F() T { return g }",
		"number":       "func F() int { defer func() { g.X = 0 }(); return g.X }",
		"new value":    "func F() T { defer func() { g.X = 0 }(); return T{g.X} }",
		"copied":       "func F() T { t := g; defer func() { g.X = 0 }(); return t }",
		"itself":       "func F() (r T) { defer func() { r.X = 9 }(); r = g; return r }",
		"in a literal": "func F() T { f := func() { defer set(&g) }; f(); return g }",
	})
}

// TestStaleTargetRefused: a store into a part of a struct lands in the struct
// that stood there before the right side ran.
func TestStaleTargetRefused(t *testing.T) {
	checkPlaces(t, "then stores into the old one", map[string]string{
		"local":         "func F() int { t := T{1}; t.X = renew(&t); return t.X }",
		"through":       "func F() int { t := T{1}; t.X = deep(&t); return t.X }",
		"global":        "func F() int { g.X = renewG(); return g.X }",
		"whole holder":  "func F() int { gg.In.X = renewGG(); return gg.In.X }",
		"method":        "func F(p *G) int { p.In.X = p.inner(); return p.In.X }",
		"op":            "func F(p *G) int { p.In.X += p.inner(); return p.In.X }",
		"whole field":   "func F() int { gg.In = T{renewGG()}; return gg.In.X }",
		"promoted":      "type E struct{ T }\nfunc renewE(e *E) int { *e = E{T{5}}; return 7 }\nfunc F(e *E) int { e.X = renewE(e); return e.X }",
		"array":         "func F() int { gg.Arr[0] = renewArr(); return gg.Arr[0] }",
		"index":         "func F() int { gg.Arr[renewArr()] = 1; return gg.Arr[0] }",
		"several":       "func F() int { t := T{1}; b := 0; t.X, b = two(&t); return t.X + b }",
		"list":          "func F() int { t := T{1}; x := 0; x, t.X = renew(&t), 5; return t.X + x }",
		"literal":       "func F() int { t := T{1}; f := func() int { t = T{3}; return 7 }; t.X = f(); return t.X }",
		"slice element": "func F(s []T) int { f := func() int { s[0] = T{3}; return 7 }; s[0].X = f(); return s[0].X }",
		"copy":          "func h(s []T) int { copy(s, []T{{3}}); return 7 }\nfunc F(s []T) int { s[0].X = h(s); return s[0].X }",
		"append":        "func h(s []T) int { s = append(s[:0], T{3}); return 7 }\nfunc F(s []T) int { s[0].X = h(s); return s[0].X }",
		"handed over":   "type I interface{ Do(p *T) int }\nfunc F(i I) int { t := T{1}; t.X = i.Do(&t); return t.X }",
		"comes back":    "type I interface{ Do() int }\nfunc F(i I) int { g.X = i.Do(); return g.X }",
	}, map[string]string{
		"field only":    "func F() int { g.X = field(); gg.In.X = field(); gg.Arr[0] = field(); return g.X }",
		"other struct":  "func F() int { g.X = other(); return g.X }",
		"no call":       "func F() int { g.X = 1; return g.X }",
		"plain call":    "func F() int { g.X = num(3); return g.X }",
		"pointer":       "func F(p *T) int { p.X = renew(p); return p.X }",
		"own local":     "func F() int { t := T{1}; t.X = renewG(); return t.X }",
		"pointer field": "func F(p *G) int { p.Q.X = p.pointer(); return p.Q.X }",
		"whole value":   "func F(p *G) int { p.In = T{p.inner()}; return p.In.X }",
	})
}

// TestTargetKeepsOldPointer: `g.X = renew()` stores where the pointer g led
// before the call, though renew gives g another.
func TestTargetKeepsOldPointer(t *testing.T) {
	const head = "package p\n\ntype N struct {\n\tX int\n\tNext *N\n}\n\nvar g = &N{X: 1}\n\n" +
		"// @ requires owns(p.Next)\n// @ ensures owns(p.Next)\nfunc (p *N) link(q *N) int { p.Next = q; return 2 }\n\n"
	for name, c := range map[string][2]string{
		"path":       {"// @ requires owns(p.Next) && owns(p.Next.X)\nfunc F(p, q *N) { p.Next.X = p.link(q) }\n", "p.N_Next.N_X :="},
		"path op":    {"// @ requires owns(p.Next) && owns(p.Next.X)\nfunc F(p, q *N) { p.Next.X += p.link(q) }\n", "p.N_Next.N_X :="},
		"held local": {"func swap(pp **N, q *N) int { *pp = q; return 2 }\nfunc F(a, b *N) { p := a; p.X = swap(&p, b) }\n", ".N_X := p"},
	} {
		got, errs := translateSrc(t, head+c[0])
		if len(errs) > 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
		if strings.Contains(got, c[1]) {
			t.Errorf("%s: the store still reads the path after the call:\n%s", name, got)
		}
	}
}
