// Package runcheck runs the emitted Viper beside the real VM and reports what
// the translation believes and the VM shows to be false. It needs no prover.
package runcheck

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Node is one expression. Op says which: "num", "str", "id", "call", ".", "[]",
// "[:=]", "[..]", "len", "?", "old", "forall", "exists", "unfolding", "let",
// "seq", "set", "map", "typed", or an operator.
type Node struct {
	Op   string
	S    string // name of an id, call, field, label or bound variable
	N    *big.Int
	A    []*Node
	Vars []Param
	T    *Type
}

// Type is a Viper type: Int, Ref, Seq[Int], Map[Int,Ref], …
type Type struct {
	Name string
	A    []*Type
}

func (t *Type) String() string {
	if len(t.A) == 0 {
		return t.Name
	}
	s := make([]string, len(t.A))
	for i, a := range t.A {
		s[i] = a.String()
	}
	return t.Name + "[" + strings.Join(s, ",") + "]"
}

// Param is a named, typed variable.
type Param struct {
	Name string
	T    *Type
}

// Clause is a requires, ensures or invariant, with its line in the file.
type Clause struct {
	E    *Node
	Line int
}

// Stmt is one statement. Op is its first word; "=" for an assignment, "do"
// for a call kept for its effect.
type Stmt struct {
	Op         string
	Line       int
	S          string // label, goto target
	E          *Node
	L          []*Node // left side
	V          []Param
	Fields     []string // new(…)
	Body, Else []*Stmt
	Inv        []Clause
}

// Func is a function, predicate or method.
type Func struct {
	Name     string
	Line     int
	Params   []Param
	Results  []Param
	T        *Type
	Pre, Pos []Clause
	Body     *Node   // function, predicate
	Code     []*Stmt // method
	HasBody  bool
}

// Prog is one emitted file.
type Prog struct {
	Fields  map[string]*Type
	Funcs   map[string]*Func
	Preds   map[string]*Func
	Methods map[string]*Func
	Domain  map[string]*Func  // functions of a domain: no body
	Ctors   map[string]*Func  // constructors of an adt
	Axioms  map[string]Clause // by name
	Order   []string          // methods in file order
	Celled  map[string]bool   // fields whose value sits in a cell of its own: x.f.ptr_T
	Realms  map[string]int    // the number the file gives a realm, by path
	Read    map[string]bool   // fields the file reads; it only writes, or holds, the others
}

type tok struct {
	k    byte // 'n', 'i', 'o', 's', 0 at the end
	s    string
	line int
}

var ops = []string{"<==>", "==>", ":=", "==", "!=", "<=", ">=", "&&", "||", "++", "..", "::", "--*"}

func lex(src string) ([]tok, error) {
	var out []tok
	line := 1
	letter := func(c byte) bool {
		return c == '_' || c == '$' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
	}
	digit := func(c byte) bool { return '0' <= c && c <= '9' }
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			j := strings.Index(src[i:], "*/")
			if j < 0 {
				return nil, fmt.Errorf("line %d: open comment", line)
			}
			line += strings.Count(src[i:i+j], "\n")
			i += j + 2
		case digit(c):
			j := i
			for j < len(src) && digit(src[j]) {
				j++
			}
			out = append(out, tok{'n', src[i:j], line})
			i = j
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' && src[j] != '\n' {
				j++
			}
			if j == len(src) || src[j] != '"' {
				return nil, fmt.Errorf("line %d: open string", line)
			}
			out = append(out, tok{'s', src[i+1 : j], line})
			i = j + 1
		case letter(c):
			j := i
			for j < len(src) && (letter(src[j]) || digit(src[j]) || src[j] == '\'') {
				j++
			}
			out = append(out, tok{'i', src[i:j], line})
			i = j
		default:
			s := string(c)
			for _, o := range ops {
				if strings.HasPrefix(src[i:], o) {
					s = o
					break
				}
			}
			out = append(out, tok{'o', s, line})
			i += len(s)
		}
	}
	return out, nil
}

