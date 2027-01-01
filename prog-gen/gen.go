package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"math/rand"
	"regexp"
	"slices"
	"strings"
)

// kind is a type the generator can write. S is the program's own struct.
type kind int

const (
	kInt kind = iota
	kI8
	kU8
	kBool
	kStr
	kSlice
	kArr
	kMap
	kStruct
	kPStruct
	kPInt
	kAny
	kinds
	kBox  // *pgl.Box, in a realm only
	kPair // *pgl.Pair, in a realm only
)

type variable struct {
	name string
	k    kind
	ro   bool // a loop variable: assigning it could loop forever
	kept bool // a pointer parameter: gnoprove infers its rule only if it stays
}

type helper struct {
	name     string
	params   []kind
	promises bool // it has an ensures: a caller knows that and no more
}

// gen writes one program: a struct type, helpers, and a function of no
// arguments, so that the VM gives it exactly one result.
type gen struct {
	r         *rand.Rand
	id        int
	scopes    [][]variable
	helpers   []helper
	out       strings.Builder
	depth     int
	loops     int // asked for so far
	loopDepth int // open around this statement
	fresh     int
	budget    int
	inFunc    int // inside a closure or helper: no return of the program's result

	realm    bool       // the program is part of a realm
	globals  []variable // its package variables
	cur      bool       // the function being written has a cur realm
	crossing bool       // it is P, which may call C
	noArr    bool       // no arrays: gnoprove refuses most realms that have one
	ptrGet   bool       // the struct type has a pointer method
	puts     bool       // the struct type has put, which writes a field and gives its argument
	inv      bool       // its claim is about the realm's state, not a result
	holds    bool       // it has a struct that embeds one with a box
	fixed    bool       // it may use the library's fixed box: mostly refused
	addr     bool       // it takes field addresses; if not, it assigns whole structs
	lits     int        // open closures around this statement
	hooked   bool       // inside what another realm runs: running that again never ends
}

// Reused names on purpose: wrong proofs have come from one name for two things.
var plainNames = []string{"a", "b", "c", "x", "y", "n"}

// Names the proof's own language uses. The VM refuses to reuse a built-in's.
var toolNames = []string{"result", "old", "res0", "tmp", "acc", "perm", "this", "get", "A", "L"}

func (g *gen) typ(k kind) string {
	return [...]string{"int", "int8", "uint8", "bool", "string", "[]int", "[3]int",
		"map[int]int", g.s(), "*" + g.s(), "*int", "any", "", "*pgl.Box", "*pgl.Pair"}[k]
}

func (g *gen) allowed(k kind) kind {
	if g.noArr && k == kArr {
		return kSlice
	}
	return k
}

func (g *gen) field(f string) string {
	if g.noArr && strings.HasPrefix(f, ".Q") {
		return ".A"
	}
	return f
}

func (g *gen) s() string { return fmt.Sprintf("S%d", g.id) }

func (g *gen) limit() string { return fmt.Sprintf("K%d", g.id) }

func (g *gen) p(n int) bool { return g.r.Intn(100) < n }

func pick[T any](g *gen, xs ...T) T { return xs[g.r.Intn(len(xs))] }

func (g *gen) line(f string, a ...any) {
	g.out.WriteString(strings.Repeat("\t", g.depth) + fmt.Sprintf(f, a...) + "\n")
}

func (g *gen) push() { g.scopes = append(g.scopes, nil); g.depth++ }
func (g *gen) pop()  { g.scopes = g.scopes[:len(g.scopes)-1]; g.depth-- }

func (g *gen) declare(name string, k kind, ro bool) {
	i := len(g.scopes) - 1
	g.scopes[i] = append(g.scopes[i], variable{name: name, k: k, ro: ro})
}

// visible lists the variables a name still reaches, innermost first.
func (g *gen) visible(k kind, write bool) []string {
	seen := map[string]bool{}
	var out []string
	for i := len(g.scopes) - 1; i >= 0; i-- {
		for j := len(g.scopes[i]) - 1; j >= 0; j-- {
			v := g.scopes[i][j]
			if !seen[v.name] && v.k == k && !(write && v.ro) {
				out = append(out, v.name)
			}
			seen[v.name] = true
		}
	}
	return out
}

func (g *gen) kindOf(name string) (kind, bool) {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		for _, v := range g.scopes[i] {
			if v.name == name {
				return v.k, true
			}
		}
	}
	return 0, false
}

// isGlobal: name still means the package variable here.
func (g *gen) isGlobal(name string) bool {
	for i := len(g.scopes) - 1; i > 0; i-- {
		for _, v := range g.scopes[i] {
			if v.name == name {
				return false
			}
		}
	}
	return slices.ContainsFunc(g.globals, func(v variable) bool { return v.name == name })
}

func (g *gen) isKept(name string) bool {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		for _, v := range g.scopes[i] {
			if v.name == name {
				return v.kept
			}
		}
	}
	return false
}

