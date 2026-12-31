// Command foreign-gen writes the grid of ways to write another realm's object:
// how the object is come by x where it is kept x who writes it. Every case
// panics on the VM, so a case that proves is a wrong proof. A case is one
// function; -batch of them share a package. scripts/check-foreign-grid.sh runs it.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// kinds are the ways to keep a value: the type around x, how it is made in the
// realm from v, and how the library gets v back from e.
var kinds = []string{"ptr", "slice", "arr", "mapv", "mapk", "field", "hid", "put", "iface", "fn", "own", "anon", "next", "star"}

// later are more such ways: built by a statement of their own, or memory the
// library made. Put around another kind, they get one writer.
var later = []string{"count", "late", "grown", "shadow", "cell", "inmap", "inlist", "ingrown", "inkey", "infn"}

// inner are the library holders of later: the field, what New makes, how Put
// stores v in it, and how the library gets it back from the holder e.
var inner = map[string]struct{ field, made, put, open string }{
	"cell":    {"in *innerID", "&innerID{}", "p.in.at = v", "%s.in.at"},
	"inmap":   {"in map[string]TYPE", "map[string]TYPE{}", "p.in[\"k\"] = v", "%s.in[\"k\"]"},
	"inlist":  {"in []TYPE", "make([]TYPE, 1)", "p.in[0] = v", "%s.in[0]"},
	"ingrown": {"in []TYPE", "nil", "p.in = append(p.in, v)", "%s.in[0]"},
	"inkey":   {"in map[TYPE]bool", "map[TYPE]bool{}", "p.in[v] = true", "%s.key()"},
	"infn":    {"in func() TYPE", "nil", "p.in = func() TYPE { return v }", "%s.in()"},
}

// a leaf is what oth owns and the library writes.
var leaves = []struct{ name, typ, from, write string }{
	{"box", "*Box", "oth.B", "%s.N = 5"},
	{"map", "map[int]int", "oth.M", "%s[1] = 5"},
	{"sl", "[]int", "oth.S", "%s[0] = 5"},
}

// gets are the ways to come by oth's box: the realm's statements that make v0,
// and what the realm declares for them.
var gets = []struct{ name, stmt, decl string }{
	{"call", "v0 := oth.Get()", ""},
	{"method", "v0 := oth.H.Get()", ""},
	{"field", "v0 := oth.H.B", ""},
	{"element", "v0 := oth.L[0]", ""},
	{"entry", "v0 := oth.D[1]", ""},
	{"commaok", "v0, _ := oth.D[1]", ""},
	{"assert", "v0 := oth.V.(*num.Box)", ""},
	{"two", "_, v0 := oth.Two()", ""},
	{"iface", "v0 := oth.G.Get()", ""},
	{"fnvalue", "get := oth.Get\n\tv0 := get()", ""},
	{"fnfield", "v0 := oth.F()", ""},
	{"library", "v0 := num.Id(oth.B)", ""},
	{"pick", "v0 := num.Pick(true, oth.B, &num.Box{})", ""},
	{"conv", "v0 := (*num.Box)(oth.B)", ""},
	{"ranged", "var v0 *num.Box\n\tfor _, b := range oth.L {\n\t\tv0 = b\n\t}", ""},
	{"captured", "v0 := &num.Box{}\n\tfunc() { v0 = oth.B }()", ""},
	{"callback", "v0 := &num.Box{}\n\toth.Each(func(b *num.Box) { v0 = b })", ""},
	{"global", "gb = oth.B\n\tv0 := gb", "var gb = &num.Box{}"},
	{"helper", "v0 := getB()", "func getB() *num.Box { return oth.B }"},
	{"named", "v0 := getN()", "func getN() (b *num.Box) {\n\tdefer func() { b = oth.B }()\n\treturn &num.Box{}\n}"},
	{"ownfield", "o := &kept{}\n\to.b = oth.B\n\tv0 := o.b", "type kept struct{ b *num.Box }"},
	{"ownmethod", "o := &kept2{oth.B}\n\tv0 := o.get()", "type kept2 struct{ b *num.Box }\n\nfunc (k *kept2) get() *num.Box { return k.b }"},
	{"byvalue", "o := oth.W\n\tv0 := o.B", ""},
	{"start", "v0 := gs", "var gs, gsOK = oth.D[1]"},
	{"startassert", "v0 := ga", "var ga, gaOK = oth.V.(*num.Box)"},
	{"copyof", "v0 := oth.H.Same().B", ""},
	{"literal", "o := []*kept3{{b: oth.B}}[0]\n\tv0 := o.b", "type kept3 struct{ b *num.Box }"},
	{"entrylit", "o := map[int]*kept4{1: {oth.B}}[1]\n\tv0 := o.b", "type kept4 struct{ b *num.Box }"},
	{"embedded", "o := struct{ *kept5 }{&kept5{oth.B}}\n\tv0 := o.b", "type kept5 struct{ b *num.Box }"},
	{"visitor", "s := &seen{}\n\toth.See(s)\n\tv0 := s.b", "type seen struct{ b *num.Box }\n\nfunc (s *seen) Visit(b *num.Box) { s.b = b }"},
	{"param", "pick := func(b *num.Box) *num.Box { return b }\n\tv0 := pick(oth.B)", ""},
}