type parser struct {
	t []tok
	p int
	o *Prog
}

type syntaxError struct{ error }

func (p *parser) fail(want string) {
	t := p.peek()
	panic(syntaxError{fmt.Errorf("line %d: want %s, have %q", t.line, want, t.s)})
}

func (p *parser) at(k int) tok {
	if p.p+k < len(p.t) {
		return p.t[p.p+k]
	}
	l := 0
	if len(p.t) > 0 {
		l = p.t[len(p.t)-1].line
	}
	return tok{line: l}
}
func (p *parser) peek() tok { return p.at(0) }
func (p *parser) is(s string) bool {
	t := p.peek()
	return t.k != 'n' && t.k != 0 && t.s == s
}
func (p *parser) eat(s string) bool {
	if p.is(s) {
		p.p++
		return true
	}
	return false
}
func (p *parser) need(s string) {
	if !p.eat(s) {
		p.fail(s)
	}
}
func (p *parser) id() string {
	t := p.peek()
	if t.k != 'i' {
		p.fail("a name")
	}
	p.p++
	return t.s
}

func (p *parser) typ() *Type {
	t := &Type{Name: p.id()}
	if p.eat("[") {
		for {
			t.A = append(t.A, p.typ())
			if !p.eat(",") {
				break
			}
		}
		p.need("]")
	}
	return t
}

func (p *parser) params() []Param {
	var r []Param
	p.need("(")
	for !p.eat(")") {
		n := p.id()
		p.need(":")
		r = append(r, Param{n, p.typ()})
		p.eat(",")
	}
	return r
}

func bin(op string, a, b *Node) *Node { return &Node{Op: op, A: []*Node{a, b}} }

func (p *parser) expr() *Node {
	c := p.iff()
	if p.eat("?") {
		a := p.expr()
		p.need(":")
		return &Node{Op: "?", A: []*Node{c, a, p.expr()}}
	}
	return c
}

func (p *parser) iff() *Node {
	a := p.implies()
	for p.eat("<==>") {
		a = bin("<==>", a, p.implies())
	}
	return a
}

func (p *parser) implies() *Node {
	a := p.level(0)
	if p.eat("==>") {
		return bin("==>", a, p.implies())
	}
	return a
}

var levels = [][]string{
	{"||"},
	{"&&"},
	{"==", "!="},
	{"<", "<=", ">", ">=", "in"},
	{"+", "-", "++", "union", "intersection", "setminus", "subset"},
	{"*", "/", "\\", "%"},
}

func (p *parser) level(n int) *Node {
	if n == len(levels) {
		return p.unary()
	}
	a := p.level(n + 1)
	for {
		hit := ""
		for _, o := range levels[n] {
			if p.is(o) {
				hit = o
			}
		}
		if hit == "" {
			return a
		}
		p.p++
		a = bin(hit, a, p.level(n+1))
	}
}

func (p *parser) unary() *Node {
	if p.eat("-") {
		return &Node{Op: "neg", A: []*Node{p.unary()}}
	}
	if p.eat("!") {
		return &Node{Op: "!", A: []*Node{p.unary()}}
	}
	return p.postfix(p.prim())
}

func (p *parser) postfix(a *Node) *Node {
	for {
		switch {
		case p.eat("."):
			a = &Node{Op: ".", S: p.id(), A: []*Node{a}}
		case p.eat("["):
			if p.eat("..") {
				a = &Node{Op: "[..]", A: []*Node{a, nil, p.expr()}}
				p.need("]")
				continue
			}
			i := p.expr()
			switch {
			case p.eat(":="):
				a = &Node{Op: "[:=]", A: []*Node{a, i, p.expr()}}
				p.need("]")
			case p.eat(".."):
				if p.eat("]") {
					a = &Node{Op: "[..]", A: []*Node{a, i, nil}}
					continue
				}
				a = &Node{Op: "[..]", A: []*Node{a, i, p.expr()}}
				p.need("]")
			default:
				a = &Node{Op: "[]", A: []*Node{a, i}}
				p.need("]")
			}
		default:
			return a
		}
	}
}