func (g *gen) variable(k kind) (string, bool) {
	vs := g.visible(k, false)
	if len(vs) == 0 {
		return "", false
	}
	v := pick(g, vs...)
	if v == g.limit() && g.p(60) { // not the constant most of the time
		v = pick(g, vs...)
	}
	return v, true
}

// name for a new variable, not yet used in this very scope.
func (g *gen) newName() string {
	pool := plainNames
	if g.p(10) {
		pool = []string{g.limit()} // hides the package's constant
	}
	if g.p(8) {
		pool = toolNames
		if len(g.helpers) > 0 && g.p(20) {
			return g.helpers[0].name
		}
	}
	if g.realm && g.p(12) {
		pool = []string{pick(g, g.globals...).name} // hides a package variable
	}
	n := pick(g, pool...)
	for _, v := range g.scopes[len(g.scopes)-1] {
		if v.name == n {
			g.fresh++
			return fmt.Sprintf("v%d", g.fresh)
		}
	}
	return n
}

// Slices always hold at least two elements, so 0 and 1 are in range.
func (g *gen) index() string {
	if v, ok := g.variable(kInt); ok && g.p(3) {
		return v + "&3" // may be out of range
	}
	return g.at("0", "1")
}

// at is one of xs, now and then given by a call that writes a field on the way:
// what stands beside it in the statement is read before that or after it.
func (g *gen) at(xs ...string) string {
	x := pick(g, xs...)
	if !g.puts || !g.p(40) {
		return x
	}
	v, ok := g.variable(kPStruct)
	if !ok {
		return x
	}
	return fmt.Sprintf("%s.put(%s, %s)", v, g.small(), x)
}

func (g *gen) small() string { return fmt.Sprint(g.r.Intn(12)) }

// bits: the prover knows nothing of these, so a result built on one tests little.
func (g *gen) bits() string {
	if g.p(75) {
		return " + 1"
	}
	return pick(g, " & 6", " | 5", " ^ 3", " << 2", " >> 1", " &^ 2")
}

// factor is rarely a variable: a product of two unknowns costs the prover minutes.
func (g *gen) factor() string {
	if v, ok := g.variable(kInt); ok && g.p(5) {
		return v
	}
	return g.small()
}

