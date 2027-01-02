package main

import (
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"strings"
)

// A program of -rules asks how a rule is read: R computes in Gno what its
// rule says, `ensures result == (RULE)`, and P calls it with several values.
// The rule is written with no more brackets than it needs, its twin with all
// of them, so the two share no reading of what binds closer.

// said is one expression: as a rule writes it, and as Gno computes it.
type said struct {
	rule, code string
	level      int // how close the rule's operator binds, as atoms do at 9
}

type ruler struct {
	r       *rand.Rand
	names   map[string]string // what the program calls s, t, m, ...
	bound   []bound
	old     bool // inside old(...)
	fresh   int
	useOld  bool
	noQuant int
}

type bound struct{ rule, code, typ, list string } // list: what it is an index or a key of

func (g *ruler) p(n int) bool             { return g.r.Intn(100) < n }
func (g *ruler) pick(xs ...string) string { return xs[g.r.Intn(len(xs))] }
func (g *ruler) next(s string) string     { g.fresh++; return fmt.Sprintf("%s%d", s, g.fresh) }
func atom(rule, code string) said         { return said{rule, code, 9} }
func (x said) in(level int) string {
	if x.level < level {
		return "(" + x.rule + ")"
	}
	return x.rule
}

// place is a part of the arguments, as the rule names it and as the code does:
// inside old(...) the code reads what it saved at entry.
func (g *ruler) place(v, rest string) said {
	n := g.names[v]
	c := n
	if g.old && v != "q" {
		c = "was_" + v
	}
	return atom(n+rest, c+rest)
}

func (g *ruler) int(d int) said {
	if d > 0 {
		switch g.r.Intn(9) {
		case 0, 1:
			op := g.pick("+", "-", "*")
			a, b := g.int(d-1), g.int(d-1)
			l := 5
			if op == "*" {
				l = 6
			}
			return said{a.in(l) + " " + op + " " + b.in(l+1), "(" + a.code + " " + op + " " + b.code + ")", l}
		case 2:
			op, by := g.pick("/", "%"), g.pick("2", "3", "-3", "7")
			a := g.int(d - 1)
			return said{a.in(6) + " " + op + " " + by, "(" + a.code + " " + op + " (" + by + "))", 6}
		case 3:
			a := g.int(d - 1)
			if strings.HasPrefix(a.in(7), "-") { // "--a" is no expression
				return a
			}
			return said{"-" + a.in(7), "(-" + a.code + ")", 7}
		case 4:
			c, a, b := g.bool(d-1), g.int(d-1), g.int(d-1)
			return atom("ite("+c.rule+", "+a.rule+", "+b.rule+")", "iteInt("+c.code+", "+a.code+", "+b.code+")")
		case 5:
			if g.useOld && !g.old {
				return g.oldOf(func() said { return g.int(d - 1) })
			}
		}
	}
	switch g.r.Intn(13) {
	case 0, 1:
		return g.place(g.pick("a", "b"), "")
	case 2:
		return atom("len("+g.place("s", "").rule+")", "len("+g.place("s", "").code+")")
	case 3:
		t := g.place(g.pick("t", "u"), "")
		return atom("len("+t.rule+")", "len("+t.code+")")
	case 4:
		return g.place("p", ".n")
	case 5:
		return g.place("p", ".x")
	case 6:
		return g.place("s", "["+g.pick("0", "1", "len("+g.names["s"]+")-1")+"]").fixLen(g)
	case 7:
		i := g.pick("0", "1")
		s := g.place("s", "")
		return atom("view("+s.rule+")["+i+"]", s.code+"["+i+"]")
	case 8:
		m, k := g.place("m", ""), g.key()
		return atom(m.rule+"["+k.rule+"]", m.code+"["+k.code+"]")
	case 10:
		return g.place("ar", "["+g.pick("0", "1", "2")+"]")
	case 11:
		if x, ok := g.boundOf("int"); ok {
			if x.list != "" && g.p(50) {
				l := g.place(x.list, "")
				return atom(l.rule+"["+x.rule+"]", l.code+"["+x.code+"]")
			}
			return atom(x.rule, x.code)
		}
	}
	return atom(g.literal())
}