func (p *parser) args(end string) []*Node {
	var r []*Node
	for !p.eat(end) {
		r = append(r, p.expr())
		if !p.eat(",") {
			p.need(end)
			break
		}
	}
	return r
}

func (p *parser) quant(op string) *Node {
	q := &Node{Op: op}
	for {
		n := p.id()
		p.need(":")
		q.Vars = append(q.Vars, Param{n, p.typ()})
		if !p.eat(",") {
			break
		}
	}
	p.need("::")
	for p.eat("{") { // triggers say how to search, not what is true
		p.args("}")
	}
	q.A = []*Node{p.expr()}
	return q
}

func (p *parser) prim() *Node {
	t := p.peek()
	p.p++
	switch t.k {
	case 'n':
		n, _ := new(big.Int).SetString(t.s, 10)
		return &Node{Op: "num", N: n}
	case 's':
		return &Node{Op: "str", S: t.s}
	case 'o':
		switch t.s {
		case "(":
			e := p.expr()
			if p.eat(":") {
				e = &Node{Op: "typed", A: []*Node{e}, T: p.typ()}
			}
			p.need(")")
			return e
		case "|":
			e := p.expr()
			p.need("|")
			return &Node{Op: "len", A: []*Node{e}}
		}
	case 'i':
		switch t.s {
		case "forall", "exists":
			return p.quant(t.s)
		case "unfolding":
			q := p.expr1()
			p.need("in")
			return &Node{Op: "unfolding", A: []*Node{q, p.expr()}}
		case "let":
			n := p.id()
			p.need("==")
			p.need("(")
			v := p.expr()
			p.need(")")
			p.need("in")
			return &Node{Op: "let", S: n, A: []*Node{v, p.expr()}}
		case "old":
			l := ""
			if p.eat("[") {
				l = p.id()
				p.need("]")
			}
			p.need("(")
			e := p.expr()
			p.need(")")
			return &Node{Op: "old", S: l, A: []*Node{e}}
		case "Seq", "Set", "Map", "Multiset":
			var ty *Type
			if p.is("[") {
				p.p--
				ty = p.typ()
			}
			p.need("(")
			if t.s != "Map" {
				return &Node{Op: strings.ToLower(t.s), T: ty, A: p.args(")")}
			}
			m := &Node{Op: "map", T: ty}
			for !p.eat(")") {
				k := p.expr()
				p.need(":=")
				m.A = append(m.A, k, p.expr())
				p.eat(",")
			}
			return m
		}
		// On the next line it opens a statement: (c ? m[1] : null).f := 5
		if p.peek().line == t.line && p.eat("(") {
			return &Node{Op: "call", S: t.s, A: p.args(")")}
		}
		return &Node{Op: "id", S: t.s}
	}
	p.p--
	p.fail("an expression")
	return nil
}

// expr1 reads the predicate of an unfolding, which stops at "in".
func (p *parser) expr1() *Node { return p.postfix(p.prim()) }

func (p *parser) specs(f *Func, loop *[]Clause) {
	for {
		l := p.peek().line
		switch {
		case f != nil && p.eat("requires"):
			f.Pre = append(f.Pre, Clause{p.expr(), l})
		case f != nil && p.eat("ensures"):
			f.Pos = append(f.Pos, Clause{p.expr(), l})
		case loop != nil && p.eat("invariant"):
			*loop = append(*loop, Clause{p.expr(), l})
		case p.eat("decreases"):
			if p.is("{") || p.is("requires") || p.is("ensures") || p.is("invariant") || p.topWord() {
				continue
			}
			for {
				if !p.eat("_") && !p.eat("*") {
					p.expr()
				}
				if !p.eat(",") {
					break
				}
			}
			if p.eat("if") {
				p.expr()
			}
		default:
			return
		}
		p.eat(";")
	}
}

