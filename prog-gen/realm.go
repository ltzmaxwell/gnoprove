package main

import (
	"fmt"
	"math/rand"
	"strings"
)

// pglSource is the library the random realms use.
const pglSource = `// Package pgl is the library the random realms use.
package pgl

type Box struct{ V int }

func (b *Box) Set(v int) { b.V = v }

func (b *Box) Get() int { return b.V }

type Pair struct{ X, Y *Box }

// SetX runs as the owner of the pair, and writes a box that may be another's.
func (p *Pair) SetX(v int) { p.X.V = v }

func Inc(p *int) { *p++ }

func Swap(a, b *Box) { a.V, b.V = b.V, a.V }

func Fill(l []int, v int) {
	for i := range l {
		l[i] = v
	}
}

func Do(f func()) { f() }

func Put(b *Box, v int) { b.V = v }

// PutOf writes what the caller's code hands back.
func PutOf(f func() *Box, v int) { f().V = v }

type Giver interface{ Give() *Box }

func PutBy(g Giver, v int) { g.Give().V = v }

type Ints []int

// Count gives l another type with no conversion written.
func Count(l []int) int {
	var n Ints = l
	return len(n)
}

var fixed = &Box{V: 1}

// Fixed hands out what nobody may write once the package is deployed.
func Fixed() *Box { return fixed }
`

// pgoSource is the other realm: it keeps what it is handed and uses it later.
const pgoSource = `// PKGPATH: gno.land/r/gnoprove/pgo

// Package pgo keeps what it is handed, and uses it later.
package pgo

import "gno.land/p/gnoprove/pgl"

var (
	mine = &pgl.Box{V: 1}
	kept *pgl.Box
	hook func()
	runs int
)

// Anyone may read these, and only this realm may write them.
var (
	N    = 1
	List = []int{1, 2}
)

func Mine() *pgl.Box { return mine }

func Keep(cur realm, b *pgl.Box) { kept = b }

func Kept() *pgl.Box { return kept }

func WriteKept(cur realm, v int) {
	if kept != nil {
		kept.V = v
	}
}

func SetHook(cur realm, f func()) { hook = f }

func Run() {
	if hook != nil {
		hook()
	}
}

func RunCross(cur realm) int {
	runs++
	if hook != nil {
		hook()
	}
	return runs
}

func Reset(cur realm) {
	mine, kept, hook, runs = &pgl.Box{V: 1}, nil, nil, 0
	N, List = 1, []int{1, 2}
}
`

const (
	pglPath     = "gno.land/p/gnoprove/pgl"
	pgoPath     = "gno.land/r/gnoprove/pgo"
	realmPath   = "gno.land/r/gnoprove/pg"
	libraryPath = "gno.land/p/gnoprove/pg"
)

// realmImports is the import block src needs: Gno refuses an unused one.
func realmImports(src string) string {
	var b strings.Builder
	for _, path := range []string{"chain/markdown", "chain/runtime", "chain/runtime/unsafe", "errors", "html", "math", "math/bits", "strconv", "strings", pglPath, pgoPath} {
		if strings.Contains(src, path[strings.LastIndex(path, "/")+1:]+".") {
			fmt.Fprintf(&b, "import %q\n", path)
		}
	}
	return b.String()
}

// global: an invariant may only speak of an unexported variable.
func (g *gen) global() string {
	if g.inv {
		return "g"
	}
	return "G"
}

func (g *gen) hook() string { return fmt.Sprintf("F%d", g.id) }