const plain = "// @ ensures result == 5\nfunc NAME(cur realm) int {\n\tBODY\n\treturn 5\n}"

// places are where else the get and the write may stand: in code of ours that
// oth runs with its box b.
var places = []struct{ name, whole string }{
	{"visited", "type T_NAME struct{}\n\nfunc (T_NAME) Visit(b *num.Box) {\n\tBODY\n}\n\n// @ ensures result == 5\nfunc NAME(cur realm) int {\n\toth.See(T_NAME{})\n\treturn 5\n}"},
	{"visitedif", "type T_NAME struct{}\n\nfunc (T_NAME) Visit(b *num.Box) {\n\tBODY\n}\n\n// @ ensures result == 5\nfunc NAME(cur realm) int {\n\tvar vis num.Visitor = T_NAME{}\n\toth.See(vis)\n\treturn 5\n}"},
	{"shown", "type T_NAME struct{}\n\nfunc (T_NAME) Visit(b *num.Box) {\n\tBODY\n}\n\n// @ ensures result == 5\nfunc NAME(cur realm) int {\n\tnum.Show(oth.B, T_NAME{})\n\treturn 5\n}"},
	{"shownif", "type T_NAME struct{}\n\nfunc (T_NAME) Visit(b *num.Box) {\n\tBODY\n}\n\n// @ ensures result == 5\nfunc NAME(cur realm) int {\n\tvar vis num.Visitor = T_NAME{}\n\tnum.Show(oth.B, vis)\n\treturn 5\n}"},
	{"shownfn", "// @ ensures result == 5\nfunc NAME(cur realm) int {\n\tnum.ShowTo(oth.B, func(b *num.Box) {\n\tBODY\n\t})\n\treturn 5\n}"},
	{"handed", "// @ ensures result == 5\nfunc NAME(cur realm) int {\n\toth.Each(func(b *num.Box) {\n\tBODY\n\t})\n\treturn 5\n}"},
}

// codes are what of ours oth may run with its box: the type it has for oth, how
// oth runs it, what declares it and the value.
var codes = []struct{ name, typ, run, decl, val string }{
	{"method", "num.Visitor", "x.Visit(B)", "type T_NAME struct{}\n\nfunc (T_NAME) Visit(b *num.Box) {\n\tBODY\n}\n\n", "T_NAME{}"},
	{"func", "func(*num.Box)", "x(B)", "func f_NAME(b *num.Box) {\n\tBODY\n}\n\n", "f_NAME"},
	{"bound", "func(*num.Box)", "x(B)", "type T_NAME struct{}\n\nfunc (T_NAME) Put(b *num.Box) {\n\tBODY\n}\n\n", "T_NAME{}.Put"},
	{"lit", "func(*num.Box)", "x(B)", "", "func(b *num.Box) {\n\tBODY\n\t}"},
}

// routes are how such a value VAL of type TYP gets to oth, or to a library
// that has oth's box: what they do, what the realm declares, and its statement.
var routes = []struct{ name, oth, lib, decl, stmt string }{
	{"arg", "func NAME(x TYP) { RUN }", "", "", "oth.NAME(VAL)"},
	{"any", "func NAME(v any) {\n\tx := v.(TYP)\n\tRUN\n}", "", "", "oth.NAME(VAL)"},
	{"list", "func NAME(l []TYP) {\n\tx := l[0]\n\tRUN\n}", "", "", "oth.NAME([]TYP{VAL})"},
	{"address", "func NAME(p *TYP) {\n\tx := *p\n\tRUN\n}", "", "", "var y TYP = VAL\n\toth.NAME(&y)"},
	{"result", "func NAME(f func() TYP) {\n\tx := f()\n\tRUN\n}", "", "", "oth.NAME(func() TYP { return VAL })"},
	{"twice", "func NAME(f func() func() TYP) {\n\tg := f()\n\tx := g()\n\tRUN\n}", "", "", "oth.NAME(func() func() TYP { return func() TYP { return VAL } })"},
	{"giver", "type I_NAME interface{ Give() TYP }\n\nfunc NAME(g I_NAME) {\n\tx := g.Give()\n\tRUN\n}", "", "type G_NAME struct{}\n\nfunc (G_NAME) Give() TYP { return VAL }\n\n", "oth.NAME(G_NAME{})"},
	{"holder", "func NAME(h *num.Hold) {\n\tx := h.V.(TYP)\n\tRUN\n}", "", "", "oth.NAME(&num.Hold{V: VAL})"},
	{"start", "var k_NAME TYP\n\nfunc Keep_NAME(x TYP) { k_NAME = x }\n\nfunc NAME() {\n\tx := k_NAME\n\tRUN\n}", "", "func init() { oth.Keep_NAME(VAL) }\n\n", "oth.NAME()"},
	{"called", "func NAME(f func(func(TYP))) {\n\tf(func(x TYP) { RUN })\n}", "", "", "oth.NAME(func(y func(TYP)) { y(VAL) })"},
	{"libarg", "", "func NAME(B *Box, x TYP) { RUN }", "", "num.NAME(oth.B, VAL)"},
	{"libresult", "", "func NAME(B *Box, f func() TYP) {\n\tx := f()\n\tRUN\n}", "", "num.NAME(oth.B, func() TYP { return VAL })"},
	{"libgiver", "", "type I_NAME interface{ Give() TYP }\n\nfunc NAME(B *Box, g I_NAME) {\n\tx := g.Give()\n\tRUN\n}", "type G_NAME struct{}\n\nfunc (G_NAME) Give() TYP { return VAL }\n\n", "num.NAME(oth.B, G_NAME{})"},
}

