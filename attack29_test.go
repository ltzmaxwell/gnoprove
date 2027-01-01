package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestShiftsTheVMWidens: where the VM gives a shifted constant another type
// than Go does. The answers come from 773 programs run by both.
func TestShiftsTheVMWidens(t *testing.T) {
	setGnoRoot(t)
	const both, none, amount = "takes two shifted constants together as an int", "where no type is given", "shifting by"
	const pre = "type N int8\n\nfunc f(a uint8) uint8 { return a }\n\nfunc F(j uint8) int {\n\t"
	for _, c := range []round19{
		{"two in a conversion", "return int(uint8((1<<j + 1<<j) / 2))", both, ""},
		{"two handed on", "return int(f(1<<j ^ 1<<j>>1))", both, ""},
		{"two in a named type", "x := N(1<<j + 1<<j)\n\treturn int(x)", both, ""},
		{"two as an int", "return (1<<j + 1<<j) / 2", "", ""},
		{"two converted one by one", "return int((uint8(1)<<j + uint8(1)<<j) / 2)", "", ""},
		{"one and a constant", "return int(uint8(1<<j | 1))", "", ""},
		{"no type", "x := 1<<j | 1\n\treturn x", none, ""},
		{"no type in a var", "var x = 2 * (1 << j)\n\treturn x", none, ""},
		{"no type, dropped", "_ = 1<<j - 1\n\treturn 1", none, ""},
		{"no type in an interface", "println(any(1<<j | 1))\n\treturn 1", none, ""},
		{"a type", "var x int = 1<<j | 1\n\treturn x", "", ""},
		{"a shift alone", "x := 1 << j\n\treturn x", "", ""},
		{"beside an int", "x := 1<<j | int(j)\n\treturn x", "", ""},
		{"as the amount", "x := 3\n\treturn x << ('a' << j)", amount, ""},
		{"as the amount of <<=", "x := 3\n\tx <<= 1 << j\n\treturn x", amount, ""},
	} {
		c.src = pre + c.src + "\n}"
		c.run(t)
	}
}

// TestHiddenFieldsInRules: a rule may not read what the package of a type keeps
// hidden, for no promise of its functions says what they do to it.
func TestHiddenFieldsInRules(t *testing.T) {
	setGnoRoot(t)
	const hidden = "is a hidden field of strings.Builder"
	for _, c := range []round19{
		{"a promise", "import \"strings\"\n\n// @ ensures result != nil && owns(result.buf) && len(result.buf) == 0\nfunc F() *strings.Builder {\n\tb := &strings.Builder{}\n\tb.WriteString(\"ab\")\n\treturn b\n}", hidden, ""},
		{"a step", "import \"strings\"\n\nfunc F() {\n\tb := &strings.Builder{}\n\tb.WriteString(\"ab\")\n\t// @ assert len(b.buf) == 0\n}", hidden, ""},
		{"our own type", "type B struct{ buf []byte }\n\n// @ ensures result != nil && owns(result.buf) && len(result.buf) == 0\nfunc F() *B { return &B{} }", "", ""},
	} {
		c.run(t)
	}
}

// TestRangeAsksTheVM: a package the VM does not load is outside, and says why.
func TestRangeAsksTheVM(t *testing.T) {
	setGnoRoot(t)
	const mod = "module = \"gno.land/r/demo/load\"\ngno = \"0.9\"\n"
	for _, c := range []struct {
		name, mod, src, want string
		more                 []string // other files of the folder
	}{
		{"loads", mod, "var n int\n\nfunc init() { n = 3 }\n\nfunc F() int { return n }", "", nil},
		{"a start that stops", mod, "var l []int\n\nfunc init() { l[3] = 1 }\n\nfunc F() int { return 1 }", "out of bounds", nil},
		{"a start that stops, no module file", "", "var l []int\n\nfunc init() { l[3] = 1 }\n\nfunc F() int { return 1 }", "out of bounds", nil},
		{"a built-in's name", mod, "func F(len int) int { return len }", "len", nil},
		{"a name twice", mod, "func F() int { return 1 }", "redeclar", []string{"package load\n\nfunc F() int { return 2 }\n"}},
		{"a name twice, no module file", "", "func F() int { return 1 }", "", []string{"package load\n\nfunc F() int { return 2 }\n"}},
		{"a rule elsewhere", mod, "var n = 1\n\nfunc F() int { return n }", "b.gno:3", []string{"package load\n\n// @ invariant n == 1\n\nfunc G() int { return n }\n"}},
		{"a loop's rule elsewhere", mod, "var n = 1\n\nfunc F() int { return n }", "", []string{"package load\n\nfunc G() int {\n\t// @ invariant 0 <= i && i <= 3\n\tfor i := 0; i < 3; i++ {\n\t}\n\treturn n\n}\n"}},
	} {
		dir := t.TempDir()
		put := func(name, body string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put("a.gno", "package load\n\n"+c.src+"\n")
		if c.mod != "" {
			put("gnomod.toml", c.mod)
		}
		for i, body := range c.more {
			put(string(rune('b'+i))+".gno", body)
		}
		got := strings.Join(rangeOf(t, filepath.Join(dir, "a.gno")), "; ")
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: outside because of %q, want %q", c.name, got, c.want)
		}
	}
}

