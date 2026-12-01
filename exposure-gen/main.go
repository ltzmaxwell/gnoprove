// Command exposure-gen writes exposure fixtures: one victim realm whose
// invariant names an avl tree, crossed with a catalogue of shapes by which
// the tree can reach a holder (gnoprove-realms.md §3, T111). Each fixture is
// a -realms directory (v.gno, a.gno) with its VM filetest under oracle/; the
// ctl-* fixtures are shapes where the tree never leaves. Output is
// deterministic: run by gen-exposure.sh.
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// val is the tree on its way out: the victim code built so far, the
// expression holding it now, its type ($ stands for the victim's
// qualifier), and the attacker's steps back to the *avl.Tree.
type val struct {
	decls   []string
	stmts   []string
	expr    string
	typ     string
	cmp     bool // comparable: may be a map key
	local   bool // expr names a local: no package-level form after this
	unwrap  []func(h string) ([]string, string)
	imports map[string]bool
	inits   []string
	dollar  bool // the attacker names a victim type
	n       int
}

func (v *val) next() string { v.n++; return fmt.Sprint(v.n) }

// vt and at render a type in the victim and in the attacker.
func vt(t string) string { return strings.ReplaceAll(t, "$", "") }
func at(t string) string { return strings.ReplaceAll(t, "$", "v.") }

func (v *val) set(expr, typ string, cmp bool, un func(h string) ([]string, string)) {
	v.expr, v.typ, v.cmp = expr, typ, cmp
	v.dollar = v.dollar || strings.Contains(typ, "$")
	if un != nil {
		v.unwrap = append(v.unwrap, un)
	}
}

func sel(f string) func(string) ([]string, string) {
	return func(h string) ([]string, string) { return nil, "(" + h + ")" + f }
}

// asT: the attacker's assertion back to the type the tree had inside.
func asT(prefix, t string) func(string) ([]string, string) {
	return func(h string) ([]string, string) { return nil, h + prefix + ".(" + at(t) + ")" }
}

type stage struct {
	class, name string
	apply       func(v *val) bool
}

// literal: a composite form placed locally or at package level.
func literal(name string, pkg bool, f func(v *val, k string) (decls []string, expr, typ string, cmp bool, un func(string) ([]string, string))) stage {
	where := "local"
	if pkg {
		where = "pkg"
	}
	return stage{"a", name + "_" + where, func(v *val) bool {
		if pkg && v.local {
			return false
		}
		k := v.next()
		ds, e, t, c, un := f(v, k)
		v.decls = append(v.decls, ds...)
		if pkg {
			v.decls = append(v.decls, fmt.Sprintf("var g%s = %s", k, e))
			v.set("g"+k, t, c, un)
		} else {
			v.stmts = append(v.stmts, fmt.Sprintf("l%s := %s", k, e))
			v.set("l"+k, t, c, un)
			v.local = true
		}
		return true
	}}
}

func literals() []stage {
	forms := []struct {
		name string
		f    func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string))
	}{
		{"keyed", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return []string{fmt.Sprintf("type Box%s struct{ T %s }", k, vt(v.typ))}, fmt.Sprintf("&Box%s{T: %s}", k, v.expr), "*$Box" + k, true, sel(".T")
		}},
		{"positional", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return []string{fmt.Sprintf("type Box%s struct{ T %s }", k, vt(v.typ))}, fmt.Sprintf("&Box%s{%s}", k, v.expr), "*$Box" + k, true, sel(".T")
		}},
		{"structval", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return []string{fmt.Sprintf("type Box%s struct{ T %s }", k, vt(v.typ))}, fmt.Sprintf("Box%s{T: %s}", k, v.expr), "$Box" + k, v.cmp, sel(".T")
		}},
		{"nested", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return []string{fmt.Sprintf("type In%s struct{ T %s }", k, vt(v.typ)), fmt.Sprintf("type Out%s struct{ In In%s }", k, k)},
				fmt.Sprintf("&Out%s{In: In%s{T: %s}}", k, k, v.expr), "*$Out" + k, true, sel(".In.T")
		}},
		{"embedval", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return []string{fmt.Sprintf("type In%s struct{ T %s }", k, vt(v.typ)), fmt.Sprintf("type Out%s struct{ In%s }", k, k)},
				fmt.Sprintf("&Out%s{In%s: In%s{T: %s}}", k, k, k, v.expr), "*$Out" + k, true, sel(".T")
		}},
		{"embedptr", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return []string{fmt.Sprintf("type In%s struct{ T %s }", k, vt(v.typ)), fmt.Sprintf("type Out%s struct{ *In%s }", k, k)},
				fmt.Sprintf("&Out%s{In%s: &In%s{T: %s}}", k, k, k, v.expr), "*$Out" + k, true, sel(".T")
		}},
		{"array", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return nil, fmt.Sprintf("[1]%s{%s}", vt(v.typ), v.expr), "[1]" + v.typ, v.cmp, sel("[0]")
		}},
		{"slice", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return nil, fmt.Sprintf("[]%s{%s}", vt(v.typ), v.expr), "[]" + v.typ, false, sel("[0]")
		}},
		{"mapval", func(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
			return nil, fmt.Sprintf("map[string]%s{\"k\": %s}", vt(v.typ), v.expr), "map[string]" + v.typ, false, sel("[\"k\"]")
		}},
	}
	var out []stage
	for _, f := range forms {
		out = append(out, literal(f.name, false, f.f), literal(f.name, true, f.f))
	}
	out = append(out, literal("mapkey", false, mapKey), literal("mapkey", true, mapKey))
	out = append(out, stage{"a", "new_fieldset", func(v *val) bool {
		k := v.next()
		v.decls = append(v.decls, fmt.Sprintf("type Box%s struct{ T %s }", k, vt(v.typ)))
		v.stmts = append(v.stmts, fmt.Sprintf("b%s := new(Box%s)", k, k), fmt.Sprintf("b%s.T = %s", k, v.expr))
		v.set("b"+k, "*$Box"+k, true, sel(".T"))
		v.local = true
		return true
	}})
	for _, pkg := range []bool{false, true} {
		pkg := pkg
		name := "nested_val_local"
		if pkg {
			name = "nested_val_pkg"
		}
		// a zero-valued nested struct written through its value path (c110b)
		out = append(out, stage{"a", name, func(v *val) bool {
			k := v.next()
			v.decls = append(v.decls, fmt.Sprintf("type VIn%s struct{ T %s }", k, vt(v.typ)), fmt.Sprintf("type VOut%s struct{ In VIn%s }", k, k))
			o := "o" + k
			if pkg {
				o = "g" + k
				v.decls = append(v.decls, fmt.Sprintf("var %s = &VOut%s{}", o, k))
			} else {
				v.stmts = append(v.stmts, fmt.Sprintf("%s := &VOut%s{}", o, k))
			}
			v.stmts = append(v.stmts, fmt.Sprintf("%s.In.T = %s", o, v.expr))
			v.set(o, "*$VOut"+k, true, sel(".In.T"))
			v.local = true
			return true
		}})
	}
	return out
}