func (g *gen) expr(k kind, d int) string {
	// A package struct with pointer methods is refused as a value.
	if v, ok := g.variable(k); ok && (d <= 0 || g.p(35)) && !(k == kStruct && g.ptrGet && g.isGlobal(v)) {
		return v
	}
	d--
	sub := func(k kind) string { return g.expr(k, d) }
	switch k {
	case kInt:
		for range 4 {
			switch g.r.Intn(14) {
			case 0, 1, 2:
				if d >= 0 {
					return "(" + sub(kInt) + pick(g, " + "+sub(kInt), " - "+sub(kInt), " * "+g.factor()) + ")"
				}
			case 3:
				if d >= 0 {
					return "(" + sub(kInt) + pick(g, " / 3", " % 4", " / -2", " % -3", g.bits()) + ")"
				}
			case 4:
				if v, ok := g.variable(kInt); ok && g.p(15) {
					return "(" + g.small() + " / " + v + ")" // may divide by zero
				}
				if v, ok := g.variable(kBox); ok {
					return v + pick(g, ".V", ".Get()")
				}
				if v, ok := g.variable(kPair); ok {
					return v + pick(g, ".X.V", ".Y.V", ".X.Get()")
				}
				if v, ok := g.variable(pick(g, kI8, kU8)); ok {
					return "int(" + v + ")"
				}
			case 5:
				if v, ok := g.variable(kSlice); ok {
					return v + "[" + g.index() + "]"
				}
			case 6:
				if v, ok := g.variable(kArr); ok {
					return v + "[" + g.at("0", "1", "2") + "]"
				}
			case 7:
				if v, ok := g.variable(kMap); ok {
					return v + "[" + g.at("0", "1", "2", "3") + "]"
				}
			case 8, 9:
				if v, ok := g.variable(pick(g, kStruct, kPStruct)); ok {
					return v + g.field(pick(g, ".A", ".A", ".L["+g.index()+"]", ".Q["+g.index()+"]", ".get()"))
				}
			case 10:
				if v, ok := g.variable(kPInt); ok {
					return "*" + v
				}
			case 11:
				if v, ok := g.variable(pick(g, kSlice, kMap, kStr)); ok {
					return "len(" + v + ")"
				}
			case 12:
				if len(g.helpers) > 0 && d >= 0 {
					return g.call()
				}
			}
		}
		if g.p(8) {
			return pick(g, "9223372036854775807", "-9223372036854775808", "4611686018427387904")
		}
		if g.puts && g.p(25) {
			return g.at(g.small())
		}
		return pick(g, "", "-") + g.small()
	case kI8, kU8:
		if v, ok := g.variable(k); ok && d >= 0 && g.p(60) {
			return "(" + v + pick(g, " + "+sub(k), " - "+sub(k), " * 3") + ")"
		}
		if d >= 0 && g.p(30) {
			return g.typ(k) + "(" + sub(kInt) + ")"
		}
		return g.typ(k) + "(" + pick(g, "1", "3", "100", "127") + ")"
	case kBool:
		if d < 0 {
			return pick(g, "true", "false")
		}
		switch g.r.Intn(8) {
		case 0:
			return "!" + sub(kBool)
		case 1:
			return "(" + sub(kBool) + pick(g, " && ", " || ") + sub(kBool) + ")"
		case 2:
			return "(" + sub(kStr) + pick(g, " == ", " < ", " != ") + sub(kStr) + ")"
		case 3:
			return "(" + sub(kAny) + pick(g, " == ", " != ") + sub(kAny) + ")"
		case 4:
			if v, ok := g.variable(kPInt); ok {
				return "(" + v + " == " + sub(kPInt) + ")"
			}
		case 5:
			if v, ok := g.variable(kArr); ok {
				return "(" + v + " == " + sub(kArr) + ")"
			}
		}
		return "(" + sub(kInt) + pick(g, " < ", " <= ", " == ", " != ", " > ") + sub(kInt) + ")"
	case kStr:
		if v, ok := g.variable(kStr); ok && d >= 0 && g.p(50) {
			return pick(g, "("+v+" + "+sub(kStr)+")", v)
		}
		return pick(g, `""`, `"a"`, `"ab"`, `"b\n"`, `"é"`)
	case kSlice:
		if v, ok := g.variable(kSlice); ok && g.p(60) {
			if g.p(60) {
				return "append(" + v + ", " + sub(kInt) + ")"
			}
			return pick(g, v+"[:2]", v+"[:]", v+"[len("+v+")-2:]")
		}
		if v, ok := g.variable(kArr); ok && g.addr && g.p(30) {
			return pick(g, v+"[:]", v+"[1:]", v+"[:2]")
		}
		if v, ok := g.variable(pick(g, kStruct, kPStruct)); ok && g.p(40) {
			return v + ".L"
		}
		return "[]int{" + sub(kInt) + ", " + sub(kInt) + pick(g, "", ", "+g.small()) + "}"
	case kArr:
		return "[3]int{" + sub(kInt) + ", " + g.small() + ", " + g.small() + "}"
	case kMap:
		return "map[int]int{1: " + sub(kInt) + ", 2: " + g.small() + "}"
	case kStruct:
		if v, ok := g.variable(kPStruct); ok && g.p(40) {
			return "*" + v
		}
		return g.s() + "{A: " + sub(kInt) + ", L: " + sub(kSlice) + "}"
	case kPStruct:
		if v, ok := g.variable(kStruct); ok && g.p(60) {
			return "&" + v
		}
		if e := g.expr(kStruct, 0); e[0] != '*' {
			return "&" + e
		}
		return "&" + g.s() + "{A: " + sub(kInt) + "}"
	case kPInt:
		if v, ok := g.variable(kInt); ok && g.p(40) && !g.readonly(v) && !(g.inv && g.isGlobal(v)) {
			return "&" + v
		}
		if v, ok := g.variable(pick(g, kStruct, kPStruct)); ok && g.addr {
			return "&" + v + ".A"
		}
		if v, ok := g.variable(kPInt); ok {
			return v
		}
		return "new(int)"
	case kBox:
		return g.boxExpr(d)
	case kPair:
		return "(&pgl.Pair{X: " + sub(kBox) + ", Y: " + sub(kBox) + "})"
	case kAny:
		return "any(" + pick(g, sub(kInt), sub(kI8), sub(kU8), "byte(3)", "int32(3)", "rune(3)", sub(kStr), sub(kBool), sub(kPInt)) + ")"
	}
	panic("kind")
}

func (g *gen) readonly(name string) bool {
	for _, v := range g.visible(kInt, true) {
		if v == name {
			return false
		}
	}
	return true
}

func (g *gen) call() string {
	h := pick(g, g.helpers...)
	if g.loopDepth > 0 && !h.promises { // mostly refused
		return g.small()
	}
	if _, hidden := g.kindOf(h.name); hidden {
		return g.small()
	}
	args := make([]string, len(h.params))
	for i, k := range h.params {
		args[i] = g.expr(k, 0)
	}
	return h.name + "(" + strings.Join(args, ", ") + ")"
}