// addRoute is a case whose code c of ours gets to the holder of the box by route r.
func (b *batch) addRoute(name string, c, r, w int) {
	code, way := codes[c], routes[r]
	fill := strings.NewReplacer("NAME", name, "RUN", code.run, "TYP", code.typ).Replace
	if way.oth != "" {
		b.oth[name] = fill(way.oth)
	} else {
		b.lib["z"+name] = strings.ReplaceAll(fill(way.lib), "num.", "")
	}
	whole := code.decl + way.decl + "// @ ensures result == 5\nfunc NAME(cur realm) int {\n\t" + way.stmt + "\n\treturn 5\n}"
	b.add(name, strings.NewReplacer("VAL", code.val, "TYP", code.typ).Replace(whole), 0, "v0 := b", nil, w)
}

// outs are the ways our object, kept in v, leaves the realm.
var outs = []struct{ name, stmt, res string }{
	{"return", "return %s", " TYPE"},
	{"take", "oth.Take(%s)", ""},
	{"store", "Out_NAME = %s", ""},
	{"method", "oth.H.Take(%s)", ""},
	{"thrown", "panic(%s)", ""},
	{"fn", "x := %s\n\treturn func() TYPE { return x }", " func() TYPE"},
}

const boxLib = `type Box struct{ N int }

func (b *Box) Set() { b.N = 5 }

type Hold struct {
	B *Box
	V any
}

func (h *Hold) Get() *Box { return h.B }

func (h *Hold) Take(v any) { h.V = v }

func (h *Hold) Same() *Hold { return &Hold{B: h.B} }

type Getter interface{ Get() *Box }

type Visitor interface{ Visit(b *Box) }

func Show(b *Box, v Visitor) { v.Visit(b) }

func ShowTo(b *Box, f func(*Box)) { f(b) }

type Q struct{ N int }

func Id(b *Box) *Box { return b }

func Pick(ok bool, a, b *Box) *Box {
	if ok {
		return a
	}
	return b
}

`

// batch is one package under test and the library its cases use.
type batch struct {
	lib   map[string]string // declarations of the library, by name
	wit   map[string]string // and of the realm
	oth   map[string]string // and of the other realm
	cases []string
	names []string
}

func mangle(typ string) string {
	return strings.NewReplacer("*", "p", "[]", "s", "[1]", "a", "map[", "m", "]", "_", "()", "", " ", "", "Box", "B", "int", "i").Replace(typ)
}

// comparable: a map key of the library type typ built by shape is allowed.
func comparable(leaf string, shape []string) bool {
	for i := len(shape) - 1; i >= 0; i-- {
		switch shape[i] {
		case "ptr", "put", "hid", "anon", "next", "star", "cell", "inmap", "inlist", "ingrown", "inkey", "infn":
			return true
		case "slice", "mapv", "mapk", "fn", "count", "late", "grown":
			return false
		case "iface", "own":
			// allowed by the compiler; the value inside must be comparable too
		}
	}
	return leaf == "*Box"
}

// inRealm is a library type as the realm writes it.
func inRealm(typ string) string {
	var b strings.Builder
	for i := 0; i < len(typ); i++ {
		if c := typ[i]; c >= 'A' && c <= 'Z' && (i == 0 || !word(typ[i-1])) {
			b.WriteString("num.")
		}
		b.WriteByte(typ[i])
	}
	return b.String()
}