func (p *parser) topWord() bool {
	switch p.peek().s {
	case "function", "method", "predicate", "field", "adt", "domain", "import", "axiom", "define", "}":
		return true
	}
	return p.peek().k == 0
}

func (p *parser) block() []*Stmt {
	p.need("{")
	var r []*Stmt
	for !p.eat("}") {
		if p.eat(";") {
			continue
		}
		r = append(r, p.stmt())
	}
	return r
}

func (p *parser) stmt() *Stmt {
	s := &Stmt{Line: p.peek().line}
	if p.is("{") {
		s.Op, s.Body = "{", p.block()
		return s
	}
	w := p.peek()
	if w.k == 'i' && !(p.at(1).k == 'o' && (p.at(1).s == ":=" || p.at(1).s == "." || p.at(1).s == ",")) {
		s.Op = w.s
		switch w.s {
		case "var":
			p.p++
			for {
				n := p.id()
				p.need(":")
				s.V = append(s.V, Param{n, p.typ()})
				if !p.eat(",") {
					break
				}
			}
			if p.eat(":=") {
				s.E = p.expr()
			}
			return s
		case "inhale", "exhale", "assert", "assume", "fold", "unfold":
			p.p++
			s.E = p.expr()
			return s
		case "label", "goto":
			p.p++
			s.S = p.id()
			p.specs(nil, &s.Inv)
			return s
		case "if":
			p.p++
			p.need("(")
			s.E = p.expr()
			p.need(")")
			s.Body = p.block()
			switch {
			case p.is("elseif"):
				p.p++
				p.t[p.p-1].s = "if"
				p.p--
				s.Else = []*Stmt{p.stmt()}
			case p.eat("else"):
				if p.is("if") {
					s.Else = []*Stmt{p.stmt()}
				} else {
					s.Else = p.block()
				}
			}
			return s
		case "while":
			p.p++
			p.need("(")
			s.E = p.expr()
			p.need(")")
			p.specs(nil, &s.Inv)
			s.Body = p.block()
			return s
		}
	}
	e := p.postfix(p.prim())
	if !p.is(":=") && !p.is(",") {
		if e.Op != "call" {
			p.fail("a statement")
		}
		s.Op, s.E = "do", e
		return s
	}
	s.Op, s.L = "=", []*Node{e}
	for p.eat(",") {
		s.L = append(s.L, p.postfix(p.prim()))
	}
	p.need(":=")
	if p.is("new") && p.at(1).s == "(" {
		p.p += 2
		s.Op = "new"
		for !p.eat(")") {
			if p.eat("*") {
				s.Fields = append(s.Fields, "*")
			} else {
				s.Fields = append(s.Fields, p.id())
			}
			p.eat(",")
		}
		return s
	}
	s.E = p.expr()
	return s
}

func (p *parser) top() {
	line := p.peek().line
	switch w := p.id(); w {
	case "field":
		n := p.id()
		p.need(":")
		p.o.Fields[n] = p.typ()
	case "import":
		p.p++
	case "adt":
		p.id()
		if p.eat("[") {
			for !p.eat("]") {
				p.p++
			}
		}
		p.need("{")
		for !p.eat("}") {
			f := &Func{Line: line, Name: p.id()}
			f.Params = p.params()
			p.o.Ctors[f.Name] = f
		}
		if p.eat("derives") {
			p.need("{")
			for !p.eat("}") {
				p.p++
			}
		}
	case "domain":
		p.id()
		if p.eat("[") {
			for !p.eat("]") {
				p.p++
			}
		}
		p.need("{")
		for !p.eat("}") {
			if p.eat("axiom") {
				n := ""
				if !p.is("{") {
					n = p.id()
				}
				p.need("{")
				l := p.peek().line
				if n == "" {
					n = fmt.Sprint("line ", l)
				}
				p.o.Axioms[n] = Clause{p.expr(), l}
				p.need("}")
				continue
			}
			p.eat("unique")
			p.need("function")
			f := &Func{Line: line, Name: p.id()}
			f.Params = p.params()
			p.need(":")
			f.T = p.typ()
			p.o.Domain[f.Name] = f
		}
	case "function", "predicate":
		f := &Func{Line: line, Name: p.id()}
		f.Params = p.params()
		if w == "function" {
			p.need(":")
			f.T = p.typ()
			p.o.Funcs[f.Name] = f
		} else {
			p.o.Preds[f.Name] = f
		}
		p.specs(f, nil)
		if p.eat("{") {
			f.HasBody, f.Body = true, p.expr()
			p.need("}")
		}
	case "method":
		f := &Func{Line: line, Name: p.id()}
		f.Params = p.params()
		if p.eat("returns") {
			f.Results = p.params()
		}
		p.specs(f, nil)
		if p.is("{") {
			f.HasBody, f.Code = true, p.block()
		}
		p.o.Methods[f.Name] = f
		p.o.Order = append(p.o.Order, f.Name)
	default:
		p.p--
		p.fail("a declaration")
	}
}