// realmProgram returns program id as part of a realm: package variables that
// P<id> sets first, so that its result does not hang on earlier calls, then
// statements over them, a library and another realm.
func realmProgram(seed int64, id int) string {
	g := &gen{r: rand.New(rand.NewSource(seed*1_000_003 + int64(id))), id: id, scopes: [][]variable{nil}, realm: true}
	g.noArr, g.fixed, g.addr = !g.p(10), g.p(8), g.p(50)
	g.inv = id%3 == 2 // ofState, in main.go
	g.header()
	if g.holds = g.p(40); g.holds { // a box behind an embedded struct, and one a method gives
		g.line("")
		g.line("type I%d struct{ B *pgl.Box }\n\ntype H%d struct {\n\tI%d\n\tN int\n}", id, id, id)
		g.line("")
		g.line("func (i I%d) Give() *pgl.Box { return i.B }", id)
	}
	g.line("")
	for i := range 2 + g.r.Intn(3) {
		k := pick(g, kInt, kInt, kInt, kSlice, kMap, kBox, kBox, kPair, kPair, kPStruct, kStruct, kPInt, kArr, kAny)
		if i == 0 {
			k = kInt
		}
		k = g.allowed(k)
		if k == kStruct && g.addr { // P assigns it whole
			k = kPStruct
		}
		n := fmt.Sprintf("%s%d_%d", g.global(), id, i)
		g.line("var %s %s", n, g.typ(k))
		g.globals = append(g.globals, variable{name: n, k: k})
	}
	g.line("var %s func()", g.hook())
	g.scopes[0] = append(g.scopes[0], g.globals...)
	for h := range g.r.Intn(3) {
		g.helper(h)
	}
	g.line("")
	g.owned()
	g.line("func C%d(cur realm, a int) int {", id)
	g.push()
	g.declare("a", kInt, false)
	g.budget, g.cur = 3, true
	for range 1 + g.r.Intn(3) {
		g.stmt()
	}
	g.line("return %s", g.expr(kInt, 1))
	g.pop()
	g.line("}")
	g.line("")
	g.owned()
	g.line("func P%d(cur realm) int {", id)
	g.push()
	g.crossing = true
	for _, v := range g.globals {
		g.line("%s = %s", v.name, g.fresher(v.k))
	}
	g.line("%s = nil", g.hook())
	g.budget = 6 + g.r.Intn(10)
	if g.puts {
		g.decl(kPStruct)
	}
	for range g.r.Intn(3) {
		g.decl(kind(g.r.Intn(int(kAny))))
	}
	for range 3 + g.r.Intn(6) {
		at := g.out.Len()
		g.stmt()
		if g.unknownCall(g.out.String()[at:]) && g.p(60) {
			g.refresh()
		}
	}
	g.line("return %s", g.stateRead())
	g.pop()
	g.line("}")
	return g.out.String()
}

// owned writes the rule for package structs whose type has a pointer method:
// gnoprove grants a function no field of those unless a rule does.
func (g *gen) owned() {
	if !g.ptrGet {
		return
	}
	for _, v := range g.globals {
		if v.k != kStruct {
			continue
		}
		rule := fmt.Sprintf("// @ preserves owns(%s.A) && owns(%s.L)", v.name, v.name)
		if !g.noArr {
			rule += fmt.Sprintf(" && owns(%s.Q)", v.name)
		}
		g.line("%s", rule)
	}
}

// unknownCall: src may run code gnoprove does not see.
func (g *gen) unknownCall(src string) bool {
	for _, s := range []string{"pgo.", "pgl.Do(", g.hook() + "()", fmt.Sprintf("C%d(", g.id)} {
		if strings.Contains(src, s) {
			return true
		}
	}
	return false
}

// refresh sets the references again: such a call may have aimed them anywhere,
// so the first read of one stops the proof and what follows is never tested.
func (g *gen) refresh() {
	for _, v := range g.globals {
		if v.k != kInt && v.k != kStruct && v.k != kArr {
			g.line("%s = %s", v.name, g.fresher(v.k))
		}
	}
}

// fresher is a first value that reads no package variable: one still holding
// an earlier call's value would make the result depend on it.
func (g *gen) fresher(k kind) string {
	was := g.scopes
	g.scopes = [][]variable{nil}
	defer func() { g.scopes = was }()
	return g.expr(k, 1)
}

// stateRead mostly reads the package state: that is what a wrong proof is about.
func (g *gen) stateRead() string {
	for range 3 {
		switch v := pick(g, g.globals...); v.k {
		case kInt:
			return v.name
		case kBox:
			return v.name + ".V"
		case kPair:
			return v.name + pick(g, ".X.V", ".Y.V")
		case kPStruct, kStruct:
			return v.name + ".A"
		case kSlice, kArr:
			return v.name + "[" + pick(g, "0", "1") + "]"
		case kMap:
			return v.name + "[" + pick(g, "1", "2") + "]"
		case kPInt:
			return "*" + v.name
		}
	}
	return g.expr(kInt, 1)
}

func (g *gen) literal(n int) {
	g.inFunc++
	g.lits++
	g.block(n)
	g.lits--
	g.inFunc--
}

