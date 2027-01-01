package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"strings"
)

// With -range every program stays inside the tested range (docs/vm-core.md §2):
// plain values, own objects with one holder, loops and helpers with rules.
// TestRandomProgramsInside, beside gnoprove, holds each one to it.

// rvar is a variable in reach; a list always holds two elements or more.
type rvar struct {
	name, t string
	ro      bool // a loop variable or a constant
}

type rcall struct {
	name    string
	params  []string
	results []string
	needs   string // a param must be this: "small" count, "pos"itive
}

type rgen struct {
	r       *rand.Rand
	id      int
	scopes  [][]rvar
	fields  []rvar // of S
	named   string // the type under N
	calls   []rcall
	out     strings.Builder
	depth   int
	budget  int
	fresh   int
	loops   int
	inLoop  int
	returns bool // the statement stands in P: it may return early
	realm   bool
	globals []rvar
	rules   []string        // standing ones, all true
	flat    []rvar          // of V, which a copy copies whole
	prior   string          // what stands before out, inside a loop
	alias   int             // second names of one object still to give
	lend    bool            // the value goes to a call, which keeps nothing
	lends   bool            // the text is of a helper, which gives its list back
	twisted map[string]bool // declarations that twists name
}

var (
	intTypes = []string{"int", "int", "int", "int64", "int32", "int16", "int8", "uint", "uint64", "uint32", "uint16", "uint8", "byte", "rune"}
	wide     = []string{"int", "int64", "int32", "rune"} // hold what the promises' numbers reach
)

func (g *rgen) p(n int) bool         { return g.r.Intn(100) < n }
func (g *rgen) next(s string) string { g.fresh++; return fmt.Sprintf("%s%d", s, g.fresh) }
func (g *rgen) s() string            { return fmt.Sprintf("S%d", g.id) }
func (g *rgen) n() string            { return fmt.Sprintf("N%d", g.id) }
func (g *rgen) v() string            { return fmt.Sprintf("V%d", g.id) }
func (g *rgen) k() string            { return fmt.Sprintf("K%d", g.id) }
func (g *rgen) push()                { g.scopes = append(g.scopes, nil); g.depth++ }
func (g *rgen) pop()                 { g.scopes = g.scopes[:len(g.scopes)-1]; g.depth-- }

func (g *rgen) line(f string, a ...any) {
	g.out.WriteString(strings.Repeat("\t", g.depth) + fmt.Sprintf(f, a...) + "\n")
}

func (g *rgen) text(s string, pairs ...string) {
	g.out.WriteString("\n" + strings.TrimLeft(strings.NewReplacer(pairs...).Replace(s), "\n"))
}

func (g *rgen) declare(name, t string, ro bool) {
	i := len(g.scopes) - 1
	g.scopes[i] = append(g.scopes[i], rvar{name, t, ro})
}

func (g *rgen) pick(xs ...string) string { return xs[g.r.Intn(len(xs))] }

func (g *rgen) vars(write bool, ok func(t string) bool) []rvar {
	seen := map[string]bool{}
	var out []rvar
	for i := len(g.scopes) - 1; i >= 0; i-- {
		for j := len(g.scopes[i]) - 1; j >= 0; j-- {
			v := g.scopes[i][j]
			if !seen[v.name] && !(write && v.ro) && ok(v.t) {
				out = append(out, v)
			}
			seen[v.name] = true
		}
	}
	return out
}

func (g *rgen) typeOf(name string) string {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		for _, v := range g.scopes[i] {
			if v.name == name {
				return v.t
			}
		}
	}
	return ""
}

func (g *rgen) isInt(t string) bool {
	return slices.Contains(intTypes, t) || t == g.n() && g.named != "string"
}
func (g *rgen) isStr(t string) bool { return t == "string" || t == g.n() && g.named == "string" }
func (g *rgen) scalar(t string) bool {
	return g.isInt(t) || g.isStr(t) || t == "bool"
}

// at splits a list, array or map type into what one element is.
func elem(t string) string {
	if i := strings.Index(t, "]"); i >= 0 && (t[0] == '[' || strings.HasPrefix(t, "map[")) {
		return t[i+1:]
	}
	return ""
}

func isList(t string) bool { return strings.HasPrefix(t, "[]") }
func isMap(t string) bool  { return strings.HasPrefix(t, "map[") }
func isArr(t string) bool  { return t != "" && t[0] == '[' && !isList(t) }

func (g *rgen) scalarType() string {
	switch n := g.r.Intn(20); {
	case n < 8:
		return "int"
	case n < 13:
		return g.pick(intTypes...)
	case n < 16:
		return "string"
	case n < 18:
		return "bool"
	}
	return g.n()
}

func (g *rgen) varType() string {
	switch n := g.r.Intn(20); {
	case n < 7:
		return g.scalarType()
	case n < 11:
		return "[]" + g.pick("int", "int", "uint8", "string", g.scalarType())
	case n < 13:
		return "[3]" + g.pick("int", "string", g.scalarType())
	case n < 14:
		return "map[" + g.pick("int", "string", "string") + "]" + g.pick("int", "int", "string", "bool", g.scalarType())
	case n < 15:
		return g.s()
	case n < 18:
		return "*" + g.s()
	case n < 19:
		return g.pick("", "*") + g.v()
	}
	return "*" + g.pick("int", g.scalarType())
}

func (g *rgen) index() string { return g.pick("0", "1") }

func (g *rgen) key(t string) string {
	if strings.HasPrefix(t, "map[string]") {
		return g.pick(`"a"`, `"b"`, `"ab"`, `""`)
	}
	return g.pick("0", "1", "2", "-1")
}

func (g *rgen) fieldsOf(t string) []rvar {
	switch strings.TrimPrefix(t, "*") {
	case g.s():
		return g.fields
	case g.v():
		return g.flat
	}
	return nil
}

// second says whether t, which two names would share, may get one more name.
func (g *rgen) second(t string) bool {
	if g.lend || !isList(t) && !isMap(t) && t[0] != '*' {
		return true
	}
	if g.alias <= 0 || g.inLoop > 0 || g.p(50) {
		return false
	}
	g.alias--
	return true
}

func (g *rgen) lent(t string, d int) string {
	was := g.lend
	g.lend = true
	defer func() { g.lend = was }()
	return g.val(t, d)
}

// borrowed: the list parameter of a helper that gives it back. What is appended
// to may be another list afterwards, and nothing is left to give back.
func (g *rgen) borrowed(name string) bool { return g.lends && (name == "a" || name == "b") }

