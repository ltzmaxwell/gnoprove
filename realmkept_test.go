package main

import (
	"fmt"
	"strings"
	"testing"
)

// realmTypes are what the programs of TestNoWayToKeepARealmValue share.
const realmTypes = `type T struct{ Box any }
type N struct{ In *T }
type W struct{ r realm }
func (w W) Get() any { return w.r }
type G interface{ Get() any }
func id(x any) any { return x }
func named(x any) (r any) { r = x; return }
func deferred(x any) (r any) { defer func() { r = x }(); return nil }
func two(x any) (any, bool) { return x, true }
func first(xs ...any) any { return xs[0] }
func mk(x any) *T { return &T{x} }
func set(p *T, x any) { p.Box = x }
func setl(l []any, x any) { l[0] = x }
func setm(m map[string]any, x any) { m["a"] = x }
func wrap(x any) []any { return []any{x} }
func give(x any) func() any { return func() any { return x } }
`

// realmWays leave the realm value cur in w, by every kind of code that can.
var realmWays = map[string]string{
	"direct":        "var w any = cur",
	"assign":        "var w any\n\tw = cur",
	"vartwo":        "var w, k any = cur, 1\n\t_ = k",
	"definetwo":     "var x any = cur\n\tw, k := x, 1\n\t_ = k",
	"helper":        "w := id(cur)",
	"named":         "w := named(cur)",
	"deferred":      "w := deferred(cur)",
	"two":           "w, _ := two(cur)",
	"vartworesults": "var w, _ = two(cur)",
	"variadic":      "w := first(cur)",
	"variadiclist":  "l := []any{cur}\n\tw := first(l...)",
	"field":         "t := T{cur}\n\tw := t.Box",
	"fieldset":      "var t T\n\tt.Box = cur\n\tw := t.Box",
	"fieldptr":      "t := &T{}\n\tt.Box = cur\n\tw := t.Box",
	"fieldname":     "t := &T{}\n\tu := t\n\tu.Box = cur\n\tw := t.Box",
	"fieldaddr":     "var t T\n\tp := &t.Box\n\t*p = cur\n\tw := t.Box",
	"fieldhelper":   "var t T\n\tset(&t, cur)\n\tw := t.Box",
	"nested":        "t := N{&T{}}\n\tt.In.Box = cur\n\tw := t.In.Box",
	"made":          "w := mk(cur).Box",
	"list":          "l := []any{cur}\n\tw := l[0]",
	"listset":       "l := make([]any, 1)\n\tl[0] = cur\n\tw := l[0]",
	"listname":      "l := make([]any, 1)\n\tk := l\n\tk[0] = cur\n\tw := l[0]",
	"listcut":       "l := make([]any, 2)\n\tk := l[:1]\n\tk[0] = cur\n\tw := l[0]",
	"listhelper":    "l := make([]any, 1)\n\tsetl(l, cur)\n\tw := l[0]",
	"listcopy":      "l := make([]any, 1)\n\tcopy(l, []any{cur})\n\tw := l[0]",
	"listcopyname":  "l := make([]any, 1)\n\tk := l\n\tcopy(k, []any{cur})\n\tw := l[0]",
	"append":        "var l []any\n\tl = append(l, cur)\n\tw := l[0]",
	"appendlist":    "var l []any\n\tl = append(l, []any{cur}...)\n\tw := l[0]",
	"appendname":    "l := make([]any, 0, 1)\n\tk := append(l, cur)\n\tw := l[:1][0]\n\t_ = k",
	"wrapped":       "w := wrap(cur)[0]",
	"array":         "a := [1]any{cur}\n\tw := a[0]",
	"arrayset":      "var a [1]any\n\ta[0] = cur\n\tw := a[0]",
	"arraycut":      "var a [1]any\n\tl := a[:]\n\tl[0] = cur\n\tw := a[0]",
	"map":           "m := map[string]any{\"a\": cur}\n\tw := m[\"a\"]",
	"mapset":        "m := map[string]any{}\n\tm[\"a\"] = cur\n\tw := m[\"a\"]",
	"mapname":       "m := map[string]any{}\n\tk := m\n\tk[\"a\"] = cur\n\tw := m[\"a\"]",
	"maphelper":     "m := map[string]any{}\n\tsetm(m, cur)\n\tw := m[\"a\"]",
	"mapchecked":    "m := map[string]any{\"a\": cur}\n\tw, ok := m[\"a\"]\n\t_ = ok",
	"mapvarchecked": "m := map[string]any{\"a\": cur}\n\tvar w, ok = m[\"a\"]\n\t_ = ok",
	"maprange":      "m := map[string]any{\"a\": cur}\n\tvar w any\n\tfor _, v := range m {\n\t\tw = v\n\t}",
	"listrange":     "l := []any{cur}\n\tvar w any\n\tfor _, v := range l {\n\t\tw = v\n\t}",
	"listrangeset":  "l := []any{cur}\n\tvar w any\n\tfor _, w = range l {\n\t}",
	"variadicrange": "var w any\n\tfor _, v := range wrap(cur) {\n\t\tw = v\n\t}",
	"switchname":    "var x any = cur\n\tvar w any\n\tswitch v := x.(type) {\n\tcase int:\n\t\tw = v\n\tdefault:\n\t\tw = v\n\t}",
	"switchrealm":   "var x any = cur\n\tvar w any\n\tswitch v := x.(type) {\n\tcase realm:\n\t\tw = v\n\t}",
	"assert":        "var x any = cur\n\tw := any(x.(realm))",
	"assertchecked": "var x any = cur\n\tr, ok := x.(realm)\n\t_ = ok\n\tvar w any = r",
	"assertvar":     "var x any = cur\n\tvar r, ok = x.(realm)\n\t_ = ok\n\tvar w any = r",
	"pointer":       "var x any\n\tp := &x\n\t*p = cur\n\tw := x",
	"pointerread":   "var x any = cur\n\tp := &x\n\tw := *p",
	"closure":       "f := func() any { return cur }\n\tw := f()",
	"closureset":    "var w any\n\tf := func() { w = cur }\n\tf()",
	"closureparam":  "f := func(x any) any { return x }\n\tw := f(cur)",
	"method":        "w := W{cur}.Get()",
	"interface":     "var g G = W{cur}\n\tw := g.Get()",
	"methodvalue":   "f := W{cur}.Get\n\tw := f()",
	"previous":      "var w any = cur.Previous()",
	"swap":          "var x, w any = cur, nil\n\tw, x = x, w",
	"inif":          "var w any\n\tif x := id(cur); x != nil {\n\t\tw = x\n\t}",
}