// Parse reads one emitted file.
var celled = regexp.MustCompile(`\.(\w+)\.ptr_`)

// home and tags: the file says in comments which realm each number is.
var (
	home = regexp.MustCompile(`(?m)^// rlm\(o\): .*; 1 is (\S+)\.$`)
	tags = regexp.MustCompile(`(?m)^// realm tags: (.*)$`)
	tag  = regexp.MustCompile(`(\d+) = ([^\s,]+)`)
)

func Parse(src string) (o *Prog, err error) {
	t, err := lex(src)
	if err != nil {
		return nil, err
	}
	o = &Prog{Fields: map[string]*Type{}, Funcs: map[string]*Func{}, Preds: map[string]*Func{},
		Methods: map[string]*Func{}, Domain: map[string]*Func{}, Ctors: map[string]*Func{}, Axioms: map[string]Clause{}, Celled: map[string]bool{}, Realms: map[string]int{}}
	for _, m := range celled.FindAllStringSubmatch(src, -1) {
		o.Celled[m[1]] = true
	}
	if m := home.FindStringSubmatch(src); m != nil {
		o.Realms[m[1]] = 1
	}
	if m := tags.FindStringSubmatch(src); m != nil {
		for _, p := range tag.FindAllStringSubmatch(m[1], -1) {
			o.Realms[p[2]], _ = strconv.Atoi(p[1])
		}
	}
	p := &parser{t: t, o: o}
	defer func() {
		if e, ok := recover().(syntaxError); ok {
			o, err = nil, e.error
		}
	}()
	for p.peek().k != 0 {
		p.top()
	}
	o.reads()
	return o, nil
}

// reads notes each field the file reads, in its code or in a promise.
func (o *Prog) reads() {
	o.Read = map[string]bool{}
	var in func(e *Node)
	in = func(e *Node) {
		if e == nil {
			return
		}
		if e.Op == "." {
			o.Read[e.S] = true
		}
		if e.Op == "call" && e.S == "acc" && len(e.A) > 0 && e.A[0].Op == "." { // holding it is not reading it
			for _, a := range append(e.A[0].A[:1:1], e.A[1:]...) {
				in(a)
			}
			return
		}
		for _, a := range e.A {
			in(a)
		}
	}
	clauses := func(l []Clause) {
		for _, c := range l {
			in(c.E)
		}
	}
	var code func(l []*Stmt)
	code = func(l []*Stmt) {
		for _, s := range l {
			in(s.E)
			for _, t := range s.L {
				if t.Op == "." && len(t.A) > 0 { // written, and read up to there
					t = t.A[0]
				}
				in(t)
			}
			clauses(s.Inv)
			code(s.Body)
			code(s.Else)
		}
	}
	for _, m := range []map[string]*Func{o.Funcs, o.Preds, o.Methods, o.Domain} {
		for _, f := range m {
			in(f.Body)
			clauses(f.Pre)
			clauses(f.Pos)
			code(f.Code)
		}
	}
	for _, c := range o.Axioms {
		in(c.E)
	}
}