// TestStartValueRunsAsItsPackage: the VM runs a method on a library's start
// value, and a function such a value holds, as the library: it stops where that
// writes what the caller made, and where the caller writes what it made. Each
// answer is the VM's (28 forms).
func TestStartValueRunsAsItsPackage(t *testing.T) {
	setGnoRoot(t)
	const head = `type T struct {
	n int
	l []int
}
type V struct{ k int }
type B struct{ *T }
type I interface{ put(p *T) }
type J interface{ vput(p *T) }
type Fn func(p *T)

var (
	def     = &T{}
	val     V
	iv  I   = def
	jv  J   = V{}
	pv      = &V{}
	bv      = B{def}
	fv      = def.put
	lit     = func(p *T) { p.n = 5 }
	nfn Fn  = func(p *T) { p.n = 5 }
	box     = struct{ i I }{def}
	reg     = map[string]*T{"a": def}
)

func (t *T) put(p *T)  { p.n = 5 }
func (v V) vput(p *T)  { p.n = 5 }
func (f Fn) call(p *T) { f(p) }
func (t *T) deep(p *T) { help(p) }
func help(p *T)        { p.n = 5 }
func (t *T) names() []string {
	out := make([]string, 2)
	out[0] = "a"
	m := map[string]int{}
	m["a"] = 1
	x := &T{}
	x.n++
	return out
}
func (t *T) fresh() *T                 { return &T{} }
func (t *T) each(f func(p *T))         { f(&T{}) }
func (t *T) walk(f func(k string, n int)) { f("a", t.n) }
func (t *T) get(p *T) int              { return p.n }
func (t *T) maker() func(p *T)         { return func(p *T) { p.n = 5 } }
func make1() *T                        { return def.fresh() }

`
	for _, c := range []struct {
		body          string
		refused, over bool // over: refused although the VM runs it
	}{
		{"def.put(p)", true, false},
		{"val.vput(p)", false, false},
		{"iv.put(p)", true, false},
		{"jv.vput(p)", false, false},
		{"pv.vput(p)", false, false},
		{"bv.put(p)", true, false},
		{"fv(p)", true, false},
		{"lit(p)", true, false},
		{"nfn.call(p)", true, false},
		{"nfn(p)", true, false},
		{"(*T).put(def, p)", false, false},
		{"f := (*T).put; f(def, p)", false, false},
		{"box.i.put(p)", true, false},
		{"b := B{def}; b.put(p)", true, false},
		{"b := &B{def}; b.put(p)", true, false},
		{"f := def.put; f(p)", true, false},
		{"q := *def; q.put(p)", false, false},
		{"reg[\"a\"].put(p)", true, false},
		{"def.deep(p)", true, false},
		{"def.maker()(p)", true, false},
		{"defer def.put(p)", true, false},
		{"_ = len(def.names())", false, false},
		{"def.names()[0] = \"b\"", true, false},
		{"l := def.names(); l = append(l[:1], \"z\")", true, false},
		{"q := def.fresh(); q.n = 5", true, false},
		{"q := make1(); q.n = 5", true, false},
		{"q := make1(); _ = q.n", false, false},
		{"def.each(func(q *T) { q.n = 5 })", true, false},
		{"def.each(func(q *T) { p.n = q.n })", false, true}, // lit and def.put have this form too
		{"n := 0; def.walk(func(k string, v int) { n += v }); p.n = n", false, false},
		{"_ = def.get(p)", false, false},
		{"p.put(p)", false, false},
	} {
		if got := stopsAfterStart(t, "gno.land/p/demo/as", head+"func F(p *T) { "+c.body+" }\n"); got != (c.refused || c.over) {
			t.Errorf("%s: refused %v", c.body, got)
		}
	}
}