// reads lists the ways to read a value of type t out of a variable.
func (g *rgen) reads(t string) []string {
	var out []string
	for _, v := range g.vars(false, func(string) bool { return true }) {
		switch {
		case v.t == t:
			out = append(out, v.name, v.name)
		case v.t == "*"+t:
			out = append(out, "*"+v.name)
		case elem(v.t) == t && isMap(v.t):
			out = append(out, v.name+"["+g.key(v.t)+"]")
		case elem(v.t) == t:
			out = append(out, v.name+"["+g.index()+"]")
		case g.fieldsOf(v.t) != nil:
			for _, f := range g.fieldsOf(v.t) {
				switch {
				case f.t == t && f.t[0] != '*' && !isList(t) && !isMap(t): // the list stays the object's own
					out = append(out, v.name+"."+f.name)
				case elem(f.t) == t && isMap(f.t):
					out = append(out, v.name+"."+f.name+"["+g.key(f.t)+"]")
				case elem(f.t) == t:
					out = append(out, v.name+"."+f.name+"["+g.index()+"]")
				}
			}
		}
		if t == "int" && (isList(v.t) || isMap(v.t) || g.isStr(v.t)) {
			out = append(out, "len("+v.name+")")
		}
	}
	return out
}

func (g *rgen) small(t string) string {
	switch t {
	case "int":
		return fmt.Sprint(g.r.Intn(12))
	case "string":
		return g.pick(`""`, `"a"`, `"ab"`, `"b\n"`, `"é"`, `"a // b"`, `"==>"`)
	case "bool":
		return g.pick("true", "false")
	}
	if g.isStr(t) {
		return t + "(" + g.pick(`"a"`, `"xy"`) + ")"
	}
	return fmt.Sprintf("%s(%d)", t, g.r.Intn(12))
}

// val is an expression of type t. What an operator stands beside is never a
// constant on both sides: Go would fold it, and refuse the overflow.
func (g *rgen) val(t string, d int) string {
	rs := g.reads(t)
	second := g.second(t)
	if t == g.s() || !second {
		rs = nil // a copy of an S would share the list it holds
	}
	if len(rs) > 0 && (d <= 0 || g.p(35)) {
		return g.pick(rs...)
	}
	d--
	switch {
	case g.isInt(t):
		if d < 0 || len(rs) == 0 && g.p(40) {
			if g.p(6) && t == "int" {
				return g.pick("9223372036854775807", "-9223372036854775808", "4611686018427387904")
			}
			return g.small(t)
		}
		if g.p(20) {
			from := g.pick(intTypes...)
			if x := g.reads(from); len(x) > 0 && from != t {
				return t + "(" + g.pick(x...) + ")"
			}
		}
		if g.p(20) {
			if c := g.call(t); c != "" {
				return c
			}
		}
		if len(rs) == 0 {
			return g.small(t)
		}
		a := g.pick(rs...)
		switch g.r.Intn(12) {
		case 0, 1, 2:
			return "(" + a + " + " + g.val(t, d) + ")"
		case 3, 4:
			return "(" + a + " - " + g.val(t, d) + ")"
		case 5:
			return "(" + g.val(t, d) + " - " + a + ")"
		case 6:
			return "(" + a + " * " + g.small(t) + ")"
		case 7:
			return "(" + a + g.pick(" / ", " % ") + g.pick("2", "3", "7") + ")"
		case 8:
			return "(" + a + g.pick(" & 6", " | 5", " ^ 3", " << 2", " >> 1", " &^ 2") + ")"
		case 9:
			return "(-" + a + ")"
		}
		return "(" + a + g.pick(" + 1", " - 1") + ")"
	case t == "bool":
		if d < 0 {
			return g.small(t)
		}
		switch g.r.Intn(9) {
		case 0:
			return "!" + g.val(t, d)
		case 1, 2:
			return "(" + g.val(t, d) + g.pick(" && ", " || ") + g.val(t, d) + ")"
		case 3:
			if x := g.reads("string"); len(x) > 0 {
				return "(" + g.pick(x...) + g.pick(" == ", " != ", " < ", " >= ") + g.val("string", d) + ")"
			}
		case 4:
			if x := g.vars(false, func(t string) bool { return t[0] == '*' || isMap(t) || isList(t) }); len(x) > 0 {
				return "(" + x[g.r.Intn(len(x))].name + g.pick(" == ", " != ") + "nil)"
			}
		case 5:
			if x := g.vars(false, isArr); len(x) > 0 {
				return "(" + x[0].name + " == " + g.val(x[0].t, 0) + ")"
			}
		case 6:
			if x := g.vars(false, func(t string) bool { return t[0] == '*' }); len(x) > 1 && x[0].t == x[1].t {
				return "(" + x[0].name + g.pick(" == ", " != ") + x[1].name + ")"
			}
		}
		it := g.pick("int", "int", g.pick(intTypes...), g.n())
		if !g.scalar(it) || len(g.reads(it)) == 0 {
			it = "int"
		}
		op := g.pick(" < ", " <= ", " == ", " != ", " > ", " >= ")
		if x := g.reads(it); len(x) > 0 {
			return "(" + g.pick(x...) + op + g.val(it, d) + ")"
		}
		return g.small(t)
	case g.isStr(t):
		if d < 0 || len(rs) == 0 {
			return g.small(t)
		}
		a := g.pick(rs...)
		switch g.r.Intn(6) {
		case 0, 1:
			return "(" + a + " + " + g.val(t, d) + ")"
		case 2:
			return "(" + g.small(t) + " + " + a + ")"
		case 3:
			return g.pick(a+"[:len("+a+")]", a+"["+g.small(t)+"]")[:len(a)] // just a, most often
		case 4:
			if t == "string" {
				return "strconv.Itoa(" + g.val("int", 0) + ")"
			}
		}
		return a
	case isList(t):
		if len(rs) > 0 && g.p(50) {
			v := rs[g.r.Intn(len(rs))]
			if g.borrowed(v) {
				return t + "{" + v + "[1], " + g.val(elem(t), d) + "}"
			}
			return g.pick("append("+v+", "+g.val(elem(t), d)+")", "append("+v+", "+g.val(elem(t), d)+")", v+"[:2]", v+"[len("+v+")-2:]", "append("+v+"[:1], "+g.val(elem(t), d)+")")
		}
		return t + "{" + g.val(elem(t), d) + ", " + g.val(elem(t), 0) + g.pick("", ", "+g.small(elem(t))) + "}"
	case isArr(t):
		return t + "{" + g.val(elem(t), d) + ", " + g.small(elem(t)) + "}"
	case isMap(t):
		if strings.HasPrefix(t, "map[string]") {
			return t + `{"a": ` + g.val(elem(t), d) + `, "b": ` + g.small(elem(t)) + "}"
		}
		return t + "{1: " + g.val(elem(t), d) + ", 2: " + g.small(elem(t)) + "}"
	case t == g.v():
		return t + "{" + g.flat[0].name + ": " + g.val(g.flat[0].t, d) + ", " + g.flat[1].name + ": " + g.val(g.flat[1].t, 0) + "}"
	case t == g.s():
		var fs []string
		for _, f := range g.fields {
			if f.t[0] == '*' {
				continue // nil: what a new object leads to is made by a statement
			}
			if was := g.scopes; isList(f.t) || isMap(f.t) { // a new list, which only it holds
				g.scopes = [][]rvar{nil}
				fs = append(fs, f.name+": "+g.val(f.t, 1))
				g.scopes = was
				continue
			}
			if g.p(70) {
				fs = append(fs, f.name+": "+g.val(f.t, 0))
			}
		}
		return t + "{" + strings.Join(fs, ", ") + "}"
	case t == "*"+g.s():
		if v := g.vars(true, func(x string) bool { return x == g.s() }); len(v) > 0 && second && g.p(40) && !g.ruled(v[0].name) {
			return "&" + v[0].name
		}
		if g.p(25) {
			if c := g.call(t); c != "" {
				return c
			}
		}
		return "&" + g.val(g.s(), 0+d)
	case t[0] == '*':
		if v := g.vars(true, func(x string) bool { return x == t[1:] }); len(v) > 0 && second && !g.isGlobal(v[0].name) && !g.ruled(v[0].name) && !(g.realm && v[0].name == "a") {
			return "&" + v[0].name
		}
		return "new(" + t[1:] + ")"
	}
	panic(t)
}