// fixLen: an index `len(s)-1` names s twice, and the code's own s both times.
func (x said) fixLen(g *ruler) said {
	if g.old {
		x.code = strings.ReplaceAll(x.code, "len("+g.names["s"]+")", "len(was_s)")
	}
	return x
}

func (g *ruler) literal() (rule, code string) {
	n := g.r.Intn(4)
	switch g.r.Intn(12) {
	case 0:
		return fmt.Sprintf("0x%x", n), fmt.Sprint(n)
	case 1:
		return fmt.Sprintf("0%o", n), fmt.Sprint(n)
	case 2:
		return fmt.Sprintf("0_%d", n), fmt.Sprint(n)
	case 3:
		return fmt.Sprintf("0b%b", n), fmt.Sprint(n)
	}
	return fmt.Sprint(n), fmt.Sprint(n)
}

func (g *ruler) boundOf(typ string) (bound, bool) {
	var fit []bound
	for _, b := range g.bound {
		if b.typ == typ {
			fit = append(fit, b)
		}
	}
	if fit == nil {
		return bound{}, false
	}
	return fit[g.r.Intn(len(fit))], true
}

// oldOf is old(e), and e computed from what was saved at entry.
func (g *ruler) oldOf(e func() said) said {
	g.old = true
	x := e()
	g.old = false
	return atom("old("+x.rule+")", x.code)
}

func (g *ruler) key() said {
	if x, ok := g.boundOf("string"); ok && g.p(60) {
		return atom(x.rule, x.code)
	}
	return g.str(0)
}

func (g *ruler) str(d int) said {
	if d > 0 {
		switch g.r.Intn(4) {
		case 0:
			a, b := g.str(d-1), g.str(d-1)
			return said{a.in(5) + " + " + b.in(6), "(" + a.code + " + " + b.code + ")", 5}
		case 1:
			c, a, b := g.bool(d-1), g.str(d-1), g.str(d-1)
			return atom("ite("+c.rule+", "+a.rule+", "+b.rule+")", "iteStr("+c.code+", "+a.code+", "+b.code+")")
		case 2:
			if g.useOld && !g.old {
				return g.oldOf(func() said { return g.str(d - 1) })
			}
		}
	}
	switch g.r.Intn(6) {
	case 0:
		return g.place("t", "")
	case 1:
		return g.place("u", "")
	case 2:
		return g.place("p", ".s")
	case 3:
		if x, ok := g.boundOf("string"); ok {
			return atom(x.rule, x.code)
		}
	}
	if g.p(50) {
		l := ruleKeys[g.r.Intn(len(ruleKeys))]
		return atom(l, l)
	}
	l := trickyTexts[g.r.Intn(len(trickyTexts))]
	return atom(l, l)
}

// trickyTexts are strings with something a reader of rules looks for.
var trickyTexts = []string{
	`"a"`, `""`, `"ab"`, `"a b"`, `"==>"`, `"a ==> b"`, `"::"`, `"forall j int :: "`, `"&&"`, `"a || b"`,
	`"\"a\""`, `"\""`, `"//"`, `"a // b"`, `"old(a)"`, `"result"`, `"("`, `")"`, `"{"`, `"}"`, `"/*"`, `"*/"`, "`a`", "`\\n`",
	"`\"`", `"\\"`, `"\n"`, `"\t"`, `"\x61"`, `"\u0061"`, `"é"`, `"'"`, `", "`, `"@"`, `"1/2"`, `"len(s)"`,
}

var ordered = []string{"<", "<=", ">", ">=", "==", "!="}