// place is something an assignment can write, with its kind.
func (g *gen) place() (string, kind) {
	for range 8 {
		k := kind(g.r.Intn(int(kinds)))
		if g.p(35) {
			k = kInt
		}
		if g.realm && g.p(12) {
			k = pick(g, kBox, kPair)
		}
		vs := g.visible(k, true)
		if len(vs) == 0 {
			continue
		}
		v := pick(g, vs...)
		switch k {
		case kSlice:
			if g.isGlobal(v) { // no rule can grant its elements: always refused
				return v, k
			}
			if g.p(60) {
				return v + "[" + g.index() + "]", kInt
			}
		case kArr:
			if g.p(70) {
				return v + "[" + g.at("0", "1", "2") + "]", kInt
			}
		case kMap:
			return v + "[" + g.at("0", "1", "2") + "]", kInt
		case kStruct, kPStruct:
			if g.p(80) {
				return v + g.field(pick(g, ".A", ".A", ".L["+g.index()+"]", ".Q["+g.index()+"]")), kInt
			}
		case kPInt:
			if g.p(80) {
				return "*" + v, kInt
			}
		case kBox:
			if g.p(70) {
				return v + ".V", kInt
			}
		case kPair:
			if g.p(80) {
				return v + pick(g, ".X.V", ".Y.V"), kInt
			}
		}
		if g.addr && (k == kArr || k == kStruct && !g.p(30)) || g.isKept(v) && !g.p(10) {
			continue
		}
		return v, k
	}
	return "_", kInt
}

func (g *gen) block(n int) {
	g.push()
	for range n {
		g.stmt()
	}
	g.pop()
}

func (g *gen) decl(k kind) {
	k = g.allowed(k)
	n := g.newName()
	// A second variable of one name keeps its type: read for the other, it
	// gives a wrong value, where a wrong type would only be an error.
	if old, ok := g.kindOf(n); ok && g.p(75) {
		k = old
	}
	e := g.expr(k, 2)
	if k == kAny || g.p(25) {
		g.line("var %s %s = %s", n, g.typ(k), e)
	} else {
		if k == kBool {
			e = loads(e)
		}
		g.line("%s := %s", n, e)
	}
	g.declare(n, k, false)
	g.line("_ = %s", n)
}

var nameOrElem = regexp.MustCompile(`^(\w+)(\[[01]\])?$`)

// loads gives the first value e of a bool a type where it may have none: the
// VM does not load `x := !(a == b)` or `x := a == b || true`.
func loads(e string) string {
	if strings.Contains(e, "!(") || strings.Contains(e, "&&") || strings.Contains(e, "||") {
		return "bool(" + e + ")"
	}
	return e
}

// swappable: gnoprove refuses a swap of map entries, fields and *p.
func (g *gen) swappable(p string) bool {
	m := nameOrElem.FindStringSubmatch(p)
	if m == nil || p == "_" {
		return false
	}
	k, _ := g.kindOf(m[1])
	return k == kInt || k == kSlice
}

func (g *gen) assign() {
	p, k := g.place()
	switch {
	case g.inv && g.p(70) && p == fmt.Sprintf("g%d_0", g.id):
		// The claim is about this one: a value the prover knows cannot fail it.
		g.line("%s = %s", p, g.small())
	case k == kInt && g.p(60) && strings.Contains(p, ".put("): // beside it, something made of what put writes
		v, ok := g.variable(kPStruct)
		if !ok {
			v = p[strings.Index(p, "[")+1 : strings.Index(p, ".put(")]
		}
		g.line("%s = %s", p, pick(g, "[]int{"+v+".A, "+g.small()+"}[0]", "(&"+g.s()+"{A: "+v+".A}).A", v+".A", g.expr(kInt, 2)))
	case k == kInt && p != "_" && g.p(40):
		g.line("%s %s", p, pick(g, "+= "+g.expr(k, 1), "-= "+g.expr(k, 1), "*= "+g.factor()))
	case k == kInt && p != "_" && g.p(20):
		g.line("%s%s", p, pick(g, "++", "--"))
	case k == kStruct && g.p(60): // made of what the assignment overwrites
		g.line("%s = %s{A: %s, L: []int{%s.A, %s.L[%s]}}", p, g.s(), g.expr(kInt, 1), p, p, g.index())
	case k == kInt && g.p(20):
		q, k2 := g.place()
		if k2 == kInt && g.swappable(p) && g.swappable(q) {
			g.line("%s, %s = %s, %s", p, q, q, p)
			return
		}
		fallthrough
	default:
		g.line("%s = %s", p, g.expr(k, 2))
	}
}