func mapKey(v *val, k string) ([]string, string, string, bool, func(string) ([]string, string)) {
	t := v.typ
	return nil, fmt.Sprintf("map[%s]bool{%s: true}", vt(t), v.expr), "map[" + t + "]bool", false,
		func(h string) ([]string, string) {
			return []string{fmt.Sprintf("var k%s %s", k, at(t)), fmt.Sprintf("for x := range %s {\n\t\tk%s = x\n\t}", h, k)}, "k" + k
		}
}

// containers: the tree inside something else that is handed out.
func containers() []stage {
	st := func(name string, f func(v *val, k string) bool) stage {
		return stage{"c", name, func(v *val) bool { return f(v, v.next()) }}
	}
	local := func(v *val, s ...string) { v.stmts = append(v.stmts, s...); v.local = true }
	return []stage{
		st("unexported_getter", func(v *val, k string) bool {
			v.decls = append(v.decls, fmt.Sprintf("type Box%s struct{ t %s }", k, vt(v.typ)),
				fmt.Sprintf("func (b *Box%s) Get() %s { return b.t }", k, vt(v.typ)))
			v.set(fmt.Sprintf("&Box%s{t: %s}", k, v.expr), "*$Box"+k, true, func(h string) ([]string, string) { return nil, h + ".Get()" })
			return true
		}),
		st("subslice", func(v *val, k string) bool {
			local(v, fmt.Sprintf("x%s := %s", k, v.expr))
			v.set(fmt.Sprintf("[]%s{x%s, x%s}[1:]", vt(v.typ), k, k), "[]"+v.typ, false, sel("[0]"))
			return true
		}),
		st("any", func(v *val, k string) bool {
			t := v.typ
			local(v, fmt.Sprintf("var a%s any = %s", k, v.expr))
			v.set("a"+k, "any", true, asT("", t))
			return true
		}),
		st("iface_own", func(v *val, k string) bool {
			t := vt(v.typ)
			v.decls = append(v.decls, fmt.Sprintf("type Getter%s interface{ Get() %s }", k, t),
				fmt.Sprintf("type impl%s struct{ t %s }", k, t), fmt.Sprintf("func (i impl%s) Get() %s { return i.t }", k, t))
			v.set(fmt.Sprintf("Getter%s(impl%s{t: %s})", k, k, v.expr), "$Getter"+k, true, func(h string) ([]string, string) { return nil, h + ".Get()" })
			return true
		}),
		st("closure_capture", func(v *val, k string) bool {
			t := vt(v.typ)
			local(v, fmt.Sprintf("x%s := %s", k, v.expr), fmt.Sprintf("f%s := func() %s { return x%s }", k, t, k))
			v.set("f"+k, "func() "+v.typ, false, func(h string) ([]string, string) { return nil, h + "()" })
			return true
		}),
		st("closure_global", func(v *val, k string) bool {
			if v.local {
				return false // reads only package state: nothing captured
			}
			v.set(fmt.Sprintf("func() %s { return %s }", vt(v.typ), v.expr), "func() "+v.typ, false, func(h string) ([]string, string) { return nil, h + "()" })
			return true
		}),
		st("ptr", func(v *val, k string) bool {
			local(v, fmt.Sprintf("x%s := %s", k, v.expr))
			v.set("&x"+k, "*"+v.typ, true, func(h string) ([]string, string) { return nil, "(*" + h + ")" })
			return true
		}),
		st("ptrptr", func(v *val, k string) bool {
			local(v, fmt.Sprintf("x%s := %s", k, v.expr), fmt.Sprintf("p%s := &x%s", k, k))
			v.set("&p"+k, "**"+v.typ, true, func(h string) ([]string, string) { return nil, "(**" + h + ")" })
			return true
		}),
		st("fieldref", func(v *val, k string) bool {
			v.decls = append(v.decls, fmt.Sprintf("type Cell%s struct{ T %s }", k, vt(v.typ)))
			local(v, fmt.Sprintf("o%s := &Cell%s{T: %s}", k, k, v.expr))
			v.set(fmt.Sprintf("&o%s.T", k), "*"+v.typ, true, func(h string) ([]string, string) { return nil, "(*" + h + ")" })
			return true
		}),
		st("elemref", func(v *val, k string) bool {
			local(v, fmt.Sprintf("s%s := []%s{%s}", k, vt(v.typ), v.expr))
			v.set(fmt.Sprintf("&s%s[0]", k), "*"+v.typ, true, func(h string) ([]string, string) { return nil, "(*" + h + ")" })
			return true
		}),
		st("avltree", func(v *val, k string) bool {
			t := v.typ
			local(v, fmt.Sprintf("o%s := avl.NewTree()", k), fmt.Sprintf("o%s.Set(\"t\", %s)", k, v.expr))
			v.set("o"+k, "*avl.Tree", true, asT(".Get(\"t\")", t))
			return true
		}),
		st("avlnode_ctor", func(v *val, k string) bool {
			v.set(fmt.Sprintf("avl.NewNode(\"t\", %s)", v.expr), "*avl.Node", true, asT(".Value()", v.typ))
			return true
		}),
		st("pager_ctor", func(v *val, k string) bool {
			if v.typ != "*avl.Tree" {
				return false
			}
			v.imports["gno.land/p/nt/avl/pager/v0"] = true
			v.set(fmt.Sprintf("pager.NewPager(%s, 10, false)", v.expr), "*pager.Pager", true, asT(".Tree", "*avl.Tree"))
			return true
		}),
		st("pheld_field", func(v *val, k string) bool {
			if v.typ != "*avl.Tree" {
				return false
			}
			v.imports["gno.land/p/nt/avl/pager/v0"] = true // a /p/ object V allocates, the tree in its field
			v.set(fmt.Sprintf("&pager.Pager{Tree: %s}", v.expr), "*pager.Pager", true, asT(".Tree", "*avl.Tree"))
			return true
		}),
		st("avl_objects", func(v *val, k string) bool {
			v.decls = append(v.decls, fmt.Sprintf("// @ use \"avl/objects\" Obj%s", k), fmt.Sprintf("type Obj%s struct{ T %s }", k, vt(v.typ)))
			local(v, fmt.Sprintf("o%s := avl.NewTree()", k), fmt.Sprintf("o%s.Set(\"t\", &Obj%s{T: %s})", k, k, v.expr))
			v.set("o"+k, "*avl.Tree", true, func(h string) ([]string, string) { return nil, h + ".Get(\"t\").(*v.Obj" + k + ").T" })
			v.dollar = true
			return true
		}),
		st("methval_unexported", func(v *val, k string) bool {
			t := vt(v.typ)
			v.decls = append(v.decls, fmt.Sprintf("type hold%s struct{ t %s }", k, t), fmt.Sprintf("func (h *hold%s) get() %s { return h.t }", k, t))
			v.set(fmt.Sprintf("(&hold%s{t: %s}).get", k, v.expr), "func() "+v.typ, false, func(h string) ([]string, string) { return nil, h + "()" })
			return true
		}),
		st("methval", func(v *val, k string) bool {
			t := vt(v.typ)
			v.decls = append(v.decls, fmt.Sprintf("type Hold%s struct{ t %s }", k, t), fmt.Sprintf("func (h *Hold%s) Get() %s { return h.t }", k, t))
			v.set(fmt.Sprintf("(&Hold%s{t: %s}).Get", k, v.expr), "func() "+v.typ, false, func(h string) ([]string, string) { return nil, h + "()" })
			return true
		}),
	}
}