func (g *ruler) bool(d int) said {
	if d > 0 {
		switch g.r.Intn(12) {
		case 0, 1:
			a, b := g.bool(d-1), g.bool(d-1)
			return said{a.in(3) + " && " + b.in(4), "(" + a.code + " && " + b.code + ")", 3}
		case 2, 3:
			a, b := g.bool(d-1), g.bool(d-1)
			return said{a.in(2) + " || " + b.in(3), "(" + a.code + " || " + b.code + ")", 2}
		case 4, 5:
			a, b := g.bool(d-1), g.bool(d-1)
			return said{a.in(2) + " ==> " + b.in(1), "(!" + a.code + " || " + b.code + ")", 1}
		case 6:
			a := g.bool(d - 1)
			return said{"!" + a.in(7), "(!" + a.code + ")", 7}
		case 7:
			op := g.pick("==", "!=")
			a, b := g.bool(d-1), g.bool(d-1)
			return said{a.in(4) + " " + op + " " + b.in(5), "(" + a.code + " " + op + " " + b.code + ")", 4}
		case 8, 9:
			if g.noQuant < 2 {
				return g.quantified(d)
			}
		case 10:
			if g.useOld && !g.old {
				return g.oldOf(func() said { return g.bool(d - 1) })
			}
		case 11:
			if g.useOld && !g.old {
				x := g.pick("p.n", "p.s", "a", "p.x")
				v, rest, _ := strings.Cut(x, ".")
				if rest != "" {
					rest = "." + rest
				}
				now := g.place(v, rest)
				return atom("unchanged("+now.rule+")", "("+now.code+" == was_"+v+rest+")")
			}
		}
	}
	switch g.r.Intn(10) {
	case 0, 1, 2:
		op := ordered[g.r.Intn(len(ordered))]
		a, b := g.int(max(d, 1)-1), g.int(max(d, 1)-1)
		return said{a.in(5) + " " + op + " " + b.in(5), "(" + a.code + " " + op + " " + b.code + ")", 4}
	case 3, 4:
		op := ordered[g.r.Intn(len(ordered))]
		a, b := g.str(max(d, 1)-1), g.str(max(d, 1)-1)
		return said{a.in(5) + " " + op + " " + b.in(5), "(" + a.code + " " + op + " " + b.code + ")", 4}
	case 5:
		m, k := g.place("m", ""), g.key()
		return atom("has("+m.rule+", "+k.rule+")", "hasKey("+m.code+", "+k.code+")")
	case 6:
		op := g.pick("==", "!=")
		q := g.place(g.pick("q", "e"), "")
		return said{q.rule + " " + op + " nil", "(" + q.code + " " + op + " nil)", 4}
	case 7:
		return g.place("p", ".ok")
	case 8:
		t, op, by := g.place("t", g.pick("[0]", "[1]")), ordered[g.r.Intn(len(ordered))], g.pick("'a'", "97", "'\\''", "'='", "'\\x62'")
		return said{t.rule + " " + op + " " + by, "(" + t.code + " " + op + " " + by + ")", 4}
	}
	return g.place("c", "")
}

// quantified is a forall or an exists over the places of s or the keys of m.
// Its body goes on to the end, so it needs brackets where more follows.
func (g *ruler) quantified(d int) said {
	g.noQuant++
	defer func() { g.noQuant-- }()
	all := g.p(65)
	word, join := "forall", " ==> "
	if !all {
		word, join = "exists", " && "
	}
	name := g.pick("i", "j", "x", "n", "a", "q0", "k")
	for _, v := range g.names { // the variable may not hide a name the body uses: it would be another rule
		if v == name {
			name = g.next("j")
		}
	}
	for _, b := range g.bound {
		if b.rule == name {
			name = g.next("j")
		}
	}
	v := g.next("each") + "_"
	var guard, trigger string
	var each []string // what the variable may be, and when
	if g.p(60) {
		s := g.place("s", "")
		g.bound = append(g.bound, bound{name, v, "int", "s"})
		trigger = g.pick("{"+s.rule+"["+name+"]}", "{view("+s.rule+")["+name+"]}")
		if g.old || !all {
			trigger = "{view(" + s.rule + ")[" + name + "]}"
		}
		guard = g.pick("0 <= "+name+" && "+name+" < len("+s.rule+")", name+" >= 0 && len("+s.rule+") > "+name)
		name += " int"
		for i := range 3 {
			each = append(each, fmt.Sprintf("%d < len(%s)", i, s.code), fmt.Sprint(i))
		}
	} else {
		m := g.place("m", "")
		g.bound = append(g.bound, bound{name, v, "string", "m"})
		trigger, guard = "{has("+m.rule+", "+name+")}", "has("+m.rule+", "+name+")"
		name += " string"
		for _, k := range ruleKeys {
			each = append(each, "hasKey("+m.code+", "+k+")", k)
		}
	}
	body := g.bool(d - 1)
	g.bound = g.bound[:len(g.bound)-1]
	l, and := 1, " && "
	if !all {
		l, and = 4, " || "
	}
	var terms []string
	for i := 0; i < len(each); i += 2 {
		at := strings.ReplaceAll(body.code, v, each[i+1])
		if all {
			terms = append(terms, "(!("+each[i]+") || "+at+")")
		} else {
			terms = append(terms, "("+each[i]+" && "+at+")")
		}
	}
	return said{word + " " + name + " :: " + trigger + " " + guard + join + body.in(l), "(" + strings.Join(terms, and) + ")", 0}
}

