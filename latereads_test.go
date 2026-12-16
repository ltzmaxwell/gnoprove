package main

import (
	"strings"
	"testing"
)

const lateHead = `package p

type S struct{ n, m int }

func (s *S) set(v int) int { s.n = v; return v }
func (s S) get() int       { return s.n }

func two(v int) (int, bool) { return v, true }
func of(s S, _ int) int     { return s.n }
func other() int            { return 1 }

`

// TestLateReadRefused: a struct or array read before a call that may change
// it, in one list, is copied by the VM only after that call.
func TestLateReadRefused(t *testing.T) {
	for name, body := range map[string]string{
		"return":         "func F(a *S) (S, int) { return *a, a.set(1) }\n",
		"argument":       "func F() int { a := S{1, 0}; return of(a, a.set(1)) }\n",
		"converted":      "func F() int { a := S{1, 0}; return of(S(a), a.set(1)) }\n",
		"assignment":     "func F() int { a := S{1, 0}; b, c := a, a.set(1); _ = c; return b.n }\n",
		"slice literal":  "func F() int { a := S{1, 0}; l := []S{a, {a.set(1), 0}}; return l[0].n }\n",
		"struct literal": "type W struct { in S; k int }\n\nfunc F() int { a := S{1, 0}; w := W{a, a.set(1)}; return w.in.n }\n",
		"comparison":     "func F() bool { a := S{1, 0}; return a == S{a.set(1), 0} }\n",
		"switch":         "func F() int { a := S{1, 0}; switch a { case S{a.set(1), 0}: return 1 }; return 0 }\n",
		"append":         "func F() int { a := S{1, 0}; l := append([]S{}, a, S{a.set(1), 0}); return l[0].n }\n",
		"new struct":     "type W struct { in S; k int }\n\nfunc F() int { a := S{1, 0}; w := &W{a, a.set(1)}; return w.in.n }\n",
		"earlier alias":  "func F() int { a := S{1, 0}; p := &a; return of(a, p.set(1)) }\n",
	} {
		if _, errs := translateSrc(t, lateHead+body); !strings.Contains(strings.Join(errs, "\n"), "copies a struct or array only once the whole list is read") {
			t.Errorf("%s: not refused: %v", name, errs)
		}
	}
	for name, body := range map[string]string{
		"own line":       "func F(a *S) (S, int) { b := *a; n := a.set(1); return b, n }\n",
		"never held":     "func F() int { a := S{1, 0}; return of(a, other()) }\n",
		"value receiver": "func F() int { a := S{1, 0}; return of(a, a.get()) }\n",
		"number":         "func F() (int, int) { a := S{1, 0}; return a.n, a.set(1) }\n",
		"call first":     "func F() (int, S) { a := S{1, 0}; return a.set(1), a }\n",
	} {
		if _, errs := translateSrc(t, lateHead+body); len(errs) > 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
	}
}

// TestHeldRedefineRefused: `:=` on a name already in scope makes a new
// variable on the VM, which an earlier pointer or literal does not see.
func TestHeldRedefineRefused(t *testing.T) {
	for name, body := range map[string]string{
		"pointer":      "func F() int { a := 0; p := &a; a, ok := two(7); _, _ = ok, a; return *p }\n",
		"pair":         "func F() int { a := 0; p := &a; a, b := 2, 3; _, _ = a, b; return *p }\n",
		"deferred":     "func F() (r int) { a := 1; defer func() { r = a }(); a, b := 2, 3; _, _ = a, b; return 0 }\n",
		"named result": "func F() (r int) { defer func() { r += 10 }(); r, ok := two(5); _ = ok; return r }\n",
		"parameter":    "func F(v int) int { p := &v; v, ok := two(9); _, _ = ok, v; return *p }\n",
		"method":       "func F() int { s := S{1, 0}; s.set(2); s, k := S{9, 0}, 1; _ = k; return s.n }\n",
	} {
		if _, errs := translateSrc(t, lateHead+body); !strings.Contains(strings.Join(errs, "\n"), "the Gno VM makes a new variable") {
			t.Errorf("%s: not refused: %v", name, errs)
		}
	}
	for name, body := range map[string]string{
		"nothing holds it": "func F() int { a, ok := two(1); b, ok := two(2); _ = ok; return a + b }\n",
		"held afterwards":  "func F() int { a := 0; a, ok := two(7); _ = ok; p := &a; return *p }\n",
		"plain assignment": "func F() int { a := 0; p := &a; var ok bool; a, ok = two(7); _ = ok; return *p }\n",
		"inner scope":      "func F() int { a := 0; p := &a; if true { a, ok := two(7); _, _ = ok, a }; return *p }\n",
	} {
		if _, errs := translateSrc(t, lateHead+body); len(errs) > 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
	}
}

// TestMethodValueReceiver: the VM keeps what a value-receiver method does to
// its receiver from one call of the method value to the next.
func TestMethodValueReceiver(t *testing.T) {
	const src = "package p\n\ntype Fee struct{ left int }\n\n/*@\ncontract Quote(d int) int\n  requires d >= 0\n  ensures  result >= d\n@*/\n\n" +
		"// @ requires f.left >= 0 && d >= 0\n// @ ensures result >= d\nfunc (f Fee) Charge(d int) int {\n\tr := f.left + d\n\t%s\n\treturn r\n}\n\n" +
		"// @ requires cb is Quote\n// @ ensures result >= 3\nfunc twice(cb func(int) int) int { _ = cb(3); return cb(3) }\n\nfunc Run() int { f := Fee{0}; return twice(f.Charge) }\n"
	const want = "it changes its value receiver"
	for _, w := range []string{"f.left -= 100", "p := &f\n\tp.left = -100", "f = Fee{-100}"} {
		if _, errs := translateSrc(t, strings.Replace(src, "%s", w, 1)); !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%s: not refused: %v", w, errs)
		}
	}
	if _, errs := translateSrc(t, strings.Replace(src, "%s", "g := f\n\tg.left = 0\n\t_ = g", 1)); strings.Contains(strings.Join(errs, "\n"), want) {
		t.Errorf("a method that writes only a copy was refused: %v", errs)
	}
}