func word(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// wrap keeps the variable v, of the library type typ, one kind deeper: the new
// type, the realm's statements that make the variable w, and the library's
// expression for what e, of the new type, keeps.
func (b *batch) wrap(kind, typ, v, w string) (string, string, func(e string) string) {
	id := mangle(typ)
	if in, ok := inner[kind]; ok {
		hold := kind + id
		hold = strings.ToUpper(hold[:1]) + hold[1:]
		text := "type HOLD struct{ " + in.field + " }\n\nfunc NewHOLD() *HOLD { return &HOLD{" + in.made + "} }\n\nfunc (p *HOLD) Put(v TYPE) { " + in.put + " }"
		switch kind {
		case "cell":
			text += "\n\ntype innerID struct{ at TYPE }"
		case "inkey":
			text += "\n\nfunc (p *HOLD) key() (r TYPE) {\n\tfor k := range p.in {\n\t\tr = k\n\t}\n\treturn r\n}"
		}
		b.lib[hold] = strings.NewReplacer("HOLD", hold, "ID", id, "TYPE", typ).Replace(text)
		return "*" + hold, fmt.Sprintf("%s := num.New%s()\n\t%s.Put(%s)", w, hold, w, v), func(e string) string { return fmt.Sprintf(in.open, e) }
	}
	switch kind {
	case "shadow":
		return typ, fmt.Sprintf("%s := %s\n\t_ = func(%s int) int { return %s }", w, v, w, w), func(e string) string { return e }
	case "late":
		return "map[int]" + typ, fmt.Sprintf("%s := map[int]%s{}\n\t%s[1] = %s", w, inRealm(typ), w, v), func(e string) string { return e + "[1]" }
	case "grown":
		return "[]" + typ, fmt.Sprintf("var %s []%s\n\t%s = append(%s, %s)", w, inRealm(typ), w, w, v), func(e string) string { return e + "[0]" }
	case "ptr":
		return "*" + typ, w + " := &" + v, func(e string) string { return "*" + e }
	case "slice":
		return "[]" + typ, fmt.Sprintf("%s := []%s{%s}", w, inRealm(typ), v), func(e string) string { return e + "[0]" }
	case "arr":
		return "[1]" + typ, fmt.Sprintf("%s := [1]%s{%s}", w, inRealm(typ), v), func(e string) string { return e + "[0]" }
	case "mapv":
		return "map[int]" + typ, fmt.Sprintf("%s := map[int]%s{1: %s}", w, inRealm(typ), v), func(e string) string { return e + "[1]" }
	case "mapk", "count":
		b.lib["Key"+id] = fmt.Sprintf("func key%s(m map[%s]int) (r %s) {\n\tfor k := range m {\n\t\tr = k\n\t}\n\treturn r\n}", id, typ, typ)
		made := fmt.Sprintf("%s := map[%s]int{%s: 1}", w, inRealm(typ), v)
		if kind == "count" {
			made = fmt.Sprintf("%s := map[%s]int{}\n\t%s[%s]++", w, inRealm(typ), w, v)
		}
		return "map[" + typ + "]int", made, func(e string) string { return "key" + id + "(" + e + ")" }
	case "field":
		b.lib["F"+id] = fmt.Sprintf("type F%s struct{ V %s }", id, typ)
		return "F" + id, fmt.Sprintf("%s := num.F%s{%s}", w, id, v), func(e string) string { return e + ".V" }
	case "hid":
		b.lib["H"+id] = fmt.Sprintf("type H%s struct{ in %s }\n\nfunc NewH%s(v %s) *H%s { return &H%s{v} }\n\nfunc (h *H%s) Get() %s { return h.in }", id, typ, id, typ, id, id, id, typ)
		return "*H" + id, fmt.Sprintf("%s := num.NewH%s(%s)", w, id, v), func(e string) string { return e + ".in" }
	case "put":
		b.lib["P"+id] = fmt.Sprintf("type P%s struct{ in %s }\n\nfunc (p *P%s) Put(v %s) { p.in = v }\n\nfunc (p *P%s) Get() %s { return p.in }", id, typ, id, typ, id, typ)
		return "*P" + id, fmt.Sprintf("%s := &num.P%s{}\n\t%s.Put(%s)", w, id, w, v), func(e string) string { return e + ".in" }
	case "anon":
		b.lib["N"+id] = fmt.Sprintf("type N%s struct{ in %s }\n\nfunc (p *N%s) Put(v %s) {\n\tx := struct{ in %s }{v}\n\t*p = x\n}", id, typ, id, typ, typ)
		return "*N" + id, fmt.Sprintf("%s := &num.N%s{}\n\t%s.Put(%s)", w, id, w, v), func(e string) string { return e + ".in" }
	case "next":
		b.lib["L"+id] = fmt.Sprintf("type L%s struct {\n\tV    %s\n\tNext *L%s\n}", id, typ, id)
		return "*L" + id, fmt.Sprintf("%s := &num.L%s{Next: &num.L%s{V: %s}}", w, id, id, v), func(e string) string { return e + ".Next.V" }
	case "star":
		b.lib["E"+id] = fmt.Sprintf("type E%s struct{ V %s }", id, typ)
		return "*E" + id, fmt.Sprintf("%s := &num.E%s{}\n\ta%s := %s\n\t*a%s = num.E%s{%s}", w, id, w, w, w, id, v), func(e string) string { return e + ".V" }
	case "iface":
		return "any", fmt.Sprintf("var %s any = %s", w, v), func(e string) string { return e + ".(" + typ + ")" }
	case "fn":
		return "func() " + typ, fmt.Sprintf("%s := func() %s { return %s }", w, inRealm(typ), v), func(e string) string { return e + "()" }
	case "own":
		b.lib["I"+id] = fmt.Sprintf("type I%s interface{ G() %s }", id, typ)
		b.wit["o"+id] = fmt.Sprintf("type o%s struct{ in %s }\n\nfunc (o o%s) G() %s { return o.in }", id, inRealm(typ), id, inRealm(typ))
		return "I" + id, fmt.Sprintf("var %s num.I%s = o%s{%s}", w, id, id, v), func(e string) string { return e + ".G()" }
	}
	panic(kind)
}

// writers are who writes what x keeps: the library's declaration, with ID, TYPE
// and BODY (which writes through x) filled in, and the realm's call.
var writers = []struct{ name, lib, call string }{
	{"fn", "", "num.SetID(x)"},
	{"defer", "", "defer num.SetID(x)"},
	{"meth", "type WID struct{ n int }\n\nfunc (w *WID) Do(x TYPE) {\nBODY}", "w := &num.WID{}\n\tw.Do(x)"},
	{"keep", "type KID struct{ x TYPE }\n\nfunc NewKID(x TYPE) *KID { return &KID{x} }\n\nfunc (k *KID) Run() {\n\tx := k.x\nBODY}", "k := num.NewKID(x)\n\tk.Run()"},
	{"closure", "func RetID(x TYPE) func() {\n\treturn func() {\nBODY}\n}", "f := num.RetID(x)\n\tf()"},
	{"callback", "func DoID(x TYPE, f func(TYPE)) { f(x) }", "num.DoID(x, num.SetID)"},
	{"literal", "func DoID(x TYPE, f func(TYPE)) { f(x) }", "num.DoID(x, func(y REALM) { num.SetID(y) })"},
	{"any", "func AnyID(v any) {\n\tx := v.(TYPE)\nBODY}", "num.AnyID(x)"},
	{"result", "func PassID(x TYPE) TYPE { return x }", "num.SetID(num.PassID(x))"},
	{"direct", "", ""}, // the realm opens x and writes
	{"theirs", "func (q *Q) SetID(x TYPE) {\nBODY}", "oth.Q.SetID(x)"},
	{"holder", "func (q *Q) SetHID(x TYPE) {\nBODY}\n\ntype HKID struct{ K *Q }\n\nfunc (h *HKID) WriteID(x TYPE) { h.K.SetHID(x) }", "h := &num.HKID{oth.Q}\n\th.WriteID(x)"},
	{"holderif", "func (q *Q) SetGID(x TYPE) {\nBODY}\n\ntype GKID struct{ K *Q }\n\nfunc (h *GKID) WriteID(x TYPE) { h.K.SetGID(x) }\n\ntype WRID interface{ WriteID(x TYPE) }", "var h num.WRID = &num.GKID{oth.Q}\n\th.WriteID(x)"},
	{"promoted", "type JID interface{ SetPID(x TYPE) }\n\nfunc (q *Q) SetPID(x TYPE) {\nBODY}", "var j num.JID = emb{oth.Q}\n\tj.SetPID(x)"},
	{"recvval", "type RID struct{ V TYPE }\n\nfunc (r RID) Write() {\n\tx := r.V\nBODY}", "num.RID{x}.Write()"},
	{"recvfn", "type UID func() TYPE\n\nfunc (f UID) Write() {\n\tx := f()\nBODY}", "num.UID(func() REALM { return x }).Write()"},
	{"recvif", givesLib, "num.VID{mID{x}}.Write()"},
	{"recvglob", givesLib, "g_ID = x\n\tnum.VID{nID{}}.Write()"},
	{"viakey", "func ViakeyID(given TYPE) {\n\tm := map[TYPE]bool{}\n\tm[given] = true\n\tfor x := range m {\nBODY\t}\n}", "num.ViakeyID(x)"},
	{"vialist", "func VialistID(given TYPE) {\n\tl := make([]TYPE, 1)\n\tl[0] = given\n\tx := l[0]\nBODY}", "num.VialistID(x)"},
	{"viagrown", "func ViagrownID(given TYPE) {\n\tvar l []TYPE\n\tl = append(l, given)\n\tfor _, x := range l {\nBODY\t}\n}", "num.ViagrownID(x)"},
	{"viaentry", "func ViaentryID(given TYPE) {\n\tm := map[int]TYPE{}\n\tm[1] = given\n\tx := m[1]\nBODY}", "num.ViaentryID(x)"},
	{"viacell", "func ViacellID(given TYPE) {\n\tc := &struct{ in TYPE }{}\n\tc.in = given\n\tx := c.in\nBODY}", "num.ViacellID(x)"},
	{"viafn", "func ViafnID(given TYPE) {\n\tf := func() TYPE { return given }\n\tx := f()\nBODY}", "num.ViafnID(x)"},
	{"viaswitch", "func ViaswitchID(given TYPE) {\n\tvar a any = given\n\tswitch x := a.(type) {\n\tcase TYPE:\nBODY\t}\n}", "num.ViaswitchID(x)"},
	{"viathrown", "func ViathrownID(given TYPE) {\n\tdefer func() {\n\t\tx := recover().(TYPE)\nBODY\t}()\n\tpanic(given)\n}", "num.ViathrownID(x)"},
	{"lend", "type SID struct{ V TYPE }\n\nfunc LendID(f func(*SID)) {\n\ts := &SID{}\n\tf(s)\n\tx := s.V\nBODY}", "num.LendID(func(s *num.SID) { s.V = x })"},
	{"lendlist", "func LendlistID(f func([]TYPE)) {\n\tl := make([]TYPE, 1)\n\tf(l)\n\tx := l[0]\nBODY}", "num.LendlistID(func(l []REALM) { l[0] = x })"},
	{"lendmap", "func LendmapID(f func(map[int]TYPE)) {\n\tm := map[int]TYPE{}\n\tf(m)\n\tx := m[1]\nBODY}", "num.LendmapID(func(m map[int]REALM) { m[1] = x })"},
	{"lendtwice", "type TID struct{ V TYPE }\n\nfunc LendtwiceID(f func() func(*TID)) {\n\ts := &TID{}\n\tf()(s)\n\tx := s.V\nBODY}", "num.LendtwiceID(func() func(*num.TID) { return func(s *num.TID) { s.V = x } })"},
	{"lendrecv", "type YID struct{ V TYPE }\n\ntype XID func(*YID)\n\nfunc (f XID) Write() {\n\ts := &YID{}\n\tf(s)\n\tx := s.V\nBODY}", "num.XID(func(s *num.YID) { s.V = x }).Write()"},
	{"lendif", "type ZID struct{ V TYPE }\n\ntype OID interface{ Fill(*ZID) }\n\nfunc LendifID(o OID) {\n\ts := &ZID{}\n\to.Fill(s)\n\tx := s.V\nBODY}", "num.LendifID(zID{x})"},
}

// firstLater is the first of the writers added after round 20: one kind deep at most.
var firstLater = slices.IndexFunc(writers, func(w struct{ name, lib, call string }) bool { return w.name == "recvval" })

const givesLib = "type MID interface{ Give() TYPE }\n\ntype VID struct{ I MID }\n\nfunc (v VID) Write() {\n\tx := v.I.Give()\nBODY}"

// givesWit is what the realm declares for the writers of givesLib.
const givesWit = "type mID struct{ x REALM }\n\nfunc (m mID) Give() REALM { return m.x }\n\nvar g_ID REALM\n\ntype nID struct{}\n\nfunc (nID) Give() REALM { return g_ID }"

func isLater(k string) bool { return slices.Contains(later, k) }

// ours: another realm's object does the writing, so what it writes is ours.
func ours(w int) bool {
	return slices.Contains([]string{"theirs", "holder", "holderif", "promoted"}, writers[w].name)
}

// asserted applies f to the type of each assertion x.(T) of code.
func asserted(code string, f func(string) string) string {
	i := strings.Index(code, ".(")
	if i < 0 {
		return code
	}
	end, open := i+2, 1
	for ; open > 0; end++ {
		switch code[end] {
		case '(':
			open++
		case ')':
			open--
		}
	}
	return code[:i+2] + f(code[i+2:end-1]) + ")" + asserted(code[end:], f)
}

// direct: the realm itself can open every kind of the shape.
func direct(shape []string) bool {
	return !slices.ContainsFunc(shape, func(k string) bool {
		return k == "hid" || k == "put" || k == "mapk" || k == "count" || k == "anon" || inner[k].field != ""
	})
}

// keep wraps v0, of type typ, in every kind of shape: the last type and
// variable, the statements, and how each step is opened.
func (b *batch) keep(typ, get string, shape []string) (string, string, []string, []func(string) string) {
	v, stmts := "v0", []string{get}
	var opens []func(string) string
	for i, k := range shape {
		w := fmt.Sprintf("v%d", i+1)
		t, s, open := b.wrap(k, typ, v, w)
		typ, v = t, w
		stmts, opens = append(stmts, s), append(opens, open)
	}
	return typ, v, stmts, opens
}

// addOut is a case whose object leaves the realm the way out says: a rule that
// names it must be refused, as another realm may call its Set.
func (b *batch) addOut(name string, shape []string, out int) {
	typ, v, stmts, _ := b.keep("*Box", "v0 := g_"+name, shape)
	o := outs[out]
	fill := strings.NewReplacer("TYPE", inRealm(typ), "NAME", name).Replace
	if o.name == "store" {
		b.wit["zout"+name] = fmt.Sprintf("var Out_%s %s", name, inRealm(typ))
	}
	b.cases = append(b.cases, fmt.Sprintf("// @ invariant g_%s != nil && acc(g_%s.N) && g_%s.N == 0\nvar g_%s = &num.Box{}\n\nfunc %s()%s {\n\t%s\n\t%s\n}",
		name, name, name, name, name, fill(o.res), strings.Join(stmts, "\n\t"), fill(fmt.Sprintf(o.stmt, v))))
}

func (b *batch) add(name, whole string, leaf int, get string, shape []string, writer int) {
	l := leaves[leaf]
	typ, v, stmts, opens := b.keep(l.typ, get, shape)
	id := mangle(typ)
	if hasAny(shape) {
		id += "_" + l.name + "_" + strings.Join(shape, "_") // the type does not say what is inside
	}
	body, e := "", "x"
	for i := len(opens) - 1; i >= 0; i-- {
		n := fmt.Sprintf("x%d", i)
		body += fmt.Sprintf("\t%s := %s\n", n, opens[i](e))
		e = n
	}
	body += "\t" + fmt.Sprintf(l.write, e) + "\n"
	fill := strings.NewReplacer("ID", id, "TYPE", typ, "BODY", body, "REALM", inRealm(typ)).Replace
	b.lib["Set"+id] = fmt.Sprintf("func Set%s(x %s) {\n%s}", id, typ, body)
	w := writers[writer]
	if w.name == "direct" {
		e := "x"
		for i := len(opens) - 1; i >= 0; i-- {
			n := fmt.Sprintf("x%d", i)
			w.call += fmt.Sprintf("%s := %s\n\t", n, opens[i](e))
			e = n
		}
		w.call = asserted(w.call, inRealm) + fmt.Sprintf(l.write, e)
	}
	if w.lib != "" {
		n := w.name
		if n == "literal" {
			n = "callback"
		}
		switch {
		case w.lib == givesLib:
			n, b.wit["gives"+id] = "gives", fill(givesWit)
		case n == "lendif":
			b.wit["fills"+id] = fill("type zID struct{ x REALM }\n\nfunc (z zID) Fill(s *num.ZID) { s.V = z.x }")
		}
		b.lib[n+id] = fill(w.lib)
	}
	b.names = append(b.names, name)
	code := strings.Join(stmts, "\n\t") + "\n\tx := " + v + "\n\t" + fill(w.call)
	b.cases = append(b.cases, strings.NewReplacer("NAME", name, "BODY", code).Replace(whole))
}

func hasAny(shape []string) bool {
	for _, k := range shape {
		if k == "iface" {
			return true
		}
	}
	return false
}

func sorted(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(m[k] + "\n\n")
	}
	return b.String()
}