// realmStmt writes what only a realm has. A crossing call needs cur, which a
// closure may not use.
func (g *gen) realmStmt() {
	n := 1 + g.r.Intn(2)
	box := func() string { return g.expr(kBox, 0) }
	// A call into the unknown is mostly refused in a loop, a literal in a literal.
	if g.loopDepth > 0 && !g.p(15) || g.lits > 0 && g.p(60) || g.hooked {
		g.line("%s.V = %s", box(), g.expr(kInt, 0))
		return
	}
	if g.cur && g.inFunc == 0 && g.p(60) {
		switch g.r.Intn(8) {
		case 0, 1:
			g.line("pgo.Keep(cross(cur), %s)", box())
		case 2:
			g.line("pgo.WriteKept(cross(cur), %s)", g.expr(kInt, 0))
		case 3, 4:
			g.line("pgo.SetHook(cross(cur), func() {")
			g.hooked = true
			g.literal(n)
			g.hooked = false
			g.line("})")
		case 5:
			g.line("_ = pgo.RunCross(cross(cur))")
		default:
			if g.crossing {
				p, k := g.place()
				if k != kInt {
					p = "_"
				}
				g.line("%s = C%d(%s, %s)", p, g.id, pick(g, "cur", "cross(cur)"), g.expr(kInt, 0))
				return
			}
			g.line("pgo.Run()")
		}
		return
	}
	if g.holds && g.p(35) {
		h := fmt.Sprintf("h%d", g.next())
		g.line("%s := H%d{I%d: I%d{B: %s}}", h, g.id, g.id, g.id, box())
		switch v := g.expr(kInt, 0); g.r.Intn(5) {
		case 0:
			g.line("pgl.Put(%s.B, %s)", h, v)
		case 1:
			g.line("%s.B.V = %s", h, v)
		case 2:
			g.line("pgl.PutBy(%s, %s)", h, v)
		case 3:
			g.line("pgl.PutBy(&%s, %s)", h, v)
		case 4:
			g.line("%s.B.Set(%s)", h, v)
		}
		return
	}
	switch g.r.Intn(20) {
	case 0, 1:
		g.line("pgo.Run()")
	case 2:
		g.line("%s = func() {", g.hook())
		g.hooked = true
		g.literal(n)
		g.hooked = false
		g.line("}")
	case 3:
		g.line("if %s != nil {", g.hook())
		g.line("\t%s()", g.hook())
		g.line("}")
	case 4:
		g.line("pgl.Do(func() {")
		g.literal(n)
		g.line("})")
	case 5:
		g.line("pgl.Inc(%s)", g.expr(kPInt, 0))
	case 6:
		g.line("pgl.Fill(%s, %s)", g.expr(kSlice, 0), g.expr(kInt, 0))
	case 7:
		g.line("(&pgl.Pair{X: %s, Y: %s}).SetX(%s)", box(), box(), g.expr(kInt, 0))
	case 8:
		g.line("pgl.Swap(%s, %s)", box(), box())
	case 9: // a pair held by value: mostly refused
		if !g.p(20) {
			g.realmStmt()
			return
		}
		q := fmt.Sprintf("q%d", g.next())
		g.line("%s := pgl.Pair{X: %s, Y: %s}", q, box(), box())
		g.line("%s.SetX(%s)", q, g.expr(kInt, 0))
	case 10, 11, 12:
		g.line("%s.SetX(%s)", g.expr(kPair, 0), g.expr(kInt, 0))
	case 13:
		g.line("%s.Set(%s)", box(), g.expr(kInt, 0))
	case 14:
		g.line("pgl.PutOf(func() *pgl.Box { return %s }, %s)", box(), g.expr(kInt, 0))
	case 15:
		g.line("_ = pgl.Count(%s)", pick(g, "pgo.List", g.expr(kSlice, 0)))
	case 16: // the VM always stops the first three
		if g.p(25) {
			g.line("%s", pick(g, "pgo.N++", "pgo.List[0] = 5", "pgo.N += 2", "_ = append(pgo.List, 1)", "_ = pgo.List[pgo.N]"))
			return
		}
		fallthrough
	default:
		g.line("%s.V = %s", box(), g.expr(kInt, 0))
	}
}

func (g *gen) boxExpr(d int) string {
	switch n := g.r.Intn(100); {
	case n < 5:
		return "pgo.Mine()"
	case n < 8 && g.fixed:
		return "pgl.Fixed()"
	case n < 12 && d > 0:
		return "pgo.Kept()" // may be nil
	}
	return "(&pgl.Box{V: " + g.expr(kInt, d) + "})"
}