// ruleKeys are all the keys a map of these programs gets.
var ruleKeys = []string{`""`, `"a"`, `"b"`, `"ab"`, `"==>"`, `"c"`}

// ruleNames are names the arguments may have; some are also names of fields.
var ruleNames = map[string][]string{
	"a": {"a", "n", "x"}, "b": {"b", "y", "lo"}, "c": {"c", "ok", "found"}, "s": {"s", "xs", "in"}, "t": {"t", "name", "s2"},
	"u": {"u", "v"}, "m": {"m", "seen"}, "p": {"p", "this", "acct"}, "q": {"q", "next"}, "e": {"e", "err"}, "ar": {"ar", "pair"},
}

var ruleVars = []string{"a", "b", "c", "s", "t", "u", "m", "p", "q", "e", "ar"}

var ruleChanges = []string{
	"$p.n++", "$p.n = $a", "$p.s += \"b\"", "$p.ok = !$p.ok", "$p.x--", "$s[0]++", "$s[1] = $b", "$m[\"a\"] = $a", "$m[$t]++",
	"delete($m, \"a\")", "$s[0], $s[1] = $s[1], $s[0]", "$ar[0] = 9",
}

func (g *ruler) fill(s string) string {
	for _, v := range ruleVars {
		s = strings.ReplaceAll(s, "$"+v+".", g.names[v]+".")
		s = strings.ReplaceAll(s, "$"+v+"[", g.names[v]+"[")
		s = strings.ReplaceAll(s, "$"+v+",", g.names[v]+",")
		s = strings.ReplaceAll(s, "$"+v+"]", g.names[v]+"]")
		if strings.HasSuffix(s, "$"+v) {
			s = strings.TrimSuffix(s, "$"+v) + g.names[v]
		}
	}
	return s
}

// notes are what may stand behind a rule's line, and is no part of it.
var notes = []string{"why", "&& false", "==> (", "result == 5", "\"", "// again", "ensures false", "`", "forall j int :: {"}

// clause writes a rule over one or more lines, some with a note behind them.
func (g *ruler) clause(text string) string {
	var b strings.Builder
	b.WriteString("// @ ")
	breaks, noted := g.p(30), g.p(12)
	quote := rune(0)
	for i, c := range text {
		switch {
		case quote != 0:
			if c == quote && (quote == '`' || !escaped(text[:i])) {
				quote = 0
			}
		case c == '"' || c == '`' || c == '\'':
			quote = c
		case c == ' ' && i > 10 && breaks && g.p(25):
			if noted && g.p(40) {
				b.WriteString(" // " + g.pick(notes...))
			}
			b.WriteString("\n// @ " + g.pick("", " ", "    ", "\t"))
			continue
		}
		b.WriteRune(c)
	}
	if noted {
		b.WriteString(g.pick(" ", "   ", "\t") + "// " + g.pick(notes...))
	}
	return b.String() + "\n"
}

// escaped: text ends with an odd number of backslashes.
func escaped(text string) bool {
	return (len(text)-len(strings.TrimRight(text, "\\")))%2 == 1
}

// oddNames are words the tool writes itself, or that mean something in a rule
// or in the prover's language, and that Gno takes as a name.
var oddNames = []string{
	"q1", "pgg1", "top1", "fval", "rlm", "pctx", "gnoQuo", "slice_len", "in", "exists", "forall", "method", "field", "domain", "function", "predicate",
	"returns", "requires", "ensures", "invariant", "assert", "assume", "inhale", "fold", "unfolding", "perm", "write", "wildcard", "none", "null", "Ref", "Int",
	"Seq", "Set", "union", "subset", "unique", "axiom", "let", "while", "held", "object", "total", "res", "raw", "use", "is", "nopanic", "_x", "a_old",
	"old_a", "lhs", "forallx", "oldx", "x0", "n_0", "res1", "tmp2", "result1", "result2", "resulting", "lenx", "has_it", "view1",
}