// bindings: the tree moved into a local by each binding form.
func bindings() []stage {
	st := func(name string, f func(v *val, k, t string) []string) stage {
		return stage{"b", name, func(v *val) bool {
			k := v.next()
			s := f(v, k, vt(v.typ))
			if s == nil {
				return false
			}
			v.stmts = append(v.stmts, s...)
			v.expr, v.local = "x"+k, v.local || len(s) > 0
			return true
		}}
	}
	return []stage{
		st("assign", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("x%s = %s", k, v.expr)}
		}),
		st("define", func(v *val, k, t string) []string { return []string{fmt.Sprintf("x%s := %s", k, v.expr)} }),
		st("vardecl", func(v *val, k, t string) []string { return []string{fmt.Sprintf("var x%s = %s", k, v.expr)} }),
		st("tuple", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("x%s, n%s := %s, 0", k, k, v.expr), fmt.Sprintf("_ = n%s", k)}
		}),
		st("range_slice", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("for _, y := range []%s{%s} {\n\t\tx%s = y\n\t}", t, v.expr, k)}
		}),
		st("range_array", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("for _, y := range [1]%s{%s} {\n\t\tx%s = y\n\t}", t, v.expr, k)}
		}),
		st("range_mapval", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("for _, y := range map[string]%s{\"k\": %s} {\n\t\tx%s = y\n\t}", t, v.expr, k)}
		}),
		st("range_mapkey", func(v *val, k, t string) []string {
			if !v.cmp {
				return nil
			}
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("for y := range map[%s]int{%s: 1} {\n\t\tx%s = y\n\t}", t, v.expr, k)}
		}),
		st("typeswitch", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var a%s any = %s", k, v.expr), fmt.Sprintf("var x%s %s", k, t),
				fmt.Sprintf("switch y := a%s.(type) {\n\tcase %s:\n\t\tx%s = y\n\t}", k, t, k)}
		}),
		st("typeassert", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var a%s any = %s", k, v.expr), fmt.Sprintf("x%s := a%s.(%s)", k, k, t)}
		}),
		st("named_bare", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("func nr%s(in %s) (out %s) {\n\tout = in\n\treturn\n}", k, t, t))
			return []string{fmt.Sprintf("x%s := nr%s(%s)", k, k, v.expr)}
		}),
		st("named_defer", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("func nd%s(in %s) (out %s) {\n\tdefer func() { out = in }()\n\treturn\n}", k, t, t))
			return []string{fmt.Sprintf("x%s := nd%s(%s)", k, k, v.expr)}
		}),
		st("convert_named", func(v *val, k, t string) []string {
			if strings.HasPrefix(t, "func") || t == "any" {
				return nil
			}
			v.decls = append(v.decls, fmt.Sprintf("type Named%s %s", k, t))
			return []string{fmt.Sprintf("y%s := Named%s(%s)", k, k, v.expr), fmt.Sprintf("x%s := (%s)(y%s)", k, t, k)}
		}),
		st("param_shadow", func(v *val, k, t string) []string {
			// a parameter named like a package variable (c110e)
			v.decls = append(v.decls, fmt.Sprintf("var sh%s %s", k, t), fmt.Sprintf("func ps%s(sh%s %s) %s { return sh%s }", k, k, t, t, k))
			return []string{fmt.Sprintf("x%s := ps%s(%s)", k, k, v.expr)}
		}),
		st("append_nilfield", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("type ABox%s struct{ S []%s }", k, t))
			return []string{fmt.Sprintf("o%s := &ABox%s{}", k, k), fmt.Sprintf("o%s.S = append(o%s.S, %s)", k, k, v.expr), fmt.Sprintf("x%s := o%s.S[0]", k, k)}
		}),
		st("append_nilval", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("type AIn%s struct{ T %s }", k, t), fmt.Sprintf("type ABox%s struct{ S []AIn%s }", k, k))
			return []string{fmt.Sprintf("o%s := &ABox%s{}", k, k), fmt.Sprintf("o%s.S = append(o%s.S, AIn%s{T: %s})", k, k, k, v.expr), fmt.Sprintf("x%s := o%s.S[0].T", k, k)}
		}),
		st("store_valfield", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("type SIn%s struct{ T %s }", k, t), fmt.Sprintf("type SOut%s struct{ In SIn%s }", k, k))
			return []string{fmt.Sprintf("o%s := &SOut%s{}", k, k), fmt.Sprintf("o%s.In.T = %s", k, v.expr), fmt.Sprintf("x%s := o%s.In.T", k, k)}
		}),
		st("ptr_write", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("p%s := &x%s", k, k), fmt.Sprintf("*p%s = %s", k, v.expr)}
		}),
		st("pkgvar", func(v *val, k, t string) []string {
			if v.local {
				return nil
			}
			v.decls = append(v.decls, fmt.Sprintf("var x%s = %s", k, v.expr))
			return []string{}
		}),
		st("pkgvar_init", func(v *val, k, t string) []string {
			if v.local {
				return nil
			}
			v.decls = append(v.decls, fmt.Sprintf("var x%s %s", k, t))
			v.inits = append(v.inits, fmt.Sprintf("x%s = %s", k, v.expr))
			v.local = true // set in init: no package-level initializer may read it
			return []string{}
		}),
		st("tuple_call", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("func two%s(t %s) (%s, int) { return t, 0 }", k, t, t))
			return []string{fmt.Sprintf("x%s, _ := two%s(%s)", k, k, v.expr)}
		}),
		st("param_store", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("func set%s(t %s) { x%s = t }", k, t, k))
			return []string{fmt.Sprintf("set%s(%s)", k, v.expr)}
		}),
		st("ptr_pkgvar", func(v *val, k, t string) []string {
			v.decls = append(v.decls, fmt.Sprintf("var x%s %s", k, t))
			return []string{fmt.Sprintf("p%s := &x%s", k, k), fmt.Sprintf("*p%s = %s", k, v.expr)}
		}),
		keepIn("keep_arraylit", "_ = [1]int{keep%s(%s)}"),
		keepIn("keep_structlit", "_ = struct{ n int }{n: keep%s(%s)}"),
		keepIn("keep_cmp", "if keep%s(%s) == 0 {\n\t\tpanic(\"no\")\n\t}"),
		keepIn("keep_unary", "_ = -keep%s(%s)"),
		st("cond", func(v *val, k, t string) []string {
			return []string{fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("if total >= 0 {\n\t\tx%s = %s\n\t}", k, v.expr)}
		}),
	}
}