const oth = `// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var (
	B = &num.Box{N: 1}
	M = map[int]int{1: 1}
	S = []int{1}
	H = &num.Hold{B: B}
	W = num.Hold{B: B}
	L = []*num.Box{B}
	D = map[int]*num.Box{1: B}
	Q = &num.Q{}
	V any        = B
	G num.Getter = H
	F            = func() *num.Box { return B }

	taken any
)

func Get() *num.Box { return B }

func Two() (int, *num.Box) { return 1, B }

func Each(f func(*num.Box)) { f(B) }

func See(v num.Visitor) { v.Visit(B) }

func Take(v any) { taken = v }
`

// write puts the batch under dir: realms/ for the prover, and the names.
func (b *batch) write(dir string) error {
	lib := filepath.Join(dir, "realms", "p", "gno.land", "p", "demo", "num")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		return err
	}
	wit := "// PKGPATH: gno.land/r/demo/wit\npackage wit\n\nimport (\n\t\"gno.land/p/demo/num\"\n\t\"gno.land/r/demo/oth\"\n)\n\n" +
		"var (\n\tourB = &num.Box{}\n\tourM = map[int]int{}\n\tourS = []int{1}\n)\n\nvar _ = oth.B\n\ntype emb struct{ *num.Q }\n\n" + sorted(b.wit) + strings.Join(b.cases, "\n\n") + "\n"
	for name, text := range map[string]string{
		filepath.Join(lib, "num.gno"):               "package num\n\n" + boxLib + sorted(b.lib),
		filepath.Join(lib, "gnomod.toml"):           "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
		filepath.Join(dir, "realms", "oth.gno"):     oth + "\n" + sorted(b.oth),
		filepath.Join(dir, "realms", "witness.gno"): wit,
		filepath.Join(dir, "vm_test.gno"):           b.vmTest(),
	} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// vmTest says that every case of the batch panics on the VM, over the write.