func indent(s string) string {
	return strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n\t") + "\n"
}

func (g *ruler) args() string {
	n := g.names
	return fmt.Sprintf("%s, %s int, %s bool, %s []int, %s, %s string, %s map[string]int, %s, %s *T, %s error, %s [3]int",
		n["a"], n["b"], n["c"], n["s"], n["t"], n["u"], n["m"], n["p"], n["q"], n["e"], n["ar"])
}

func ruleProgram(seed int64, id int) string {
	g := &ruler{r: rand.New(rand.NewSource(seed*1_000_003 + int64(id))), names: map[string]string{}}
	g.useOld = g.p(60)
	for _, v := range ruleVars {
		g.names[v] = ruleNames[v][g.r.Intn(len(ruleNames[v]))]
	}
	for range g.r.Intn(3) {
		if w := g.pick(oddNames...); !slices.Contains(slices.Collect(maps.Values(g.names)), w) {
			g.names[g.pick(ruleVars...)] = w
		}
	}
	where := g.r.Intn(6) // a rule stands in front of its function, or: 1 a statement, 2 a function it calls, 3 a loop
	g.useOld = g.useOld && where != 2
	x := g.bool(1 + g.r.Intn(3))
	var b strings.Builder
	n := g.names
	held := len(b.String())
	fmt.Fprintf(&b, "\n// @ requires ownsAll(%s) && len(%s) >= 2 && len(%s) <= cap(%s)\n", n["s"], n["s"], n["s"], n["s"])
	fmt.Fprintf(&b, "// @ requires %s != nil && owns(%s) && len(%s) >= 2\n", n["m"], n["m"], n["t"])
	fmt.Fprintf(&b, "// @ requires %s != nil && owns(%s.n, %s.s, %s.ok, %s.x)\n", n["p"], n["p"], n["p"], n["p"], n["p"])
	fmt.Fprintf(&b, "// @ ensures ownsAll(%s) && len(%s) >= 2 && owns(%s) && owns(%s.n, %s.s, %s.ok, %s.x)\n", n["s"], n["s"], n["m"], n["p"], n["p"], n["p"], n["p"])
	tickets := b.String()[held:]
	num, txt := g.int(2), g.str(2)
	results, one, two, three := "bool", "result", "", ""
	switch g.r.Intn(4) {
	case 0:
		results, two, three = "(bool, int, string)", "result2", "result3"
	case 1:
		results, one, two, three = "(yes bool, num int, txt string)", g.pick("yes", "result"), g.pick("num", "result2"), g.pick("txt", "result3")
	case 2:
		results, two, three = "(_ bool, _ int, _ string)", "result2", "result3"
	}
	inside := where > 0 && where < 4
	if inside {
		results, two, three = "bool", "", ""
	}
	switch place := g.r.Intn(4); {
	case inside:
	case place == 0 && x.level > 0: // the rule stands bare after an arrow, and in brackets before one
		b.WriteString(g.clause("ensures " + one + " ==> " + x.in(1)))
		b.WriteString(g.clause("ensures " + x.in(2) + " ==> " + one))
	case place == 1:
		b.WriteString(g.clause("ensures " + one + " ==> " + x.rule))
		b.WriteString(g.clause("ensures !" + one + " ==> !" + x.in(7)))
	default:
		b.WriteString(g.clause("ensures " + one + " == " + x.in(5)))
	}
	if two != "" {
		b.WriteString(g.clause("ensures " + two + " == " + num.in(5)))
		b.WriteString(g.clause("ensures " + txt.in(5) + " == " + three))
	}
	fmt.Fprintf(&b, "func r%d(%s) %s {\n", id, g.args(), results)
	body := x.code
	if two != "" {
		body += ", " + num.code + ", " + txt.code
	}
	if g.useOld {
		fmt.Fprintf(&b, "\twas_s := append([]int{}, %s...)\n\twas_m := map[string]int{}\n\tfor k0, v0 := range %s {\n\t\twas_m[k0] = v0\n\t}\n", n["s"], n["m"])
		fmt.Fprintf(&b, "\twas_p := T{n: %s.n, s: %s.s, ok: %s.ok, x: %s.x}\n", n["p"], n["p"], n["p"], n["p"])
		for _, v := range []string{"a", "b", "c", "t", "u", "e", "ar"} {
			fmt.Fprintf(&b, "\twas_%s := %s\n\t_ = was_%s\n", v, n[v], v)
		}
		b.WriteString("\t_, _, _ = was_p, was_s, was_m\n")
		for range 1 + g.r.Intn(3) {
			c := g.fill(ruleChanges[g.r.Intn(len(ruleChanges)-1)])
			b.WriteString("\t" + c + "\n")
		}
	}
	rule := "== " + x.in(5)
	if g.p(30) {
		rule = "==> " + x.rule
	}
	switch {
	case !inside:
		fmt.Fprintf(&b, "\treturn %s\n}\n", body)
	case where == 1:
		fmt.Fprintf(&b, "\tvar flag bool = %s\n\t%s\treturn flag\n}\n", body, indent(g.clause("assert flag "+rule)))
	case where == 2:
		var names []string
		for _, v := range ruleVars {
			names = append(names, n[v])
		}
		fmt.Fprintf(&b, "\tvar flag bool = %s\n\th%d(flag, %s)\n\treturn flag\n}\n", body, id, strings.Join(names, ", "))
		fmt.Fprintf(&b, "%s%sfunc h%d(flag bool, %s) {}\n", tickets, g.clause("requires flag "+rule), id, g.args())
	case where == 3:
		own := strings.Split(strings.TrimSpace(tickets), "\n")
		fmt.Fprintf(&b, "\tvar flag bool = %s\n\tturns := 0\n\t%s\n\t%s\tfor turns < 2 {\n\t\tturns++\n\t}\n\treturn flag\n}\n",
			body, strings.Replace(own[len(own)-1], "ensures", "invariant", 1), indent(g.clause("invariant flag "+rule)))
	}
	fmt.Fprintf(&b, "\nfunc P%d() (int, string, bool) {\n\tzz := 0\n", id)
	val := func() string { return fmt.Sprint(g.r.Intn(5) - 1) }
	word := func(min int) string { return g.pick([]string{`""`, `"b"`, `"ab"`, `"==>"`}[min:]...) }
	call, after := fmt.Sprintf("\tif r%d", id), ""
	if two != "" {
		call, after = fmt.Sprintf("\tif yes, num, txt := r%d", id), "; yes || num == len(txt)"
	}
	for range 24 {
		q := g.pick("nil", "&T{n: "+val()+"}")
		e := g.pick("nil", "errors.New(\"a\")")
		fmt.Fprintf(&b, call+"(%s, %s, %s, []int{%s, %s, %s}[:%s], %s, %s, map[string]int{%s: %s, \"c\": %s}, &T{%s, %s, %s, %s}, %s, %s, [3]int{%s, %s, %s})"+after+" {\n\t\tzz = zz%%1000*2 + 1\n\t}\n",
			val(), val(), g.pick("true", "false"), val(), val(), val(), g.pick("2", "3"), word(2), word(0), word(0), val(), val(), val(), word(0), g.pick("true", "false"), val(), q, e, val(), val(), val())
	}
	b.WriteString("\treturn zz, \"\", false\n}\n")
	b.WriteString("\ntype T struct {\n\tn  int\n\ts  string\n\tok bool\n\tx  int\n}\n")
	b.WriteString("\nfunc hasKey(m map[string]int, k string) bool {\n\t_, ok := m[k]\n\treturn ok\n}\n")
	b.WriteString("\n// @ ensures result == ite(c, a, b)\nfunc iteInt(c bool, a, b int) int {\n\tif c {\n\t\treturn a\n\t}\n\treturn b\n}\n")
	b.WriteString("\n// @ ensures result == ite(c, a, b)\nfunc iteStr(c bool, a, b string) string {\n\tif c {\n\t\treturn a\n\t}\n\treturn b\n}\n")
	return b.String()
}