func (g *gen) stmt() {
	if g.budget--; g.budget < 0 || g.depth > 4 {
		g.assign()
		return
	}
	if g.realm && g.p(40) {
		g.realmStmt()
		return
	}
	n := 1 + g.r.Intn(3)
	switch g.r.Intn(20) {
	case 0, 1, 2, 3:
		g.decl(kind(g.r.Intn(int(kinds))))
	case 4, 5, 6, 7, 8:
		g.assign()
	case 9, 10:
		g.line("if %s {", g.expr(kBool, 2))
		g.block(n)
		if g.p(50) {
			g.line("} else {")
			g.block(n)
		}
		g.line("}")
	case 11:
		g.line("%s", pick(g, "if true {", "switch {\ndefault:"))
		g.block(n)
		g.line("}")
	case 12:
		g.line("switch %s {", g.expr(kInt, 1))
		g.line("case %s:", g.small())
		g.block(1)
		g.line("case %s, 1%s:", g.expr(kInt, 0), g.small())
		g.block(1)
		if g.p(20) {
			g.depth++
			g.line("fallthrough")
			g.depth--
		}
		g.line("default:")
		g.block(1)
		g.line("}")
	case 13, 14:
		if g.p(75) {
			g.ruledLoop(n)
			return
		}
		g.loop(n)
	case 15:
		// One in another may use nothing of the function: mostly refused.
		if g.lits > 0 && !g.p(10) {
			g.assign()
			return
		}
		// A closure, called at once, later, or on return.
		f := fmt.Sprintf("f%d", g.next())
		g.inFunc++
		g.lits++
		if g.p(30) && g.loopDepth == 0 && g.inFunc == 1 {
			g.line("defer func() {")
			g.block(n)
			g.line("}()")
		} else {
			g.line("%s := func() {", f)
			g.block(n)
			g.line("}")
			g.assign()
			g.line("%s()", f)
		}
		g.inFunc--
		g.lits--
	case 16:
		if len(g.helpers) > 0 { // in turn: what one call leaves, the next one meets
			for range 1 + g.r.Intn(3) {
				p, k := g.place()
				if k != kInt || g.p(40) {
					p = "_"
				}
				g.line("%s = %s", p, g.call())
			}
			return
		}
		g.assign()
	case 17:
		if v, ok := g.variable(kAny); ok {
			g.line("switch t := %s.(type) {", v)
			for _, k := range []kind{kInt, kU8, kPInt} {
				g.line("case %s:", g.typ(k))
				g.push()
				g.declare("t", k, false)
				g.line("_ = t")
				g.stmt()
				g.pop()
			}
			g.line("}")
			return
		}
		g.decl(kAny)
	case 18:
		if v, ok := g.variable(kMap); ok {
			g.line("delete(%s, %s)", v, pick(g, "1", "2"))
			return
		}
		if v, ok := g.variable(kSlice); ok {
			g.line("copy(%s, %s)", v, g.expr(kSlice, 1))
			return
		}
		g.assign()
	case 19:
		if g.inFunc == 0 && g.depth > 1 && g.p(50) {
			g.line("if %s {", g.expr(kBool, 1))
			g.line("\treturn %s", g.expr(kInt, 1))
			g.line("}")
			return
		}
		g.assign()
	}
}

func (g *gen) next() int { g.fresh++; return g.fresh }

func (g *gen) loop(n int) {
	// Without an invariant the prover forgets the heap at a loop: a program
	// with one is tested up to there. So only every fifth program may loop.
	if g.loops++; g.loops > 3 || g.id%5 != 0 {
		g.decl(kind(g.r.Intn(int(kinds))))
		return
	}
	i, v := g.newName(), fmt.Sprintf("v%d", g.next())
	var head string
	ks, vs := []variable{{name: i, k: kInt, ro: true}}, true
	switch g.r.Intn(6) {
	case 0, 1:
		head, vs = fmt.Sprintf("for %s := 0; %s < %d; %s++ {", i, i, 1+g.r.Intn(3), i), false
	case 2:
		if s, ok := g.variable(kArr); ok {
			head = fmt.Sprintf("for %s, %s := range %s {", i, v, s)
		}
	case 3:
		if s, ok := g.variable(kMap); ok {
			head = fmt.Sprintf("for %s, %s := range %s {", i, v, s)
		}
	}
	if head == "" {
		head = fmt.Sprintf("for %s, %s := range %s {", i, v, g.expr(kSlice, 0))
	}
	if vs {
		ks = append(ks, variable{name: v, k: kInt})
	}
	g.line("%s", head)
	g.loopDepth++
	defer func() { g.loopDepth-- }()
	g.push()
	for _, k := range ks {
		g.declare(k.name, k.k, k.ro)
		g.line("_ = %s", k.name)
	}
	for range n {
		g.stmt()
	}
	if g.p(25) {
		g.line("if %s {", g.expr(kBool, 1))
		g.line("\t%s", pick(g, "break", "continue"))
		g.line("}")
	}
	g.pop()
	g.line("}")
}