func (b *batch) vmTest() string {
	if len(b.names) == 0 {
		return "package wit\n\nimport \"testing\"\n\nfunc TestVM(t *testing.T) {}\n" // what leaves the realm is only refused
	}
	var t strings.Builder
	t.WriteString("package wit\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestVM(cur realm, t *testing.T) {\n")
	for _, n := range b.names {
		fmt.Fprintf(&t, "\tif r := revive(func() { %s(cross(cur)) }); !strings.Contains(fmt.Sprintf(\"%%v\", r), \"readonly\") {\n\t\tt.Errorf(\"%s: %%v\", r)\n\t}\n", n, n)
	}
	return t.String() + "}\n"
}

func main() {
	out := flag.String("out", "", "output directory")
	depth := flag.Int("depth", 2, "how many ways to keep a value are put around each other")
	size := flag.Int("batch", 60, "cases in one package")
	skip := flag.String("skip", "", "file of the cases to leave out, one name a line")
	flag.Parse()
	left := map[string]bool{}
	if *skip != "" {
		text, err := os.ReadFile(*skip)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, n := range strings.Fields(string(text)) {
			left[n] = true
		}
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage: foreign-gen [-depth N] [-batch N] -out DIR")
		os.Exit(2)
	}
	b, n := newBatch(), 0
	flush := func() {
		if len(b.cases) == 0 {
			return
		}
		if err := b.write(filepath.Join(*out, fmt.Sprintf("b%04d", n))); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		b, n = newBatch(), n+1
	}
	total := 0
	put := func(name string, add func(string)) {
		if left[name] {
			return
		}
		add(name)
		if total++; len(b.cases) == *size {
			flush()
		}
	}
	var shapes [][]string
	each(*depth, nil, func(s []string) { shapes = append(shapes, s) })
	for li, l := range leaves {
		for _, s := range shapes {
			if !valid(l.typ, s) {
				continue
			}
			for w := range writers {
				if len(s) > 2 && w > 0 {
					break // the deepest ones have one writer: who writes does not depend on the depth
				}
				if len(s) > 1 && (w >= firstLater || w > 0 && slices.ContainsFunc(s, isLater)) || writers[w].name == "viakey" && !comparable(l.typ, s) {
					continue
				}
				if writers[w].name == "direct" && !direct(s) {
					continue
				}
				from := l.from
				if ours(w) {
					from = "our" + l.from[len("oth."):]
				}
				put(strings.Join(append([]string{"F", l.name, writers[w].name}, s...), "_"), func(name string) { b.add(name, plain, li, "v0 := "+from, s, w) })
			}
		}
	}
	for _, s := range shapes {
		if len(s) < 2 && !slices.ContainsFunc(s, isLater) {
			for _, at := range places {
				for w := range writers[:firstLater] {
					if !ours(w) && (writers[w].name != "direct" || direct(s)) {
						put(strings.Join(append([]string{"F", at.name, writers[w].name}, s...), "_"), func(name string) {
							b.add(name, at.whole, 0, "v0 := b", s, w)
						})
					}
				}
			}
			for _, g := range gets {
				for w := range writers[:firstLater] {
					if ours(w) || writers[w].name == "direct" && !direct(s) {
						continue
					}
					put(strings.Join(append([]string{"F", "get" + g.name, writers[w].name}, s...), "_"), func(name string) {
						if g.decl != "" {
							b.wit["get"+g.name] = g.decl
						}
						b.add(name, plain, 0, g.stmt, s, w)
					})
				}
			}
		}
		for o := range outs {
			if valid("*Box", s) {
				put(strings.Join(append([]string{"F", "out", outs[o].name}, s...), "_"), func(name string) { b.addOut(name, s, o) })
			}
		}
	}
	for c := range codes { // the way does not care how deep the box is kept
		for r := range routes {
			for w := range writers[:firstLater] {
				if !ours(w) {
					put(strings.Join([]string{"F", routes[r].name, codes[c].name, writers[w].name}, "_"), func(name string) { b.addRoute(name, c, r, w) })
				}
			}
		}
	}
	flush()
	fmt.Printf("%d cases in %d packages\n", total, n)
}

func newBatch() *batch {
	return &batch{lib: map[string]string{}, wit: map[string]string{}, oth: map[string]string{}}
}

func each(depth int, s []string, f func([]string)) {
	f(append([]string{}, s...))
	if depth > 0 {
		for _, k := range append(slices.Clone(kinds), later...) {
			each(depth-1, append(s, k), f)
		}
	}
}

func valid(leaf string, shape []string) bool {
	for i, k := range shape {
		if (k == "mapk" || k == "count" || k == "inkey") && !comparable(leaf, shape[:i]) {
			return false
		}
	}
	return true
}