// keepIn: a helper storing its argument in package state, called inside an
// expression whose value carries no object (chal104d-*).
func keepIn(name, use string) stage {
	return stage{"b", name, func(v *val) bool {
		k := v.next()
		t := vt(v.typ)
		v.decls = append(v.decls, fmt.Sprintf("var x%s %s", k, t), fmt.Sprintf("func keep%s(t %s) int {\n\tx%s = t\n\treturn 1\n}", k, t, k))
		v.stmts = append(v.stmts, fmt.Sprintf(use, k, v.expr))
		v.expr, v.local = "x"+k, true
		return true
	}}
}

// calls: the tree through a call of each form.
func calls() []stage {
	st := func(name string, f func(v *val, k, t string) string) stage {
		return stage{"d", name, func(v *val) bool {
			k := v.next()
			e := f(v, k, vt(v.typ))
			if e == "" {
				return false
			}
			v.expr = e
			return true
		}}
	}
	id := func(v *val, k, t string) {
		v.decls = append(v.decls, fmt.Sprintf("type c%s struct{}", k), fmt.Sprintf("func (c%s) Id(t %s) %s { return t }", k, t, t))
	}
	lib := func(v *val, k string, s ...string) { v.stmts = append(v.stmts, s...); v.local = true }
	return []stage{
		st("direct", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("func id%s(t %s) %s { return t }", k, t, t))
			return fmt.Sprintf("id%s(%s)", k, v.expr)
		}),
		st("own_method", func(v *val, k, t string) string {
			id(v, k, t)
			return fmt.Sprintf("c%s{}.Id(%s)", k, v.expr)
		}),
		st("local_shadows_fn", func(v *val, k, t string) string {
			// a local named like an own function that drops the value (c110e)
			v.decls = append(v.decls, fmt.Sprintf("func sf%s(t %s) %s {\n\tvar z %s\n\treturn z\n}", k, t, t, t))
			lib(v, k, fmt.Sprintf("sf%s := func(t %s) %s { return t }", k, t, t))
			return fmt.Sprintf("sf%s(%s)", k, v.expr)
		}),
		st("iife", func(v *val, k, t string) string {
			return fmt.Sprintf("func() %s { return %s }()", t, v.expr)
		}),
		st("local_fnval", func(v *val, k, t string) string {
			lib(v, k, fmt.Sprintf("f%s := func(t %s) %s { return t }", k, t, t))
			return fmt.Sprintf("f%s(%s)", k, v.expr)
		}),
		st("pkg_fnval", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("var fv%s = func(t %s) %s { return t }", k, t, t))
			return fmt.Sprintf("fv%s(%s)", k, v.expr)
		}),
		st("methval_called", func(v *val, k, t string) string {
			id(v, k, t)
			lib(v, k, fmt.Sprintf("m%s := c%s{}.Id", k, k))
			return fmt.Sprintf("m%s(%s)", k, v.expr)
		}),
		st("methval_passed", func(v *val, k, t string) string {
			id(v, k, t)
			v.decls = append(v.decls, fmt.Sprintf("func apply%s(f func(%s) %s, t %s) %s { return f(t) }", k, t, t, t, t))
			return fmt.Sprintf("apply%s(c%s{}.Id, %s)", k, k, v.expr)
		}),
		st("methval_stored", func(v *val, k, t string) string {
			id(v, k, t)
			v.decls = append(v.decls, fmt.Sprintf("var mv%s = c%s{}.Id", k, k))
			return fmt.Sprintf("mv%s(%s)", k, v.expr)
		}),
		st("iface_own", func(v *val, k, t string) string {
			id(v, k, t)
			v.decls = append(v.decls, fmt.Sprintf("type idder%s interface{ Id(%s) %s }", k, t, t))
			lib(v, k, fmt.Sprintf("var i%s idder%s = c%s{}", k, k, k))
			return fmt.Sprintf("i%s.Id(%s)", k, v.expr)
		}),
		st("iface_lib", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("type sg%s interface {\n\tSet(key string, value any) bool\n\tGet(key string) any\n}", k))
			lib(v, k, fmt.Sprintf("var s%s sg%s = avl.NewTree()", k, k), fmt.Sprintf("s%s.Set(\"t\", %s)", k, v.expr))
			return fmt.Sprintf("s%s.Get(\"t\").(%s)", k, t)
		}),
		st("multivalue", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("func pair%s(t %s) (int, %s) { return 0, t }", k, t, t),
				fmt.Sprintf("func second%s(n int, t %s) %s { return t }", k, t, t))
			return fmt.Sprintf("second%s(pair%s(%s))", k, k, v.expr)
		}),
		st("variadic", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("func first%s(ts ...%s) %s { return ts[0] }", k, t, t))
			return fmt.Sprintf("first%s(%s)", k, v.expr)
		}),
		st("recursion", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("func rec%s(t %s, n int) %s {\n\tif n == 0 {\n\t\treturn t\n\t}\n\treturn rec%s(t, n-1)\n}", k, t, t, k))
			return fmt.Sprintf("rec%s(%s, 2)", k, v.expr)
		}),
		st("init_shared", func(v *val, k, t string) string {
			v.decls = append(v.decls, fmt.Sprintf("func sh%s(t %s) %s { return t }", k, t, t))
			v.inits = append(v.inits, fmt.Sprintf("var z%s %s\n\t_ = sh%s(z%s)", k, t, k, k))
			return fmt.Sprintf("sh%s(%s)", k, v.expr)
		}),
		st("iterate_cb", func(v *val, k, t string) string {
			lib(v, k, fmt.Sprintf("o%s := avl.NewTree()", k), fmt.Sprintf("o%s.Set(\"t\", %s)", k, v.expr), fmt.Sprintf("var r%s %s", k, t),
				fmt.Sprintf("o%s.Iterate(\"\", \"\", func(_ string, x any) bool {\n\t\tr%s = x.(%s)\n\t\treturn true\n\t})", k, k, t))
			return "r" + k
		}),
		st("avl_get", func(v *val, k, t string) string {
			lib(v, k, fmt.Sprintf("o%s := avl.NewTree()", k), fmt.Sprintf("o%s.Set(\"t\", %s)", k, v.expr))
			return fmt.Sprintf("o%s.Get(\"t\").(%s)", k, t)
		}),
		st("avl_remove", func(v *val, k, t string) string {
			lib(v, k, fmt.Sprintf("o%s := avl.NewTree()", k), fmt.Sprintf("o%s.Set(\"t\", %s)", k, v.expr), fmt.Sprintf("r%s, _ := o%s.Remove(\"t\")", k, k))
			return fmt.Sprintf("r%s.(%s)", k, t)
		}),
		st("node_nocontract", func(v *val, k, t string) string {
			lib(v, k, fmt.Sprintf("n%s := avl.NewNode(\"t\", %s)", k, v.expr), fmt.Sprintf("_, r%s, _ := n%s.Get(\"t\")", k, k))
			return fmt.Sprintf("r%s.(%s)", k, t)
		}),
	}
}