// ruledLoop writes a counted loop whose invariants say what one place becomes
// and that another stays. They are true unless the body reaches those places
// through another name: then the proof must fail, not the promise hold.
func (g *gen) ruledLoop(n int) {
	if g.loops++; g.loops > 3 || g.loopDepth > 0 {
		g.assign()
		return
	}
	step, turns := 1+g.r.Intn(4), 2+g.r.Intn(3)
	acc, own := fmt.Sprintf("s%d", g.next()), ""
	local := true
	if g.p(70) {
		if p, o, ok := g.cell(); ok {
			acc, own, local = p, o, false
		}
	}
	was := fmt.Sprintf("w%d", g.next())
	if local {
		g.line("%s := %s", acc, g.small())
		g.line("_ = %s", acc)
	}
	g.line("%s := %s", was, acc)
	g.line("_ = %s", was) // Go does not see the rules
	rules := []string{own, fmt.Sprintf("%s == %s + I*%d", acc, was, step)}
	if p, o, ok := g.cell(); ok && p != acc {
		w := fmt.Sprintf("w%d", g.next())
		g.line("%s := %s", w, p)
		g.line("_ = %s", w)
		rules = append(rules, o, p+" == "+w)
	}
	i := fmt.Sprintf("i%d", g.next())
	g.line("// @ invariant 0 <= %s && %s <= %d", i, i, turns)
	for _, r := range rules {
		if r != "" {
			g.line("// @ invariant %s", strings.Replace(r, " + I*", " + "+i+"*", 1))
		}
	}
	g.line("for %s := 0; %s < %d; %s++ {", i, i, turns, i)
	g.loopDepth++
	g.push()
	g.declare(i, kInt, true)
	g.line("_ = %s", i)
	at := g.out.Len()
	if !slices.ContainsFunc(rules, func(r string) bool { return strings.HasPrefix(r, "owns(") }) {
		for range n - 1 {
			g.stmt()
		}
	} else if g.p(30) { // a rule that owns one place takes the others away
		g.assign()
	}
	// The step comes last, and by the outer name: a variable of the body may hide it.
	body := g.out.String()[at:]
	g.pop()
	if root := nameOrElemRoot.FindString(strings.TrimLeft(acc, "*")); strings.Contains(body, root+" :=") || strings.Contains(body, "var "+root+" ") {
		body = ""
	}
	kept := g.out.String()[:at]
	g.out.Reset()
	g.out.WriteString(kept + body)
	g.line("\t%s += %d", acc, step)
	g.loopDepth--
	g.line("}")
	if local {
		g.declare(acc, kInt, true) // its address or a closure would turn it into a cell the rule must own
	}
}

var nameOrElemRoot = regexp.MustCompile(`^\w+`)

// cell is an int place that holds a value, and what a loop's rule must own to
// speak of it. gnoprove refuses a rule over a name declared twice, so a local
// is reached through a new pointer: one more name for it, on purpose.
func (g *gen) cell() (place, own string, ok bool) {
	k := pick(g, kInt, kInt, kPInt, kPStruct, kBox)
	vs := slices.DeleteFunc(g.visible(k, true), func(v string) bool { return g.isKept(v) })
	if len(vs) == 0 {
		return "", "", false
	}
	v := pick(g, vs...)
	if k == kInt && g.isGlobal(v) {
		return v, "", true
	}
	q, e, f := fmt.Sprintf("q%d", g.next()), v, ""
	switch k {
	case kInt:
		e = "&" + v
	case kPStruct:
		f = ".A"
	case kBox:
		f = ".V"
	}
	g.line("%s := %s", q, e)
	if place = q + f; f == "" {
		place = "*" + q
	}
	return place, "owns(" + place + ")", true
}

// header writes the constant, the struct type and its method.
func (g *gen) header() {
	// Typed: the VM crashes on `const K = 1` when a function writes `K := K`.
	g.line("const %s int = %d", g.limit(), 13+g.r.Intn(50))
	g.scopes[0] = []variable{{name: g.limit(), k: kInt, ro: true}}
	g.line("")
	g.line("type %s struct {", g.s())
	g.line("\tA int")
	g.line("\tL []int")
	if !g.noArr {
		g.line("\tQ [2]int")
	}
	g.line("}")
	g.line("")
	if g.p(50) {
		g.line("func (s %s) get() int { return %s }", g.s(), "s"+g.field(pick(g, ".A", ".Q[1]", ".A + 1")))
	} else {
		g.ptrGet = true
		g.line("// @ preserves s != nil && reads(s.A, 1/4)")
		g.line("func (s *%s) get() int { return s.A }", g.s())
	}
	if g.puts = g.p(40); g.puts {
		g.line("")
		g.line("// @ preserves s != nil && owns(s.A)")
		g.line("// @ ensures s.A == n && result == r")
		g.line("func (s *%s) put(n, r int) int {\n\ts.A = n\n\treturn r\n}", g.s())
	}
}