// realmPlaces keep w in package state: the declarations, and the statements.
var realmPlaces = map[string][2]string{
	"var":           {"var s any", "s = w"},
	"field":         {"var s T", "s.Box = w"},
	"ptrfield":      {"var s = &T{}", "s.Box = w"},
	"struct":        {"var s T", "s = T{w}"},
	"pointer":       {"var s *T", "s = &T{w}"},
	"list":          {"var s []any", "s = []any{w}"},
	"append":        {"var s []any", "s = append(s, w)"},
	"elem":          {"var s = make([]any, 1)", "s[0] = w"},
	"copy":          {"var s = make([]any, 1)", "copy(s, []any{w})"},
	"array":         {"var s [1]any", "s[0] = w"},
	"map":           {"var s = map[string]any{}", "s[\"a\"] = w"},
	"mapkey":        {"var s = map[any]int{}", "s[w] = 1"},
	"closure":       {"var s func() any", "s = func() any { return w }"},
	"helper":        {"var s any\nfunc keep(x any) { s = x }", "keep(w)"},
	"helperptr":     {"var s = &T{}", "set(s, w)"},
	"helperlist":    {"var s = make([]any, 1)", "setl(s, w)"},
	"second":        {"var s = &T{}", "p := s\n\tp.Box = w"},
	"late":          {"var s *T", "t := &T{}\n\ts = t\n\tt.Box = w"},
	"pair":          {"var s, s2 any", "s, s2 = w, 1"},
	"boxed":         {"var s any", "s = T{w}"},
	"boxedptr":      {"var s any", "s = &T{w}"},
	"deferred":      {"var s any", "defer func() { s = w }()"},
	"latename":      {"var s *T", "t := &T{}\n\tu := t\n\ts = t\n\tu.Box = w"},
	"latehelper":    {"var s *T\nfunc keepT(t *T) { s = t }", "t := &T{}\n\tkeepT(t)\n\tt.Box = w"},
	"lateset":       {"var s *T", "t := &T{}\n\ts = t\n\tset(t, w)"},
	"lateclosure":   {"var s *T", "t := &T{}\n\tf := func() { t.Box = w }\n\ts = t\n\tf()"},
	"keepclosure":   {"var s *T", "t := &T{}\n\tf := func() { s = t }\n\tt.Box = w\n\tf()"},
	"latecapture":   {"var s func() any", "var v any\n\ts = func() any { return v }\n\tv = w"},
	"lateaddr":      {"var s *any", "var v any\n\ts = &v\n\tv = w"},
	"latestruct":    {"var s *T", "var v T\n\ts = &v\n\tv.Box = w"},
	"latelist":      {"var s []any", "l := make([]any, 1)\n\ts = l\n\tl[0] = w"},
	"latelistcopy":  {"var s []any", "l := make([]any, 1)\n\ts = l\n\tcopy(l, []any{w})"},
	"lateappend":    {"var s []any", "l := make([]any, 1)\n\ts = l\n\tk := append(l[:0], w)\n\t_ = k"},
	"latemap":       {"var s map[string]any", "m := map[string]any{}\n\ts = m\n\tm[\"a\"] = w"},
	"latearray":     {"var s []any", "var a [1]any\n\ts = a[:]\n\ta[0] = w"},
	"lateloop":      {"var s *T", "t := &T{}\n\tfor i := 0; i < 2; i++ {\n\t\tif i == 1 {\n\t\t\tt.Box = w\n\t\t}\n\t\tif i == 0 {\n\t\t\ts = t\n\t\t}\n\t}"},
	"switchptr":     {"var s = &T{}", "var x any = s\n\tswitch v := x.(type) {\n\tcase *T:\n\t\tv.Box = w\n\t}"},
	"rangeptr":      {"var s = []*T{&T{}}", "for _, v := range s {\n\t\tv.Box = w\n\t}"},
	"rangeset":      {"var s = []*T{&T{}}", "var v *T\n\tfor _, v = range s {\n\t}\n\tv.Box = w"},
	"rangemapptr":   {"var s = map[string]*T{\"a\": &T{}}", "for _, v := range s {\n\t\tv.Box = w\n\t}"},
	"assertptr":     {"var s any = &T{}", "s.(*T).Box = w"},
	"checkedptr":    {"var s any = &T{}", "v, ok := s.(*T)\n\tif ok {\n\t\tv.Box = w\n\t}"},
	"varcheckedptr": {"var s any = &T{}", "var v, ok = s.(*T)\n\tif ok {\n\t\tv.Box = w\n\t}"},
	"mapcheckedptr": {"var s = map[string]*T{\"a\": &T{}}", "v, ok := s[\"a\"]\n\tif ok {\n\t\tv.Box = w\n\t}"},
	"getter":        {"var s = &T{}\nfunc get() *T { return s }", "get().Box = w"},
	"gettername":    {"var s = &T{}\nfunc get() *T { return s }", "v := get()\n\tv.Box = w"},
	"gettertwo":     {"var s = &T{}\nfunc get() (*T, bool) { return s, true }", "v, _ := get()\n\tv.Box = w"},
	"closureget":    {"var s = &T{}", "f := func() *T { return s }\n\tf().Box = w"},
	"structcopy":    {"var s = N{&T{}}", "c := s\n\tc.In.Box = w"},
	"arraycopy":     {"var s = [1]*T{&T{}}", "c := s\n\tc[0].Box = w"},
	"listcopyptr":   {"var s = []*T{&T{}}", "c := make([]*T, 1)\n\tcopy(c, s)\n\tc[0].Box = w"},
	"appendptr":     {"var s = []*T{&T{}}", "c := append([]*T{}, s...)\n\tc[0].Box = w"},
	"literalptr":    {"var s = &T{}", "c := N{s}\n\tc.In.Box = w"},
	"swapptr":       {"var s = &T{}", "a, b := &T{}, s\n\ta, b = b, a\n\ta.Box = w\n\t_ = b"},
	"condptr":       {"var s = &T{}", "v := &T{}\n\tif n == 0 {\n\t\tv = s\n\t}\n\tv.Box = w"},
	"paramptr":      {"var s = &T{}\nfunc put(p *T, x any) {\n\tq := p\n\tq.Box = x\n}", "put(s, w)"},
	"paramkept":     {"var s *T\nfunc put(p *T, x any) {\n\ts = p\n\tp.Box = x\n}", "put(&T{}, w)"},
	"ifacekeeper":   {"var s any\ntype P interface{ put(x any) }\ntype K struct{}\nfunc (K) put(x any) { s = x }", "var p P = K{}\n\tp.put(w)"},
	"funckeeper":    {"var s any\nvar put = func(x any) { s = x }", "put(w)"},
	"localkeeper":   {"var s any\nfunc keep(x any) { s = x }", "f := keep\n\tf(w)"},
	"infield":       {"var s = &T{}", "var c N\n\tc.In = s\n\tc.In.Box = w"},
	"inelem":        {"var s = &T{}", "c := make([]*T, 1)\n\tc[0] = s\n\tc[0].Box = w"},
	"inmap":         {"var s = &T{}", "c := map[string]*T{}\n\tc[\"a\"] = s\n\tc[\"a\"].Box = w"},
	"looplate":      {"var s = &T{}", "v := &T{}\n\tfor i := 0; i < 2; i++ {\n\t\tv.Box = w\n\t\tv = s\n\t}"},
	"looprange":     {"var s = []*T{&T{}}", "v := &T{}\n\tfor i := 0; i < 2; i++ {\n\t\tv.Box = w\n\t\tfor _, x := range s {\n\t\t\tv = x\n\t\t}\n\t}"},
	"closurelate":   {"var s = &T{}", "v := &T{}\n\tf := func() { v.Box = w }\n\tv = s\n\tf()"},
	"closuresets":   {"var s = &T{}", "v := &T{}\n\tf := func() { v = s }\n\tf()\n\tv.Box = w"},
	"keepdefer":     {"var s *T", "t := &T{}\n\tdefer func() { s = t }()\n\tt.Box = w"},
	"method":        {"var s any\ntype K struct{}\nfunc (K) put(x any) { s = x }", "K{}.put(w)"},
}