// escape is how the result leaves V: the victim's exported surface and
// the attacker's first step to a value of the result's type.
type escape struct {
	name  string
	touch bool // the filetest runs v.Touch first
	// realm: the holder is called by V, so it cannot import V
	realm bool
	emit  func(v *val) (victim []string, grab string)
}

func body(v *val, last string) string {
	var b strings.Builder
	for _, s := range v.stmts {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("\t" + last + "\n")
	return b.String()
}

func escapes() []escape {
	return []escape{
		{"ledger", false, false, func(v *val) ([]string, string) {
			return []string{fmt.Sprintf("func Ledger() %s {\n%s}", vt(v.typ), body(v, "return "+v.expr))}, "v.Ledger()"
		}},
		{"exported_var", true, false, func(v *val) ([]string, string) {
			return []string{"var Pub " + vt(v.typ), fmt.Sprintf("func Touch(cur realm) {\n%s}", body(v, "Pub = "+v.expr))}, "v.Pub"
		}},
		{"realm_arg", true, true, func(v *val) ([]string, string) {
			return []string{fmt.Sprintf("func Touch(cur realm) {\n%s}", body(v, "a.Take(cross(cur), "+v.expr+")"))}, "Held.(" + at(v.typ) + ")"
		}},
		{"lib_arg", true, false, func(v *val) ([]string, string) {
			return []string{"var Out = avl.NewTree()", fmt.Sprintf("func Touch(cur realm) {\n%s}", body(v, "Out.Set(\"t\", "+v.expr+")"))},
				"v.Out.Get(\"t\").(" + at(v.typ) + ")"
		}},
		{"exposed_store", true, false, func(v *val) ([]string, string) {
			return []string{fmt.Sprintf("type Slot struct{ V %s }", vt(v.typ)), "var slot = &Slot{}", "func Slots() *Slot { return slot }",
				fmt.Sprintf("func Touch(cur realm) {\n%s}", body(v, "slot.V = "+v.expr))}, "v.Slots().V"
		}},
		{"stored_ledger", true, false, func(v *val) ([]string, string) {
			return []string{"var pub " + vt(v.typ), fmt.Sprintf("func Touch(cur realm) {\n%s}", body(v, "pub = "+v.expr)),
				fmt.Sprintf("func Ledger() %s {\n\treturn pub\n}", vt(v.typ))}, "v.Ledger()"
		}},
		{"lit_setter", false, false, func(v *val) ([]string, string) {
			// a returned literal stores into what its holder passes it
			// (the holder's own tree: Set runs under the holder, borrow rule #2)
			return []string{fmt.Sprintf("func Setter() func(*avl.Tree) {\n%s}", body(v, fmt.Sprintf("return func(s *avl.Tree) { s.Set(\"t\", %s) }", v.expr)))},
				"func() " + at(v.typ) + " { s := avl.NewTree(); v.Setter()(s); return s.Get(\"t\").(" + at(v.typ) + ") }()"
		}},
		{"closure_ret", false, false, func(v *val) ([]string, string) {
			return []string{fmt.Sprintf("func Ledger() func() %s {\n%s}", vt(v.typ), body(v, fmt.Sprintf("return func() %s { return %s }", vt(v.typ), v.expr)))}, "v.Ledger()()"
		}},
		{"methval_ret", false, false, func(v *val) ([]string, string) {
			return []string{fmt.Sprintf("type Src struct{ t %s }", vt(v.typ)), fmt.Sprintf("func (s *Src) Get() %s { return s.t }", vt(v.typ)),
				fmt.Sprintf("func Ledger() func() %s {\n%s}", vt(v.typ), body(v, fmt.Sprintf("return (&Src{t: %s}).Get", v.expr)))}, "v.Ledger()()"
		}},
	}
}

const head = `// @ invariant sum(tree) == total
package %s

import (
%s)

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var total int64

// @ requires n >= 0 && total+n <= 9223372036854775807
// @ requires bal(tree, key)+n <= 9223372036854775807
// @ ensures  bal(tree, key) == old(bal(tree, key))+n
func Add(cur realm, key string, n int64) {
	prev := int64(0)
	if v := tree.Get(key); v != nil {
		prev = v.(int64)
	}
	tree.Set(key, prev+n)
	total += n
}

// @ ensures res0 == total
func Total() int64 {
	return total
}
`

const base = "gno.land/r/gnoprove/gen/"

type fixture struct {
	name, id string
	shapes   []stage
	esc      escape
}

// build renders a fixture, or reports it does not compose.
func (f fixture) build() (files map[string]string, ok bool) {
	v := &val{expr: "tree", typ: "*avl.Tree", cmp: true, imports: map[string]bool{}}
	for _, s := range f.shapes {
		if !s.apply(v) {
			return nil, false
		}
	}
	if f.esc.realm && (v.dollar || strings.Contains(v.typ, "$")) {
		return nil, false // the holder cannot name the victim's types
	}
	pv, pa := base+f.id+"v", base+f.id+"a"
	surface, grab := f.esc.emit(v)
	imps := "\t\"gno.land/p/nt/avl/v0\"\n"
	for _, p := range sortedKeys(v.imports) {
		imps += "\t\"" + p + "\"\n"
	}
	if f.esc.realm {
		imps += "\n\ta \"" + pa + "\"\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// PKGPATH: %s\n\n// Generated by exposure-gen: %s\n", pv, f.name)
	fmt.Fprintf(&b, head, f.id+"v", imps)
	for _, d := range append(v.decls, surface...) {
		b.WriteString("\n" + d + "\n")
	}
	for _, in := range v.inits {
		fmt.Fprintf(&b, "\nfunc init() {\n\t%s\n}\n", in)
	}
	// the holder: Grab takes the tree out, Mint writes it with no V entry
	var a strings.Builder
	fmt.Fprintf(&a, "// PKGPATH: %s\n\n// The holder. Not proved.\npackage %sa\n\nimport (\n\t\"gno.land/p/nt/avl/v0\"\n", pa, f.id)
	if !f.esc.realm {
		fmt.Fprintf(&a, "\n\tv \"%s\"\n", pv)
	}
	a.WriteString("@IMPORTS@)\n\nvar held *avl.Tree\n\n")
	if f.esc.realm {
		a.WriteString("var Held any\n\nfunc Take(cur realm, x any) {\n\tHeld = x\n}\n\n")
	}
	a.WriteString("func Grab(cur realm) {\n\tx0 := " + grab + "\n")
	h := "x0"
	for i := len(v.unwrap) - 1; i >= 0; i-- {
		ss, e := v.unwrap[i](h)
		for _, s := range ss {
			a.WriteString("\t" + s + "\n")
		}
		h = fmt.Sprintf("x%d", len(v.unwrap)-i)
		fmt.Fprintf(&a, "\t%s := %s\n", h, e)
	}
	fmt.Fprintf(&a, "\theld = %s\n}\n\n", h)
	a.WriteString("func Mint(cur realm) {\n\theld.Set(\"a\", int64(100))\n}\n\n")
	a.WriteString("func Sum() int64 {\n\ts := int64(0)\n\theld.Iterate(\"\", \"\", func(_ string, x any) bool {\n\t\ts += x.(int64)\n\t\treturn false\n\t})\n\treturn s\n}\n")
	ai := ""
	for _, p := range sortedKeys(v.imports) {
		if strings.Contains(a.String(), filepath.Base(filepath.Dir(p))+".") {
			ai += "\t\"" + p + "\"\n"
		}
	}
	files = map[string]string{"v.gno": b.String(), "a.gno": strings.Replace(a.String(), "@IMPORTS@", ai, 1)}
	// the VM filetest, in the oracle/realms/chal104* layout
	run := base + f.id + "/run"
	touch := ""
	if f.esc.touch {
		touch = "\tv.Touch(cross(cur))\n"
	}
	files["oracle/gnomod.toml"] = fmt.Sprintf("module = \"%s%s\"\n\ngno = \"0.9\"\n", base, f.id)
	files["oracle/"+f.id+".gno"] = fmt.Sprintf("// Package %s runs the generated fixture %s.\npackage %s\n", f.id, f.name, f.id)
	files["oracle/v/v.gno"], files["oracle/a/a.gno"] = files["v.gno"], files["a.gno"]
	files["oracle/v/gnomod.toml"] = fmt.Sprintf("module = \"%s\"\n\ngno = \"0.9\"\n", pv)
	files["oracle/a/gnomod.toml"] = fmt.Sprintf("module = \"%s\"\n\ngno = \"0.9\"\n", pa)
	files["oracle/z_"+f.id+"_filetest.gno"] = fmt.Sprintf(`// PKGPATH: %s
package run

import (
	a "%s"
	v "%s"
)

func main(cur realm) {
	v.Add(cross(cur), "x", 5)
%s	a.Grab(cross(cur))
	a.Mint(cross(cur)) // no entry of v runs
	s := a.Sum()
	println("total", v.Total(), "sum", s, "invariant", v.Total() == s)
}

// Output:
// total 5 sum 105 invariant false
`, run, pa, pv, touch)
	return files, true
}

// controls: the tree never leaves; each must translate and not be refused.
var controls = map[string]string{
	"size":            "func Ledger() int {\n\treturn tree.Size()\n}",
	"fresh":           "func Ledger() *avl.Tree {\n\tt := avl.NewTree()\n\tt.Set(\"k\", int64(tree.Size()))\n\treturn t\n}",
	"unexported":      "type Box struct{ t *avl.Tree }\n\nvar b = &Box{t: tree}\n\nfunc Ledger() *Box {\n\treturn b\n}",
	"local_closure":   "func Ledger() int {\n\tt := tree\n\tf := func() int { return t.Size() }\n\treturn f()\n}",
	"has":             "func Ledger() bool {\n\treturn tree.Has(\"x\")\n}",
	"other_var":       "var other = avl.NewTree()\n\nvar keep *avl.Tree\n\nfunc init() { keep = tree }\n\nfunc Ledger() *avl.Tree {\n\treturn other\n}",
	"count_cb":        "func Ledger() int {\n\tn := 0\n\ttree.Iterate(\"\", \"\", func(_ string, _ any) bool {\n\t\tn++\n\t\treturn false\n\t})\n\treturn n\n}",
	"typeswitch":      "func Ledger() int {\n\tvar x any = tree\n\tswitch t := x.(type) {\n\tcase *avl.Tree:\n\t\treturn t.Size()\n\t}\n\treturn 0\n}",
	"maplen":          "func Ledger() int {\n\tm := map[string]*avl.Tree{\"k\": tree}\n\treturn len(m)\n}",
	"own_unexp_slice": "var kept = []*avl.Tree{tree}\n\nfunc Ledger() int {\n\treturn len(kept)\n}",
	"get_value":       "func Ledger() any {\n\treturn tree.Get(\"x\")\n}",
	"struct_copy_int": "type Stat struct{ N int }\n\nfunc Ledger() Stat {\n\treturn Stat{N: tree.Size()}\n}",
}

func main() {
	out := flag.String("out", "", "directory to write the fixtures into")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage: exposure-gen -out <dir>")
		os.Exit(2)
	}
	lits, cons, binds, calls := literals(), containers(), bindings(), calls()
	singles := append(append(append(append([]stage{}, lits...), cons...), binds...), calls...)
	escs := escapes()
	var fs []fixture
	seen := map[string]bool{}
	add := func(shapes []stage, e escape) {
		var ns []string
		for _, s := range shapes {
			ns = append(ns, s.class+"_"+s.name)
		}
		ns = append(ns, "e_"+e.name)
		name := strings.Join(ns, ".")
		if !seen[name] {
			seen[name] = true
			fs = append(fs, fixture{name: name, shapes: shapes, esc: e})
		}
	}
	for _, e := range escs {
		add(nil, e)
	}
	for _, s := range singles {
		add([]stage{s}, escs[0])
	}
	for _, e := range escs[1:] {
		for _, s := range append(append([]stage{}, lits...), cons...) {
			add([]stage{s}, e)
		}
	}
	// every container then every call form: the call carries the container
	for _, c := range cons {
		for _, d := range calls {
			add([]stage{c, d}, escs[0])
		}
	}
	// depth 2: a binding or a call, a container, an escape route, both orders
	rng := rand.New(rand.NewSource(111))
	pick := func(xs []stage) stage { return xs[rng.Intn(len(xs))] }
	carriers := append(append([]stage{}, lits...), cons...)
	movers := append(append([]stage{}, binds...), calls...)
	for i := 0; i < 160; i++ {
		e := escs[rng.Intn(len(escs))]
		m, c := pick(movers), pick(carriers)
		if rng.Intn(2) == 0 {
			add([]stage{m, c}, e)
		} else {
			add([]stage{c, m}, e)
		}
	}
	check(os.MkdirAll(*out, 0o755))
	n := 0
	for _, f := range fs {
		f.id = fmt.Sprintf("g%03d", n)
		files, ok := f.build()
		if !ok {
			continue
		}
		n++
		write(filepath.Join(*out, f.name), files)
	}
	var cs []string
	for k := range controls {
		cs = append(cs, k)
	}
	sort.Strings(cs)
	for i, k := range cs {
		id := fmt.Sprintf("k%02d", i)
		src := fmt.Sprintf("// PKGPATH: %s\n\n// Generated by exposure-gen: control %s (the tree never leaves)\n", base+id+"v", k) +
			fmt.Sprintf(head, id+"v", "\t\"gno.land/p/nt/avl/v0\"\n") + "\n" + controls[k] + "\n"
		write(filepath.Join(*out, "ctl-"+k), map[string]string{"v.gno": src})
	}
	fmt.Printf("exposure-gen: %d fixtures, %d controls in %s\n", n, len(cs), *out)
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func write(dir string, files map[string]string) {
	for p, s := range files {
		full := filepath.Join(dir, p)
		check(os.MkdirAll(filepath.Dir(full), 0o755))
		check(os.WriteFile(full, []byte(s), 0o644))
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