// program returns the source of program id; its function is P<id>.
func program(seed int64, id int) string {
	g := &gen{r: rand.New(rand.NewSource(seed*1_000_003 + int64(id))), id: id, scopes: [][]variable{nil}}
	g.addr, g.noArr = g.p(50), g.p(50)
	g.header()
	for h := range g.r.Intn(3) {
		g.helper(h)
	}
	g.budget = 6 + g.r.Intn(14)
	named := g.p(40)
	g.line("")
	if named {
		g.line("func P%d() (res int) {", id)
	} else {
		g.line("func P%d() int {", id)
	}
	g.push()
	if named {
		g.declare("res", kInt, false)
	}
	if g.puts {
		g.decl(kPStruct)
	}
	for range 2 + g.r.Intn(3) {
		g.decl(kind(g.r.Intn(int(kAny))))
	}
	for range 3 + g.r.Intn(6) {
		g.stmt()
	}
	if named && g.p(40) {
		g.line("return")
	} else {
		g.line("return %s", g.expr(kInt, 1))
	}
	g.pop()
	g.line("}")
	return g.out.String()
}

// promised writes a helper with a true promise, so that what a program knows
// after several calls comes from promises and not from the body.
func (g *gen) promised(h helper) {
	h.promises = true
	c := 1 + g.r.Intn(5)
	small := func(p string) string { return fmt.Sprintf("-1000 < old(%s) && old(%s) < 1000 ==> ", p, p) }
	g.line("")
	switch g.r.Intn(4) {
	case 0:
		h.params = []kind{kInt}
		g.line("// @ ensures -1000 < a && a < 1000 ==> result == a + %d", c)
		g.line("func %s(a int) int { return a + %d }", h.name, c)
	case 1:
		h.params = []kind{kPInt}
		g.line("// @ preserves a != nil && owns(*a)")
		g.line("// @ ensures %s*a == old(*a) + %d", small("*a"), c)
		g.line("// @ ensures result == old(*a)")
		g.line("func %s(a *int) int {\n\tr := *a\n\t*a += %d\n\treturn r\n}", h.name, c)
	case 2:
		h.params = []kind{kSlice}
		g.line("// @ preserves reads(a, 1/2) && len(a) >= 2 && owns(a[0]) && owns(a[1])")
		g.line("// @ ensures %sa[0] == old(a[0]) + %d", small("a[0]"), c)
		g.line("// @ ensures a[1] == old(a[1]) && result == a[1]")
		g.line("func %s(a []int) int {\n\ta[0] += %d\n\treturn a[1]\n}", h.name, c)
	default:
		h.params = []kind{kPStruct, kInt}
		g.line("// @ preserves a != nil && owns(a.A)")
		g.line("// @ ensures a.A == b && result == old(a.A)")
		g.line("func %s(a *%s, b int) int {\n\tr := a.A\n\ta.A = b\n\treturn r\n}", h.name, g.s())
	}
	g.helpers = append(g.helpers, h)
}

func (g *gen) helper(i int) {
	h := helper{name: fmt.Sprintf("h%d_%d", g.id, i)}
	// A claim on the state is every function's, and one with no rules mostly
	// fails for want of permission, which tests nothing.
	if g.inv || g.p(40) {
		g.promised(h)
		return
	}
	var ps []string
	g.push()
	for j := range 1 + g.r.Intn(2) {
		k := pick(g, kInt, kPInt, kPInt, kSlice, kPStruct, kStruct, kArr, kMap)
		if g.realm && g.p(30) {
			k = pick(g, kBox, kPair)
		}
		k = g.allowed(k)
		n := plainNames[j]
		h.params = append(h.params, k)
		g.declare(n, k, false)
		g.scopes[len(g.scopes)-1][j].kept = k == kPInt || k == kPStruct || k == kBox || k == kPair
		ps = append(ps, n+" "+g.typ(k))
	}
	g.depth = 0
	g.line("")
	g.owned()
	g.line("func %s(%s) int {", h.name, strings.Join(ps, ", "))
	g.depth, g.budget, g.inFunc = 1, 3, 1
	for range 1 + g.r.Intn(3) {
		g.stmt()
	}
	g.line("return %s", g.expr(kInt, 1))
	g.inFunc, g.loops = 0, 0
	g.pop()
	g.depth = 0
	g.line("}")
	g.helpers = append(g.helpers, h)
}

// wellTyped drops what the generator got wrong. Go accepts what Gno accepts
// here, once it knows Gno's realm type and cross.
func wellTyped(src string) error {
	_, err := checked("pg", realmImports(src)+src, nil)
	return err
}

type importMap map[string]*types.Package

func (m importMap) Import(path string) (*types.Package, error) {
	if p := m[path]; p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("no package %s", path)
}