// paid is the rule Pay<id> needs and keeps.
func (g *rgen) paid() string {
	return fmt.Sprintf("0 <= paid%d && paid%d <= tot%d", g.id, g.id, g.id)
}

// ruled: a loop's rule names v, and none may once its address is taken.
func (g *rgen) ruled(v string) bool {
	here := g.prior + g.out.String()
	here = here[strings.LastIndex(here, "\nfunc "):]
	return regexp.MustCompile(`// @ invariant .*\b` + v + `\b`).MatchString(here)
}

func (g *rgen) isGlobal(name string) bool {
	return slices.ContainsFunc(g.globals, func(v rvar) bool { return v.name == name }) && len(g.scopes) > 0 &&
		!slices.ContainsFunc(g.scopes[1:], func(s []rvar) bool { return slices.ContainsFunc(s, func(v rvar) bool { return v.name == name }) })
}

func (g *rgen) args(c rcall) string {
	var as []string
	for i, t := range c.params {
		switch {
		case i == len(c.params)-1 && c.needs != "":
			as = append(as, fmt.Sprint(1+g.r.Intn(4)))
		default:
			as = append(as, g.lent(t, 0))
		}
	}
	return strings.Join(as, ", ")
}

// call is a call of a helper with one result of type t, or "".
func (g *rgen) call(t string) string {
	var cs []rcall
	for _, c := range g.calls {
		if len(c.results) == 1 && c.results[0] == t && g.typeOf(c.name) == "" {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return ""
	}
	c := cs[g.r.Intn(len(cs))]
	return c.name + "(" + g.args(c) + ")"
}

// place is something an assignment can write, and its type.
func (g *rgen) place(ok func(t string) bool) (string, string) {
	type at struct{ p, t string }
	var out []at
	add := func(p, t string) {
		if ok(t) {
			out = append(out, at{p, t})
		}
	}
	for _, v := range g.vars(true, func(string) bool { return true }) {
		add(v.name, v.t)
		switch {
		case isMap(v.t):
			add(v.name+"["+g.key(v.t)+"]", elem(v.t))
		case isList(v.t) && g.isGlobal(v.name): // no rule grants the element
		case elem(v.t) != "":
			add(v.name+"["+g.index()+"]", elem(v.t))
		case g.fieldsOf(v.t) != nil:
			for _, f := range g.fieldsOf(v.t) {
				add(v.name+"."+f.name, f.t)
				if isMap(f.t) {
					add(v.name+"."+f.name+"["+g.key(f.t)+"]", elem(f.t))
				} else if elem(f.t) != "" {
					add(v.name+"."+f.name+"["+g.index()+"]", elem(f.t))
				}
			}
		case v.t[0] == '*':
			add("*"+v.name, v.t[1:])
		}
	}
	if len(out) == 0 {
		return "", ""
	}
	x := out[g.r.Intn(len(out))]
	return x.p, x.t
}

// name for a new variable: an outer one's now and then, never one of this scope.
func (g *rgen) newName() string {
	n := g.pick("a", "b", "c", "x", "y", "n", "s", "i")
	if g.p(6) {
		n = g.pick("result", "old", "res0", "tmp", "acc", "A", "L", "k", "t")
	}
	if g.p(3) && len(g.scopes) > 2 && len(g.scopes[len(g.scopes)-1]) == 0 { // not after a use in this block
		n = g.k()
	}
	if g.p(5) && len(g.globals) > 0 {
		n = g.globals[0].name
	}
	for _, v := range g.scopes[len(g.scopes)-1] {
		if v.name == n {
			return g.next("v")
		}
	}
	return n
}

func (g *rgen) decl(t string) {
	n := g.newName()
	if old := g.typeOf(n); old != "" && g.p(75) {
		t = old // read for the outer one it gives a wrong value, not an error
	}
	switch {
	case g.scalar(t) && g.p(15):
		g.line("var %s %s", n, t)
	case g.p(30):
		g.line("var %s %s = %s", n, t, g.val(t, 2))
	case g.isInt(t) && t != "int":
		g.line("%s := %s(%s)", n, t, g.val("int", 1))
	default:
		e := g.val(t, 2)
		if t == "bool" {
			e = loads(e)
		}
		g.line("%s := %s", n, e)
	}
	g.declare(n, t, false)
	g.line("_ = %s", n)
}

func (g *rgen) assign() {
	p, t := g.place(func(t string) bool { return t[0] != '*' || g.p(30) })
	if g.p(60) {
		if q, u := g.place(g.scalar); q != "" {
			p, t = q, u
		}
	}
	if was := g.out.Len(); g.inLoop > 0 && p != "" && g.isStr(t) {
		defer func() { // doubled in every turn, it would fill the memory
			if strings.Contains(g.out.String()[was:], "+") {
				g.line("if len(%s) > 40 {", p)
				g.line("\t%s = %s[:3]", p, p)
				g.line("}")
			}
		}()
	}
	switch {
	case p == "":
		g.decl("int")
	case g.isInt(t) && g.p(35):
		g.line("%s %s= %s", p, g.pick("+", "-", "*", "+"), g.val(t, 1))
	case g.isInt(t) && g.p(15):
		g.line("%s%s", p, g.pick("++", "--"))
	case g.isStr(t) && g.p(30):
		g.line("%s += %s", p, g.val(t, 0))
	case g.scalar(t) && g.p(20):
		q, _ := g.place(func(x string) bool { return x == t })
		if strings.ContainsAny(p+q, "[.*") && !(nameOrElem.MatchString(p) && nameOrElem.MatchString(q) && t == "int") || g.isGlobal(p) || g.isGlobal(q) {
			g.line("%s = %s", p, g.val(t, 2)) // refused at a field, a map entry or *p
			return
		}
		g.line("%s, %s = %s, %s", p, q, g.pick(q, g.val(t, 1)), g.pick(p, g.val(t, 0)))
	case isList(t) && g.p(50):
		g.line("%s = %s", p, g.pick("append("+p+", "+g.val(elem(t), 1)+")", "append("+p+", "+g.val(elem(t), 1)+")", p+"[:2]"))
	case (isList(t) || isMap(t) || t[0] == '*') && (strings.Contains(p, ".") || g.isGlobal(p)): // the object's own: new, or made of itself
		was := g.scopes
		g.scopes = [][]rvar{nil}
		g.line("%s = %s", p, strings.Replace(g.val(t, 1), "new("+g.s()+")", "&"+g.s()+"{}", 1))
		g.scopes = was
	default:
		g.line("%s = %s", p, g.val(t, 2))
	}
}

func (g *rgen) block(n int) {
	g.push()
	for range n {
		g.stmt()
	}
	g.pop()
}

func (g *rgen) stmt() {
	if g.budget--; g.budget < 0 || g.depth > 4 {
		g.assign()
		return
	}
	n := 1 + g.r.Intn(2)
	switch g.r.Intn(26) {
	case 0, 1, 2, 3:
		g.decl(g.varType())
	case 4, 5, 6, 7:
		g.assign()
	case 8, 9:
		if g.p(25) {
			x := g.newName()
			g.line("if %s := %s; %s > %s {", x, g.val("int", 1), x, g.small("int"))
			g.push()
			g.declare(x, "int", false)
			g.stmt()
			g.pop()
		} else {
			g.line("if %s {", g.val("bool", 2))
			g.block(n)
		}
		if g.p(30) {
			g.line("} else if %s {", g.val("bool", 1))
			g.block(1)
		}
		if g.p(50) {
			g.line("} else {")
			g.block(n)
		}
		g.line("}")
	case 10, 11:
		g.choose()
	case 12, 13, 14:
		g.loop(n)
	case 15, 16, 17:
		g.callStmt()
	case 18:
		if v := g.vars(false, isMap); len(v) > 0 {
			m := v[g.r.Intn(len(v))]
			if g.p(40) {
				g.line("delete(%s, %s)", m.name, g.key(m.t))
				return
			}
			x, ok := g.newName(), g.next("ok")
			g.line("%s, %s := %s[%s]", x, ok, m.name, g.key(m.t))
			g.line("_, _ = %s, %s", x, ok)
			g.declare(x, elem(m.t), false)
			g.declare(ok, "bool", false)
			return
		}
		g.decl("map[string]int")
	case 19, 24, 25:
		if v := g.vars(false, isList); len(v) > 0 {
			l := v[g.r.Intn(len(v))]
			more := g.lent(l.t, 1)
			if strings.HasPrefix(strings.TrimPrefix(more, "append("), l.name) && g.p(90) { // gnoprove proves no call that reads the list it writes
				more = l.t + "{" + l.name + "[0], " + g.small(elem(l.t)) + "}"
			}
			if g.p(50) || g.borrowed(l.name) {
				c := g.next("c")
				g.line("%s := copy(%s, %s)", c, l.name, more)
				g.line("_ = %s", c)
				g.declare(c, "int", false)
				return
			}
			g.line("%s = append(%s, %s...)", l.name, l.name, more)
			return
		}
		g.decl("[]int")
	case 20:
		if g.returns && g.depth > 1 {
			g.line("if %s {", g.val("bool", 1))
			g.line("\treturn %s, %s, %s", g.val("int", 1), g.val("string", 1), g.val("bool", 1))
			g.line("}")
			return
		}
		g.assign()
	case 21: // through the next object, and a text seen as bytes
		if v := g.vars(false, func(t string) bool { return t == "*"+g.s() }); len(v) > 0 && g.p(60) {
			p := v[g.r.Intn(len(v))].name
			g.line("if %s.N == nil {\n%s\t%s.N = &%s{}", p, strings.Repeat("\t", g.depth), p, g.s())
			g.line("}")
			g.line("%s.N.%s = %s", p, g.fields[0].name, g.val(g.fields[0].t, 0))
			if x := g.newName(); g.p(50) {
				g.line("%s := %s.N.%s", x, p, g.fields[0].name)
				g.line("_ = %s", x)
				g.declare(x, g.fields[0].t, false)
			}
			return
		}
		s, b := g.next("s"), g.next("v")
		g.line("%s, %s := %s, %s", s, b, g.val("string", 1), `byte('z')`)
		g.line("if len(%s) > %s {", s, g.pick("0", "1"))
		g.line("\t%s = %s[%s]", b, s, g.pick("0", "0", "len("+s+")-1"))
		g.line("}")
		g.line("_ = %s", b)
		g.declare(s, "string", false)
		g.declare(b, "byte", false)
	case 22:
		b := g.next("b")
		g.line("var %s strings.Builder", b)
		for range 1 + g.r.Intn(2) {
			g.line("%s.WriteString(%s)", b, g.val("string", 1))
		}
		s := g.next("s")
		g.line("%s := %s.String()", s, b)
		g.line("_ = %s", s)
		g.declare(s, "string", false)
	case 23:
		g.line("if %s {", g.val("bool", 1))
		if g.p(8) {
			g.line("\tpanic(\"stop\")")
		} else {
			g.block(1)
		}
		g.line("}")
	}
}

func (g *rgen) choose() {
	t := g.pick("int", "int", "string", g.n(), "bool")
	if len(g.reads(t)) == 0 {
		t = "int"
	}
	a, b := g.small(t), g.small(t)
	for range 8 {
		if a == b {
			b = g.small(t)
		}
	}
	if a == b || t == "bool" || g.p(25) {
		g.line("switch {")
		a, b = g.val("bool", 1), g.val("bool", 1)
		if a == b || a == "true" || a == "false" || b == "true" || b == "false" {
			a, b = g.val("bool", 2), g.val("bool", 2)
		}
		t = "bool"
	} else if g.p(20) {
		x := g.newName()
		g.line("switch %s := %s; %s {", x, g.val(t, 1), x)
	} else {
		g.line("switch %s {", g.val(t, 1))
	}
	cases := []string{"case " + a + ":", "case " + b + ":", "default:"}
	if t == "int" && g.p(40) {
		cases[1] = "case " + b + ", 1" + b + ":"
	}
	g.r.Shuffle(3, func(i, j int) { cases[i], cases[j] = cases[j], cases[i] })
	for i, c := range cases[:2+g.r.Intn(2)] {
		g.line("%s", c)
		g.block(1)
		if i == 0 && g.p(20) {
			g.push()
			g.line("if %s {", g.val("bool", 1))
			g.line("\tbreak")
			g.line("}")
			g.assign()
			g.pop()
		}
	}
	g.line("}")
}

// loop writes a loop whose rules say what one place becomes and that another
// stays. They are true unless the body reaches those places by another name:
// then the proof must fail, not the promise hold.
func (g *rgen) loop(n int) {
	if g.loops++; g.loops > 3 || g.inLoop > 0 && g.p(70) {
		g.assign()
		return
	}
	i, acc, was := g.next("i"), g.next("t"), g.next("w")
	step := 1 + g.r.Intn(4)
	g.line("%s := %s", acc, g.small("int"))
	g.line("%s := %s", was, acc)
	g.line("_ = %s", was)
	turns, head, count := fmt.Sprint(1+g.r.Intn(4)), "", i
	var vars []rvar
	var fixed string // the list that the loop goes through
	rules := []string{}
	over := g.vars(false, func(t string) bool { return elem(t) != "" && !isMap(t) })
	strs := g.vars(false, func(t string) bool { return t == "string" })
	switch c := g.r.Intn(10); {
	case c < 3 && len(over) > 0:
		l := over[g.r.Intn(len(over))]
		turns = g.next("m")
		g.line("%s := len(%s)", turns, l.name)
		g.line("_ = %s", turns)
		if isList(l.t) {
			rules = append(rules, fmt.Sprintf("len(%s) == %s", l.name, turns))
			fixed = l.name
		}
		x := g.next("x")
		head = fmt.Sprintf("for %s, %s := range %s {", i, x, l.name)
		vars = []rvar{{x, elem(l.t), false}}
	case c < 4 && len(strs) > 0:
		s := g.next("s")
		turns = g.next("m")
		g.line("%s := %s", s, strs[g.r.Intn(len(strs))].name)
		g.line("%s := len(%s)", turns, s)
		g.line("_ = %s", turns)
		head = fmt.Sprintf("for %s := 0; %s < len(%s); %s++ {", i, i, s, i)
	case c < 5: // down
		head = fmt.Sprintf("for %s := 0; %s != %s; %s += 1 {", i, i, turns, i)
	default:
		head = fmt.Sprintf("for %s := 0; %s < %s; %s++ {", i, i, turns, i)
	}
	rules = append(rules, fmt.Sprintf("0 <= %s && %s <= %s", i, i, turns), fmt.Sprintf("%s == %s + %s*%d", acc, was, count, step))
	keeps, kept := "", ""
	if g.p(60) { // another place, which the body seldom reaches
		if p, _ := g.place(g.scalar); p != "" {
			w := g.next("w")
			g.line("%s := %s", w, p)
			g.line("_ = %s", w)
			keeps, kept = regexp.MustCompile(`^\*?\w+`).FindString(p), p+" == "+w
		}
	}
	// The body first: the rules name what it reaches.
	before, prior := g.out.String(), g.prior
	g.out.Reset()
	g.prior += before
	g.line("%s", head)
	g.inLoop++
	g.push()
	g.declare(i, "int", true)
	g.line("_ = %s", i)
	if fixed != "" && g.p(85) { // no rule can speak of a list that is replaced
		g.declare(fixed, g.typeOf(fixed), true)
	}
	for _, v := range vars {
		g.declare(v.name, v.t, v.ro)
		g.line("_ = %s", v.name)
	}
	g.line("%s += %d", acc, step)
	for range n {
		g.stmt()
	}
	if g.p(20) {
		g.line("if %s {", g.val("bool", 1))
		g.line("\tcontinue")
		g.line("}")
		g.assign()
	}
	g.pop()
	g.inLoop--
	g.line("}")
	body := g.out.String()
	g.out.Reset()
	g.prior = prior
	if kept != "" && (!regexp.MustCompile(`\b`+strings.TrimPrefix(keeps, "*")+`\b`).MatchString(body) || g.returns && g.p(20)) {
		rules = append(rules, kept)
	}
	g.out.WriteString(before)
	if g.returns { // a loop forgets the package variables, written or not
		for _, v := range g.scopes[0] {
			if (v.ro || g.isGlobal(v.name)) && v.name != g.k() && g.scalar(v.t) && g.p(70) &&
				!regexp.MustCompile(`\b`+v.name+`\b`).MatchString(body) && !strings.Contains(body, "(cur") {
				w := g.next("w")
				g.line("%s := %s", w, v.name)
				g.line("_ = %s", w)
				rules = append(rules, v.name+" == "+w)
			}
		}
	}
	held := g.holds(before, body+strings.Join(rules, "\n"))
	if !g.lends {
		for _, r := range g.rules {
			if !slices.Contains(held, r) {
				held = append(held, r)
			}
		}
	}
	for _, r := range append(held, rules...) {
		g.line("// @ invariant %s", r)
	}
	g.out.WriteString(body)
	g.declare(acc, "int", false)
}

// holds are the rules that a loop keeps what its text reaches. The address of
// a local taken before: the pointer's name speaks for it.
func (g *rgen) holds(before, text string) []string {
	var out []string
	before = g.prior + before
	before = before[strings.LastIndex(before, "\nfunc "):]
	for _, v := range g.vars(false, func(string) bool { return true }) {
		if !regexp.MustCompile(`\b` + v.name + `\b`).MatchString(text) {
			continue
		}
		if g.isGlobal(v.name) && !g.scalar(v.t) {
			out = append(out, g.keeps(v))
			continue
		}
		name, t := v.name, v.t
		if m := regexp.MustCompile(`(\w+)(?: \*\w+)? :?= &` + name + `\b`).FindStringSubmatch(before); m != nil && g.typeOf(m[1]) == "*"+t {
			name, t = m[1], "*"+t
			text += " " + name + " "
		}
		for _, r := range g.hold(name, t, text) {
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

func (g *rgen) hold(v, t, text string) []string {
	ours := func(at string) string { // in a realm a write needs this too
		if g.realm {
			return " && owned(" + at + ")"
		}
		return ""
	}
	switch {
	case isList(t):
		return []string{"ownsAll(" + v + ") && len(" + v + ") >= 2" + ours(v)}
	case isMap(t):
		return []string{v + " != nil && owns(" + v + ")" + ours(v)}
	case g.fieldsOf(t) != nil && t[0] == '*':
		out := []string{v + " != nil" + ours(v)}
		whole := regexp.MustCompile(`\b` + v + `\b[^.]`).MatchString(text) // lent to a helper
		for _, f := range g.fieldsOf(t) {
			at := v + "." + f.name
			if !whole && !regexp.MustCompile(`\b`+v+`\.`+f.name+`\b`).MatchString(text) {
				continue
			}
			if isList(f.t) {
				out = append(out, "ownsAll("+at+") && len("+at+") >= 2"+ours(at))
			} else {
				out = append(out, "owns("+at+")")
			}
		}
		return out
	case t[0] == '*':
		return []string{v + " != nil && owns(*" + v + ")" + ours(v)}
	}
	return nil
}

func (g *rgen) callStmt() {
	if len(g.calls) == 0 {
		g.assign()
		return
	}
	c := g.calls[g.r.Intn(len(g.calls))]
	if g.typeOf(c.name) != "" {
		g.assign()
		return
	}
	as := g.args(c)
	if len(c.results) == 0 {
		g.line("%s(%s)", c.name, as)
		return
	}
	if len(c.results) == 1 && g.p(40) {
		if p, _ := g.place(func(t string) bool { return t == c.results[0] && g.scalar(t) }); p != "" {
			g.line("%s = %s(%s)", p, c.name, as)
			return
		}
	}
	var ns []string
	for range c.results {
		ns = append(ns, g.next("r"))
	}
	g.line("%s := %s(%s)", strings.Join(ns, ", "), c.name, as)
	g.line("%s = %s", strings.TrimSuffix(strings.Repeat("_, ", len(ns)), ", "), strings.Join(ns, ", "))
	for i, n := range ns {
		if c.results[i] == "error" {
			b := g.next("b")
			g.line("%s := %s %s nil", b, n, g.pick("==", "!="))
			g.line("_ = %s", b)
			g.declare(b, "bool", false)
			continue
		}
		g.declare(n, c.results[i], false)
	}
}

// helpers of a promise each: what P knows after them comes from the promise.
// ID is the program, C and D numbers, E an integer type that holds them.
var promisedHelpers = []struct {
	c    rcall
	text string
}{
	{rcall{"add", []string{"E"}, []string{"E"}, ""}, `
// @ ensures -1000 < a && a < 1000 ==> result == a + C
func addID(a E) E { return a + C }
`},
	{rcall{"bump", []string{"*int"}, []string{"int"}, ""}, `
// @ preserves a != nil && owns(*a)
// @ ensures -1000 < old(*a) && old(*a) < 1000 ==> *a == old(*a) + C
// @ ensures result == old(*a)
func bumpID(a *int) int {
	r := *a
	*a += C
	return r
}
`},
	{rcall{"first", []string{"[]int"}, []string{"int"}, ""}, `
// @ preserves reads(a, 1/2) && len(a) >= 2 && owns(a[0]) && owns(a[1])
// @ ensures -1000 < old(a[0]) && old(a[0]) < 1000 ==> a[0] == old(a[0]) + C
// @ ensures a[1] == old(a[1]) && result == a[1]
func firstID(a []int) int {
	a[0] += C
	return a[1]
}
`},
	{rcall{"swap", []string{"*S", "int"}, []string{"int"}, ""}, `
// @ preserves a != nil && owns(a.A)
// @ ensures a.A == b && result == old(a.A)
func swapID(a *S, b int) int {
	r := a.A
	a.A = b
	return r
}
`},
	{rcall{"parts", []string{"E", "E"}, []string{"E", "E"}, "pos"}, `
// @ requires b > 0
// @ ensures result == a / b && result2 == a % b
func partsID(a, b E) (E, E) { return a / b, a % b }
`},
	{rcall{"find", []string{"[]int", "int"}, []string{"int"}, ""}, `
// @ preserves readsAll(s)
// @ ensures result >= 0 ==> result < len(s) && view(s)[result] == x
// @ ensures result < 0 ==> (forall j int :: {view(s)[j]} 0 <= j && j < len(s) ==> view(s)[j] != x)
func findID(s []int, x int) int {
	// @ invariant readsAll(s) && 0 <= i && i <= len(s)
	// @ invariant forall j int :: {view(s)[j]} 0 <= j && j < i ==> view(s)[j] != x
	for i := 0; i < len(s); i++ {
		if s[i] == x {
			return i
		}
	}
	return -1
}
`},
	{rcall{"fill", []string{"[]int", "int"}, nil, ""}, `
// @ preserves reads(s, 1/2) && len(s) >= 2 && owns(s[0]) && owns(s[1])
// @ ensures s[0] == x && s[1] == x
func fillID(s []int, x int) {
	// @ invariant reads(s, 1/2) && len(s) >= 2 && owns(s[0]) && owns(s[1])
	// @ invariant 0 <= i && i <= 2 && (i >= 1 ==> s[0] == x) && (i >= 2 ==> s[1] == x)
	for i := 0; i < 2; i++ {
		if i == 0 {
			s[i] = x
		} else {
			s[1] = x
		}
	}
}
`},
	{rcall{"most", []string{"[]int"}, []string{"int"}, ""}, `
// @ preserves readsAll(s) && len(s) >= 1
// @ ensures 0 <= result && result < len(s)
// @ ensures forall j int :: {view(s)[j]} 0 <= j && j < len(s) ==> view(s)[j] <= view(s)[result]
func mostID(s []int) int {
	at := 0
	// @ invariant readsAll(s) && 1 <= i && i <= len(s) && 0 <= at && at < i
	// @ invariant forall j int :: {view(s)[j]} 0 <= j && j < i ==> view(s)[j] <= view(s)[at]
	for i := 1; i < len(s); i++ {
		if s[i] > s[at] {
			at = i
		}
	}
	return at
}
`},
	{rcall{"set", []string{"map[string]int", "string", "int"}, []string{"bool"}, ""}, `
// @ preserves m != nil && owns(m)
// @ ensures m[k] == x && result == old(has(m, k))
// @ ensures forall j string :: {has(m, j)} j != k ==> has(m, j) == old(has(m, j))
func setID(m map[string]int, k string, x int) bool {
	_, ok := m[k]
	m[k] = x
	return ok
}
`},
	{rcall{"make", []string{"int"}, []string{"*S"}, ""}, `
// @ ensures result != nil && owns(result.A) && owns(result.B) && result.A == a
// @ ensures ownsAll(result.L) && len(result.L) == 2 && result.L[0] == a && result.L[1] == C
func makeID(a int) *S { return &S{A: a, L: []int{a, C}} }
`},
	{rcall{"upto", []string{"int"}, []string{"int"}, "small"}, `
// @ requires 0 <= n && n < 1000
// @ decreases n
// @ ensures result == n * C && result >= 0
func uptoID(n int) int {
	if n == 0 {
		return 0
	}
	return uptoID(n-1) + C
}
`},
	{rcall{"rep", []string{"string", "int"}, []string{"string"}, "small"}, `
// @ requires 0 <= n && n < 10
// @ ensures len(result) == n * len(s)
// @ ensures n == 0 ==> result == ""
func repID(s string, n int) string {
	out := ""
	// @ invariant 0 <= i && i <= n && len(out) == i*len(s) && (i == 0 ==> out == "")
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
`},
	{rcall{"sign", []string{"int"}, []string{"int", "error"}, ""}, `
// @ ensures (a < 0) == (result2 != nil)
// @ ensures result2 == nil ==> result == a
// @ ensures result2 != nil ==> result == -C
func signID(a int) (int, error) {
	if a < 0 {
		return -C, errors.New("below")
	}
	return a, nil
}
`},
	{rcall{"kind", []string{"N"}, []string{"N"}, ""}, `
// @ ensures result == n
func (n NAMED) same() NAMED { return n }

// @ ensures result == a
func kindID(a NAMED) NAMED { return a.same() }
`},
	{rcall{"box", []string{"int", "int"}, []string{"int"}, "pos"}, `
// @ invariant B(b): 0 <= b.nID && b.nID <= b.maxID
type B struct{ nID, maxID int } // a type rule wants no other type with these fields

// @ requires max >= 0
// @ ensures result != nil && result.nID == 0 && result.maxID == max
func NewB(max int) *B { return &B{maxID: max} }

// @ ensures result == (d > 0 && d <= old(b.maxID) - old(b.nID))
// @ ensures b.maxID == old(b.maxID) && (result ==> b.nID == old(b.nID) + d) && (!result ==> b.nID == old(b.nID))
func (b *B) Put(d int) bool {
	if d <= 0 || d > b.maxID-b.nID {
		return false
	}
	b.nID += d
	return true
}

// @ requires c > 0
// @ ensures 0 <= result && result <= c
// @ ensures 0 < a && a <= c ==> result == a
// @ ensures a <= 0 || a > c ==> result == 0
func boxID(a, c int) int {
	b := NewB(c)
	b.Put(a)
	return b.nID
}
`},
}

// writes names what a helper writes through: in a realm, an object of its own.
var writes = map[string]string{"first": "a", "swap": "a", "bump": "a", "fill": "s", "set": "m"}

func (g *rgen) promisedHelper(i int) {
	h := promisedHelpers[i]
	id, e := fmt.Sprint(g.id), g.pick(wide...)
	r := strings.NewReplacer("ID(", id+"(", "*S", "*"+g.s(), "&S{", "&"+g.s()+"{", "NewB", "NewB"+id, "*B)", "*B"+id+")", "*B ", "*B"+id+" ", "&B{", "&B"+id+"{",
		"type B ", "type B"+id+" ", "invariant B(", "invariant B"+id+"(", "E)", e+")", "E {", e+" {", "E,", e+",", "(a E", "(a "+e, "b E", "b "+e,
		"nID", "n"+id, "maxID", "max"+id,
		"NAMED", g.n(), "C", fmt.Sprint(1+g.r.Intn(5)))
	text := h.text
	if g.realm { // what a helper writes must be this realm's
		if w := writes[h.c.name]; w != "" {
			text = "// @ preserves owned(" + w + ")" + text
		}
		text = strings.Replace(text, "== a\n// @ ensures ownsAll(result.L)", "== a && owned(result)\n// @ ensures ownsAll(result.L)", 1)
		text = strings.Replace(text, "result.L[1] == C\n", "result.L[1] == C && owned(result.L)\n", 1)
	}
	g.out.WriteString("\n" + r.Replace(strings.TrimPrefix(text, "\n")))
	c := rcall{name: h.c.name + id, needs: h.c.needs}
	sub := func(ts []string) (out []string) {
		for _, t := range ts {
			switch t {
			case "E":
				t = e
			case "*S":
				t = "*" + g.s()
			case "N":
				t = g.n()
			}
			out = append(out, t)
		}
		return
	}
	c.params, c.results = sub(h.c.params), sub(h.c.results)
	g.calls = append(g.calls, c)
}

// header writes the constant, the types, and a method of each kind.
func (g *rgen) header() {
	g.line("const %s = %d", g.k(), 13+g.r.Intn(50))
	g.named = g.pick("int", "uint8", "string", "int64")
	g.line("")
	g.line("type %s %s", g.n(), g.named)
	g.fields = []rvar{{"A", "int", false}, {"L", "[]int", false}, {"B", g.scalarType(), false}}
	if g.p(40) && !slices.ContainsFunc(g.globals, func(v rvar) bool { return v.t == "*"+g.s() }) {
		g.fields = append(g.fields, rvar{"M", "map[string]" + g.pick("int", "bool"), false})
	}
	g.line("")
	g.line("type %s struct {", g.s())
	for _, f := range g.fields {
		g.line("\t%s %s", f.name, f.t)
	}
	g.line("\tN *%s", g.s())
	g.line("}")
	g.flat = []rvar{{"X", "int", false}, {"Y", g.scalarType(), false}}
	g.line("")
	g.line("type %s struct{ X int; Y %s }", g.v(), g.flat[1].t)
	g.scopes = [][]rvar{{{g.k(), "int", true}}}
	g.line("")
	for _, v := range g.globals {
		if g.scalar(v.t) {
			g.line("var %s %s", v.name, v.t)
			continue
		}
		g.line("var %s = %s", v.name, g.first(v.t))
		g.rules = append(g.rules, g.keeps(v))
	}
	g.scopes[0] = append(g.scopes[0], g.globals...)
	n := 1 + g.r.Intn(4)
	for _, i := range g.r.Perm(len(promisedHelpers))[:n] {
		if promisedHelpers[i].c.name == "kind" && g.named == "string" && g.p(50) {
			continue
		}
		g.promisedHelper(i)
	}
	if g.p(40) {
		g.plainHelper()
	}
}

// first is a new value, which nothing else holds and no call made.
func (g *rgen) first(t string) string {
	was := g.scopes
	g.scopes = [][]rvar{nil}
	defer func() { g.scopes = was }()
	if t == "*"+g.s() {
		return "&" + g.val(t[1:], 1)
	}
	return g.val(t, 1)
}

// keeps is the standing rule about a package variable that holds an object.
func (g *rgen) keeps(v rvar) string {
	list := func(l string) string {
		return fmt.Sprintf("ownsAll(%s) && len(%s) >= 2 && len(%s) <= cap(%s) && owned(%s)", l, l, l, l, l)
	}
	switch {
	case isList(v.t):
		return list(v.name)
	case isMap(v.t):
		return fmt.Sprintf("%s != nil && owned(%s)", v.name, v.name)
	}
	return fmt.Sprintf("%s != nil && owned(%s) && owns(%s.A) && owns(%s.B) && owns(%s.N) && %s", v.name, v.name, v.name, v.name, v.name, list(v.name+".L"))
}

// plainHelper has no promise: gnoprove reads off what it may touch.
func (g *rgen) plainHelper() {
	c := rcall{name: fmt.Sprintf("h%d_0", g.id), results: []string{g.scalarType()}}
	g.push()
	var ps []string
	rules := ""
	for j := range 1 + g.r.Intn(2) {
		t, n := g.pick(g.scalarType(), "*"+g.s(), "[]int", "*int"), []string{"a", "b"}[j]
		c.params = append(c.params, t)
		g.declare(n, t, t[0] == '*' || isList(t))
		ps = append(ps, n+" "+t)
		if isList(t) {
			rules += "// @ preserves readsAll(" + n + ") && len(" + n + ") >= 2\n"
		}
	}
	before := g.out.String()
	g.out.Reset()
	g.depth = 0
	g.line("")
	g.line("func %s(%s) %s {", c.name, strings.Join(ps, ", "), c.results[0])
	g.depth, g.budget, g.lends = 1, 3, true
	for range 1 + g.r.Intn(3) {
		g.stmt()
	}
	g.lends = false
	g.line("return %s", g.val(c.results[0], 1))
	body := g.out.String()
	g.out.Reset()
	if regexp.MustCompile(`[a-z]\d+\([^\n]*\b[ab]\b`).MatchString(body) { // a call takes all of what is only read
		rules = strings.ReplaceAll(rules, "readsAll(", "ownsAll(")
	}
	if g.realm && strings.Contains(rules, "ownsAll(") {
		rules = regexp.MustCompile(`ownsAll\((\w)\)`).ReplaceAllString(rules, "ownsAll($1) && owned($1)")
	}
	for _, v := range g.globals {
		if !g.scalar(v.t) && regexp.MustCompile(`\b`+v.name+`\b`).MatchString(body) {
			rules += "// @ preserves " + g.keeps(v) + "\n"
		}
	}
	g.out.WriteString(before + "\n" + rules + body[1:])
	g.loops = 0
	g.pop()
	g.depth = 0
	g.line("}")
	g.calls = append(g.calls, c)
}

// insideProgram is program id: P<id> gives three results, so that the false
// promise can be about any of them. With -realm it is part of a realm that
// uses no other, and C<id> is a second entry point.
func insideProgram(seed int64, id int) string {
	g := &rgen{r: rand.New(rand.NewSource(seed*1_000_003 + int64(id))), id: id, twisted: map[string]bool{}}
	if !*realm {
		g.header()
		g.line("")
		g.line("func P%d() (int, string, bool) {", id)
		g.body()
		return g.out.String()
	}
	g.realm = true
	for i := range 2 + g.r.Intn(3) {
		t := "int"
		if i > 0 {
			t = g.pick("int", "string", "bool", g.pick(intTypes...), g.n())
		}
		if i == 1 { // one at most: gnoprove grants no two that may be the same
			t = g.pick(t, t, t, "map[string]int", "*"+g.s(), "*"+g.s(), "[]int")
		}
		g.globals = append(g.globals, rvar{fmt.Sprintf("g%d_%d", id, i), t, false})
	}
	g.header()
	tot, paid := fmt.Sprintf("tot%d", id), fmt.Sprintf("paid%d", id)
	if g.p(50) {
		g.text(`
// PAY pays what is left, never more: the rule about both holds between calls.
func PAY(cur realm, n int) int {
	if n <= 0 || n > TOT-PAID {
		return 0
	}
	PAID += n
	return n
}
`, "PAY", fmt.Sprintf("Pay%d", id), "TOT", tot, "PAID", paid)
		g.line("")
		g.line("var %s, %s = %d, 0", tot, paid, 5+g.r.Intn(90))
		g.scopes[0] = append(g.scopes[0], rvar{tot, "int", true}, rvar{paid, "int", true})
		g.rules = append(g.rules, g.paid())
	}
	g.line("")
	g.line("func C%d(cur realm, a int) int {", id)
	g.push()
	g.declare("a", "int", false)
	g.budget = 3
	for range 1 + g.r.Intn(3) {
		g.stmt()
	}
	g.line("return %s", g.val("int", 1))
	g.pop()
	g.line("}")
	g.loops = 0
	g.line("")
	g.line("func P%d(cur realm) (int, string, bool) {", id)
	g.body()
	head := ""
	for _, r := range g.rules {
		head += stateClaim + r + "\n"
	}
	return head + g.out.String()
}

// standing splits a program's standing rules from its code.
func standing(src string) (rules, code string) {
	for strings.HasPrefix(src, stateClaim) {
		l, rest, _ := strings.Cut(src, "\n")
		rules, src = rules+l+"\n", rest
	}
	return rules, src
}

func (g *rgen) body() {
	g.push()
	g.budget, g.returns, g.alias = 6+g.r.Intn(12), true, 1
	for _, v := range g.globals { // the result hangs on no earlier call
		g.line("%s = %s", v.name, g.first(v.t))
	}
	if strings.Contains(g.out.String(), "\nfunc Pay") {
		for range 1 + g.r.Intn(2) {
			n := g.next("r")
			g.line("%s := Pay%d(cur, %s)", n, g.id, g.val("int", 1))
			g.line("_ = %s", n)
			g.declare(n, "int", false)
		}
	}
	g.decl(g.pick("*"+g.s(), "*"+g.s(), g.s(), "[]int", "[]string", "map[string]int"))
	for range 1 + g.r.Intn(3) {
		g.decl(g.varType())
	}
	twisty := ""
	if g.p(60) {
		g.line("zz := 0")
		for range 1 + g.r.Intn(2) {
			g.twist(twists[g.r.Intn(len(twists))])
		}
		if g.realm && g.p(50) {
			g.twist(callerTwists[g.r.Intn(len(callerTwists))])
		}
		twisty = " + zz"
	}
	for range 3 + g.r.Intn(6) {
		g.stmt()
	}
	g.line("return %s%s, %s, %s", g.val("int", 1), twisty, g.val("string", 1), g.val("bool", 1))
	g.pop()
	g.line("}")
	g.twistDecl()
}

// insideClaim says something of one of P's results: that it is what the VM
// gave, or, false, that it is not, in one of several wordings.
func insideClaim(p *prog, holds bool) string {
	first, rest, _ := strings.Cut(p.val, " ")
	i := strings.LastIndex(rest, " ")
	if i < 0 {
		return "// @ ensures false\n"
	}
	vals := []string{first, rest[:i], rest[i+1:]}
	k := p.id % 3
	r, v := []string{"result", "result2", "result3"}[k], vals[k]
	if holds {
		return "// @ ensures " + r + " == " + v + "\n"
	}
	ways := []string{r + " != " + v, "!(" + r + " == " + v + ")", r + " == " + v + " ==> false"}
	switch k {
	case 0:
		ways = append(ways, r+" < "+v+" || "+v+" < "+r, "!("+r+" <= "+v+" && "+r+" >= "+v+")", v+" - "+r+" != 0")
	case 1:
		ways = append(ways, v+" != "+r)
	case 2:
		if ways = append(ways, "!"+r); v == "false" {
			ways[3] = r
		}
	}
	return "// @ ensures " + ways[p.id/3%len(ways)] + "\n"
}

// asCaller makes a realm's program be called by the test itself, by a user or
// by another realm: a test in the package has the same address as the package.
func asCaller(id int) string {
	if !*realm {
		return ""
	}
	return []string{"",
		"\ttesting.SetRealm(testing.NewUserRealm(\"g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5\"))\n",
		"\ttesting.SetRealm(testing.NewCodeRealm(\"gno.land/r/gnoprove/other\"))\n"}[id%3]
}

// insideTest calls each P, and prints its three results.
func insideTest(ps []*prog, at string) string {
	var t strings.Builder
	t.WriteString("\t\"strconv\"\n)\n\nfunc TestAll(")
	arg := ""
	if *realm {
		t.WriteString("cur realm, ")
		arg = "cross(cur)"
	}
	t.WriteString("t *testing.T) {\n")
	for _, p := range ps {
		call := fmt.Sprintf("\t\tr, s, b := %sP%d(%s)\n\t\tprintln(\"@P%d ok\", r, strconv.Quote(s), b)\n", at, p.id, arg, p.id)
		if !*realm {
			fmt.Fprintf(&t, "\tfunc() {\n\t\tdefer func() {\n\t\t\tif recover() != nil {\n\t\t\t\tprintln(\"@P%d panic 0\")\n\t\t\t}\n\t\t}()\n%s\t}()\n", p.id, call)
			continue
		}
		t.WriteString(asCaller(p.id)) // out here: inside revive, cur stays the test's own
		fmt.Fprintf(&t, "\tif e := revive(func() {\n%s\t}); e != nil {\n\t\tprintln(\"@P%d panic\", e)\n\t}\n", call, p.id)
		if ofState(p.id) {
			state := fmt.Sprintf("g%d_0", p.id)
			if at != "" {
				state = fmt.Sprintf("%sG%d()", at, p.id)
			}
			fmt.Fprintf(&t, "\tif e := revive(func() {\n\t\t%sC%d(cross(cur), 3)\n\t\t%sC%d(cross(cur), -2)\n\t\tprintln(\"@S%d\", %s)\n\t}); e != nil {\n\t\tprintln(\"no state\")\n\t}\n", at, p.id, at, p.id, p.id, state)
		}
	}
	return t.String() + "}\n"
}