// TestNoWayToKeepARealmValue: the VM stops every run that leaves a realm value
// in package state ("cannot persist realm value"), so no such program may be
// translated, whichever way the value takes and wherever it is put.
func TestNoWayToKeepARealmValue(t *testing.T) {
	refused := func(way, place string, p [2]string) []string {
		_, errs := translateSrc(t, fmt.Sprintf("// PKGPATH: gno.land/r/demo/rv\npackage rv\n\n%s\n%s\n\nvar n int\n\n// @ ensures n == 5\nfunc F(cur realm) {\n\t%s\n\t%s\n\tn = 5\n}\n", realmTypes, p[0], way, p[1]))
		return errs
	}
	check := func(name, way, place string) {
		if errs := refused(way, place, realmPlaces[place]); len(errs) == 0 {
			t.Errorf("%s, kept as %s: translated, but the VM stops every run", name, place)
		}
	}
	for name, way := range realmWays {
		check(name, way, "var")
		check(name, way, "late")
	}
	for place := range realmPlaces {
		check("direct", realmWays["direct"], place)
		check("list", realmWays["list"], place)
		check("methodvalue", realmWays["methodvalue"], place)
	}
	// what is no realm value is kept as before
	for _, way := range []string{"var w any = cur.PkgPath()", "var w any = 1"} {
		for _, place := range []string{"var", "ptrfield", "list", "map", "late", "rangeptr"} {
			if errs := refused(way, place, realmPlaces[place]); strings.Contains(strings.Join(errs, " "), "realm value") {
				t.Errorf("%s, kept as %s: %v", way, place, errs)
			}
		}
	}
}