func checked(name, src string, imports importMap) (*types.Package, error) {
	if imports == nil && strings.Contains(src, "import ") {
		imports = importMap{}
		for _, dep := range []struct{ path, name, src string }{
			{"errors", "errors", "\npackage errors\nfunc New(s string) error { return nil }\n"},
			{"strconv", "strconv", "\npackage strconv\nfunc Itoa(n int) string { return \"\" }\nfunc Atoi(s string) (int, error) { return 0, nil }\nfunc FormatInt(n int64, b int) string { return \"\" }\nfunc FormatUint(n uint64, b int) string { return \"\" }\nfunc FormatBool(b bool) string { return \"\" }\nfunc Quote(s string) string { return s }\nfunc ParseUint(s string, b, n int) (uint64, error) { return 0, nil }\n"},
			{"html", "html", "\npackage html\nfunc EscapeString(s string) string { return s }\n"},
			{"chain/markdown", "markdown", "\npackage markdown\nfunc StripBidiAndZeroWidth(s string) string { return s }\nfunc NormalizeBreaks(s string) string { return s }\n"},
			{"math/bits", "bits", "\npackage bits\nfunc Add64(x, y, c uint64) (uint64, uint64) { return 0, 0 }\nfunc Sub64(x, y, c uint64) (uint64, uint64) { return 0, 0 }\nfunc Mul64(x, y uint64) (uint64, uint64) { return 0, 0 }\nfunc Div64(h, l, y uint64) (uint64, uint64) { return 0, 0 }\nfunc Len64(x uint64) int { return 0 }\n"},
			{"chain/runtime", "runtime", "\npackage runtime\ntype Realm struct{}\nfunc (Realm) Address() address { return \"\" }\nfunc (Realm) PkgPath() string { return \"\" }\nfunc ChainDomain() string { return \"\" }\n"},
			{"chain/runtime/unsafe", "unsafe", "\npackage unsafe\nimport \"chain/runtime\"\nfunc CurrentRealm() runtime.Realm { return runtime.Realm{} }\nfunc PreviousRealm() runtime.Realm { return runtime.Realm{} }\n"},
			{"math", "math", "\npackage math\nconst (\n\tMaxInt64 = 1<<63 - 1\n\tMinInt64 = -1 << 63\n\tMaxInt32 = 1<<31 - 1\n\tMaxInt8 = 1<<7 - 1\n)\n"},
			{"strings", "strings", "\npackage strings\ntype Builder struct{}\nfunc (*Builder) WriteString(s string) (int, error) { return 0, nil }\nfunc (*Builder) String() string { return \"\" }\nfunc (*Builder) WriteByte(c byte) error { return nil }\nfunc (*Builder) WriteRune(r rune) (int, error) { return 0, nil }\nfunc (*Builder) Len() int { return 0 }\nfunc HasPrefix(a, b string) bool { return false }\nfunc Contains(a, b string) bool { return false }\nfunc Index(a, b string) int { return 0 }\nfunc Repeat(s string, n int) string { return s }\nfunc TrimSpace(s string) string { return s }\nfunc ToUpper(s string) string { return s }\nfunc ToLower(s string) string { return s }\nfunc Split(s, b string) []string { return nil }\nfunc Join(l []string, b string) string { return b }\nfunc TrimPrefix(s, b string) string { return s }\nfunc ReplaceAll(s, a, b string) string { return s }\nfunc IndexByte(s string, c byte) int { return 0 }\nfunc SplitN(s, b string, n int) []string { return nil }\nfunc Cut(s, b string) (string, string, bool) { return s, b, false }\nfunc Trim(s, b string) string { return s }\nfunc Replace(s, a, b string, n int) string { return s }\nfunc Fields(s string) []string { return nil }\nfunc LastIndex(a, b string) int { return 0 }\nfunc Count(a, b string) int { return 0 }\nfunc HasSuffix(a, b string) bool { return false }\nfunc EqualFold(a, b string) bool { return false }\n"},
			{pglPath, "pgl", pglSource}, {pgoPath, "pgo", pgoSource},
		} {
			_, body, _ := strings.Cut(dep.src, "\npackage "+dep.name+"\n")
			p, err := checked(dep.name, body, imports)
			if err != nil {
				return nil, err
			}
			imports[dep.path] = p
		}
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, text := range []string{src, "import \"gno\"\ntype realm = gno.Realm\ntype address = gno.Address\nfunc cross(r realm) realm { return r }\n"} {
		f, err := parser.ParseFile(fset, fmt.Sprintf("f%d.go", len(files)), "package "+name+"\n"+text, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	with := importMap{"gno": builtins}
	for path, p := range imports {
		with[path] = p
	}
	conf := types.Config{Importer: with}
	return conf.Check(name, fset, files, nil)
}

// builtins declares the types that Gno has and Go has not, as a package.
var builtins = func() *types.Package {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "gno.go", "package gno\ntype Address string\nfunc (a Address) String() string { return string(a) }\nfunc (a Address) IsValid() bool { return false }\ntype Realm interface {\n\tPrevious() Realm\n\tAddress() Address\n\tPkgPath() string\n}\n", 0)
	if err != nil {
		panic(err)
	}
	p, err := (&types.Config{}).Check("gno", fset, []*ast.File{f}, nil)
	if err != nil {
		panic(err)
	}
	return p
}()
