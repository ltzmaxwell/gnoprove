package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The layer's one duty: what it writes does what the source did. Random
// programs whose calls log themselves and change what others read run on the
// VM as written and as rewritten; every log must agree.

const plainWorld = `package px

import "strconv"

type S struct{ X, Y int }

type B struct {
	N int
	P *B
	L []int
	M map[int]int
	A [2]int
	S S
	I any
	F func(int) int
	E
	*D
	K
}

type E struct{ Q int }

type D struct {
	Z int
	H
}

type H struct{ Y int }

type K interface{ Ki(n int) int }

var (
	w, v *B
	g    int
	l    string
	tick int
)

func (s S) Sum() int         { l += "s"; mut(1); return s.X*3 + s.Y }
func (s S) Plus(n int) int   { l += "p"; mut(1); return s.X*3 + n }
func (s *S) Add(n int) int   { l += "a"; s.X += n; mut(1); return s.X }
func (b *B) Get(n int) int   { l += "g"; mut(1); return b.N + n }
func (b *B) Next(n int) *B   { l += "x"; mut(n); return b.P }
func (b B) Val(n int) int    { l += "v"; mut(1); return b.N*2 + n }
func (e E) Ev(n int) int     { l += "e"; mut(1); return e.Q*3 + n }
func (d *D) Dp(n int) int    { l += "d"; d.Z += n; mut(1); return d.Z }
func (d D) Dv(n int) int     { l += "D"; mut(1); return d.Z*3 + n }
func (x H) Hv(n int) int     { l += "H"; mut(1); return x.Y*3 + n }
func (x *H) Hp(n int) int    { l += "P"; x.Y += n; mut(1); return x.Y }
type J struct{ U int }

func (e *J) Ki(n int) int    { l += "k"; mut(1); e.U++; return e.U*5 + n }
func (s S) Ki(n int) int     { l += "K"; mut(1); return s.X*5 + n }
func (e *E) Up(n int) int    { l += "u"; e.Q += n; mut(1); return e.Q }

func mut(k int) int {
	tick++
	switch (tick + k&7) % 11 {
	case 0:
		w.N += 5
	case 1:
		w, v = v, w
	case 2:
		w.L = append([]int{tick}, w.L...)
	case 3:
		w.L[0] += 7
	case 4:
		w.M[k&1] += 3
	case 5:
		w.A[1] += 2
	case 6:
		w.S.X += 4
		w.F, v.F = v.F, w.F
		w.I = tick
	case 7:
		g += 11
	case 8:
		w.P, w.Q = &B{D: v.D, K: w.S, N: tick, P: v, F: w.F, L: []int{tick, 1}, M: map[int]int{}}, tick
	case 9:
		w.D, v.D = v.D, w.D
		w.K, v.K = v.K, w.K
	case 10:
		w.Z += 3
		w.Y += 5
		w.K = &J{tick}
	}
	l += "m" + strconv.Itoa(k&7)
	return tick + k&15
}
func pb(k int) *B          { mut(k); if k&1 == 0 { return w }; return v }
func ls(k int) []int       { mut(k); return w.L }
func mp(k int) map[int]int { mut(k); return w.M }
func st(k int) S           { mut(k); return w.S }
func ar(k int) [2]int      { mut(k); return w.A }
func tr(k int) bool        { return mut(k)&1 == 0 }
func an(k int) any         { mut(k); return w.I }
func sa(k int) any         { mut(k); return w.S }
func av(x any, k int) int {
	n := 1
	switch y := x.(type) {
	case int:
		n = y
	case S:
		n = y.X*3 + y.Y
	case [2]int:
		n = y[1]
	}
	l += "A" + strconv.Itoa(n&63)
	return n + k
}
func two(a, b int) int     { l += "t" + strconv.Itoa(a&63) + "," + strconv.Itoa(b&63); return a*3 + b }
func thr(a *B, b int, c []int) int {
	l += "h" + strconv.Itoa(b&63)
	return a.N + b*5 + len(c)
}
func ss(s S, k int, a [2]int) int { l += "S" + strconv.Itoa((s.X+k+a[1])&63); return s.X + k*3 + a[1] }
func vr(k int, xs ...int) int     { n := k; for _, x := range xs { n = n*3 + x }; l += "r" + strconv.Itoa(n&63); return n }
func bb(b bool, k int) int        { if b { return k }; return -k }
func pair(k int) (int, int)       { return mut(k), g }

func reset() {
	g, l, tick = 1, "", 0
	v = &B{D: &D{3, H{5}}, K: S{7, 8}, N: 2, L: []int{3, 4}, M: map[int]int{0: 5, 1: 6}, A: [2]int{7, 8}, S: S{9, 10}, I: 1, F: func(n int) int { l += "f"; mut(1); return n + 1 }}
	w = &B{D: &D{13, H{15}}, K: &J{17}, N: 12, P: v, L: []int{13, 14}, M: map[int]int{0: 15, 1: 16}, A: [2]int{17, 18}, S: S{19, 20}, I: 2, F: func(n int) int { l += "F"; mut(2); return n + 2 }}
	v.P = w
}
func dump(b *B) string {
	s := strconv.Itoa(b.N) + " " + strconv.Itoa(b.Q) + " " + strconv.Itoa(b.S.X) + " " + strconv.Itoa(b.A[0]) + " " + strconv.Itoa(b.A[1]) + " " + strconv.Itoa(b.M[0]) + " " + strconv.Itoa(b.M[1])
	if b.D != nil { s += " " + strconv.Itoa(b.Z) + " " + strconv.Itoa(b.Y) }
	for _, x := range b.L { s += "," + strconv.Itoa(x) }
	return s
}
func run(name string, f func() int) {
	reset()
	defer func() {
		if r := recover(); r != nil { l += " STOP" }
		println("RUN", name, l, g, dump(w), dump(v))
	}()
	r := f()
	l += " =" + strconv.Itoa(r)
}
`

type plainGen struct{ r *rand.Rand }

func (p *plainGen) of(forms ...string) string { return forms[p.r.Intn(len(forms))] }

// expr writes a value of kind k: every capital word of a form is a value too.
func (p *plainGen) expr(k string, d int) string {
	leaf := map[string][]string{
		"INT": {"n", "h", "g", "w.N", "w.S.X", "3", "w.L[0]", "w.M[1]", "w.A[1]", "s.X", "t.Y", "w.Q", "mut(1)", "mut(4)", "arr[1]", "len(w.L)"},
		"BOX": {"w", "v", "b", "w.P", "pb(2)", "pb(3)"},
		"LST": {"w.L", "xs", "ls(5)", "v.L"},
		"MAP": {"w.M", "mp(6)", "m"},
		"STR": {"w.S", "s", "t", "st(7)", "S{1, 2}"},
		"ARR": {"w.A", "arr", "ar(8)"},
		"YES": {"g > 5", "ok", "tr(1)", "w.N > w.Q", "w.P == nil"},
		"ANY": {"w.I", "an(9)", "any(g)", "sa(2)", "any(w.S)"},
	}
	deep := map[string][]string{
		"INT": {"w.F(INT)", "w.F(INT)", "BOX.F(INT)", "BOX.N", "BOX.S.X", "BOX.Q", "LST[IDX]", "MAP[IDX]", "ARR[IDX]", "w.A[IDX]", "BOX.A[IDX]", "STR.X", "mut(INT)", "mut(INT)",
			"two(INT, INT)", "two(INT, INT)", "thr(BOX, INT, LST)", "ss(STR, INT, ARR)", "vr(INT, INT, INT)", "vr(INT, LST...)", "bb(YES, INT)",
			"bb(YES, INT)", "(INT + INT)", "INT - INT", "INT / (INT | 1)", "INT / INT", "-INT", "len(LST)", "BOX.Get(INT)", "BOX.Val(INT)", "BOX.S.Add(INT)", "w.S.Add(INT)",
			"s.Add(INT)", "STR.Sum()", "STR.Plus(INT)", "BOX.S.Plus(INT)", "(*BOX).Val(INT)", "len(strconv.Itoa(INT))", "BOX.S.Sum()", "BOX.Up(INT)", "BOX.Ev(INT)", "BOX.Dp(INT)", "BOX.Dv(INT)", "BOX.Hv(INT)", "BOX.Hp(INT)", "BOX.Ki(INT)", "BOX.K.Ki(INT)", "(*BOX).Ev(INT)", "(*BOX).Dv(INT)", "int(int8(INT))", "ANY.(int)", "ANY.(S).X", "av(ANY, INT)", "av(ANY, INT)", "S{INT, INT}.X", "[]int{INT, INT}[IDX]", "[][]int{{INT, INT}, {INT, INT}}[IDX][IDX]", "[]S{{INT, INT}, STR}[IDX].Y", "map[int]S{INT: {INT, INT}, 77: {INT, INT}}[77].X",
			"func() int { x := two(INT, INT); return x }()", "two(pair(INT))", "copy(LST, LST)", "*(&w.N)", "two(\nINT,\nINT,\n)"},
		"IDX": {"INT & 1", "INT & 1", "0", "1", "n & 1"},
		"BOX": {"BOX.P", "pb(INT)", "BOX.Next(INT)", "&B{D: w.D, K: v.K, N: INT, P: BOX, L: LST, M: MAP, F: w.F}", "&B{\nF: w.F, N: INT,\nP: BOX,\n}"},
		"LST": {"BOX.L", "ls(INT)", "LST[IDX:]", "LST[:IDX]", "[]int{INT, INT}", "append(LST, INT)", "append(LST, INT, INT)", "BOX.A[IDX:]"},
		"MAP": {"BOX.M", "mp(INT)", "map[int]int{INT: INT, 77: INT}"},
		"STR": {"BOX.S", "st(INT)", "S{INT, INT}", "S{Y: INT, X: INT}", "*(&w.S)"},
		"ARR": {"BOX.A", "ar(INT)", "[2]int{INT, INT}"},
		"YES": {"(YES && YES)", "(YES && YES)", "(YES || YES)", "!YES", "INT < INT", "INT == INT", "BOX == BOX", "tr(INT)", "ANY == ANY"},
		"ANY": {"BOX.I", "an(INT)", "any(INT)", "sa(INT)", "sa(INT)", "any(STR)", "any(ARR)"},
	}
	forms := deep[k]
	if k != "IDX" && (d <= 0 || p.r.Intn(4) == 0) {
		forms = leaf[k]
	}
	return p.fill(p.of(forms...), d-1)
}

var plainHole = regexp.MustCompile(`\b(INT|IDX|BOX|LST|MAP|STR|ARR|YES|ANY)\b`)

func (p *plainGen) fill(form string, d int) string {
	return plainHole.ReplaceAllStringFunc(form, func(k string) string { return p.expr(k, d) })
}

func (p *plainGen) stmt(d int) string {
	return p.fill(p.of("n = INT", "n += INT", "g = INT", "g += INT", "BOX.N = INT", "BOX.N += INT", "BOX.S.X = INT", "LST[IDX] = INT", "LST[IDX] -= INT",
		"MAP[IDX] = INT", "MAP[IDX] += INT", "BOX.A[IDX] = INT", "w.S = STR", "s = STR", "arr = ARR", "BOX.L = LST", "w.P = BOX", "b = BOX", "BOX.I = ANY",
		"n, g = INT, INT", "BOX.N, LST[IDX] = INT, INT", "LST[IDX], MAP[IDX] = MAP[IDX], LST[IDX]", "n, g = pair(INT)", "BOX.N, g = pair(INT)",
		"xs = LST", "LST[IDX]++", "BOX.N--", "h = INT", "two(INT, INT)", "BOX.S.Add(INT)", "defer two(INT, INT)", "defer BOX.Get(INT)",
		"if YES { n = INT }", "if YES { n = INT } else if YES { g = INT }", "if q := INT; YES { n = q }", "switch INT & 3 { case 1: n = INT; case INT & 3: g = INT; default: h = INT }",
		"for i := INT & 1; i < 2; i++ { n = INT }", "for _, x := range LST { n = two(x, INT) }", "var q, z int = INT, INT; n = q - z", "switch x := ANY.(type) { case int: n = x + INT }",
		"func() { n = two(n, INT) }()", "delete(MAP, INT)", "ok = YES", "_ = YES", "if YES && YES || YES { h = INT }"), d)
}

func (p *plainGen) program(name string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s() (r int) {\n\tn, h, ok, b, m := 2, 3, true, w, map[int]int{0: 1, 1: 2}\n\ts, t, arr, xs := S{4, 5}, S{6, 7}, [2]int{8, 9}, []int{10, 11}\n", name)
	b.WriteString("\tup := func() { h += 9 }\n\tup()\n\t_, _, _, _, _, _, _, _, _ = n, h, ok, b, m, s, t, arr, xs\n")
	for range 1 + p.r.Intn(3) {
		b.WriteString("\t" + p.stmt(3) + "\n")
	}
	fmt.Fprintf(&b, "\treturn %s\n}\n", p.fill(p.of("INT", "two(n, h)", "two(INT, INT)"), 2))
	return b.String()
}

var plainImports = importer.Default()

// goErr is what the Go type checker says of src.
func goErr(src string) error {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "px.go", src, 0)
	if err == nil {
		_, err = (&types.Config{Importer: plainImports}).Check("px", fs, []*ast.File{f}, nil)
	}
	return err
}

func plainOf(t *testing.T, dir, src string) (string, map[int]string) {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "px.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	ti := checkTypes(path, []byte(src))
	out, p := plainGno([]byte(src), ti)
	if now := checkTypes(path, out); now.goInfo == nil || now.goErrs > ti.goErrs {
		t.Fatalf("the rewritten text has more errors: %d, was %d", now.goErrs, ti.goErrs)
	}
	if again, _ := plainGno(out, checkTypes(path, out)); string(again) != string(out) {
		a, b := strings.Split(string(out), "\n"), strings.Split(string(again), "\n")
		for i := range a {
			if a[i] != b[i] {
				t.Errorf("not plain yet: %s\n%s", a[i], b[i])
				break
			}
		}
	}
	return string(out), p.left
}

func TestPlainRunsTheSame(t *testing.T) {
	bin := os.Getenv("GNOBIN")
	if bin == "" {
		t.Skip("GNOBIN: the VM to run on")
	}
	seed, n := int64(1), 300
	fmt.Sscan(os.Getenv("PLAIN_SEED"), &seed)
	fmt.Sscan(os.Getenv("PLAIN_N"), &n)
	g := &plainGen{rand.New(rand.NewSource(seed))}
	var src, calls strings.Builder
	src.WriteString(plainWorld)
	for i := range n {
		p := g.program(fmt.Sprintf("f%d", i))
		for goErr(plainWorld+p) != nil {
			p = g.program(fmt.Sprintf("f%d", i))
		}
		src.WriteString(p)
		fmt.Fprintf(&calls, "\trun(\"f%d\", f%d)\n", i, i)
	}
	root := t.TempDir()
	if d := os.Getenv("PLAIN_OUT"); d != "" {
		root = d
	}
	vm := func(name, src string) []string {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		for f, s := range map[string]string{"px.gno": src, "gnomod.toml": "module = \"gno.land/r/demo/px\"\n\ngno = \"0.9\"\n",
			"px_test.gno": "package px\n\nimport \"testing\"\n\nfunc TestAll(cur realm, t *testing.T) { all(cross(cur)) }\n\nfunc all(cur realm) {\n" + calls.String() + "}\n"} {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(bin, "test", "-v", ".")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		var runs []string
		for _, l := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(l, "RUN ") {
				runs = append(runs, l)
			}
		}
		if len(runs) != n {
			t.Fatalf("%s: %d of %d ran (%v)\n%.3000s", dir, len(runs), n, err, out)
		}
		return runs
	}
	was := src.String()
	now, left := plainOf(t, filepath.Join(root, "src"), was)
	if err := goErr(now); err != nil {
		t.Fatalf("the rewritten text is not Go: %v (%s)", err, root)
	}
	if strings.Count(was, "\n") != strings.Count(now, "\n") {
		t.Error("line numbers changed")
	}
	reasons := map[string]int{}
	for _, why := range left {
		reasons[why]++
	}
	a, b := vm("was", was), vm("now", now)
	stopped := 0
	for i := range a {
		if strings.Contains(a[i], "STOP") {
			stopped++
		}
		if a[i] != b[i] {
			t.Errorf("as written  %s\nas rewritten %s", a[i], b[i])
		}
	}
	t.Logf("%d programs, %d names made, %d stopped, left as written: %v", n, strings.Count(now, "pg")-strings.Count(was, "pg"), stopped, reasons)
}

// TestPlainText: what the layer writes, and what it leaves with a reason.
func TestPlainText(t *testing.T) {
	const head = `package p

type S struct{ X int }
type C struct {
	N int
	P *C
	S S
	F func(int) int
	*D
}
type D struct{ Z int }

func (d *D) Up(n int) int  { d.Z += n; return n }
func (d D) At(n int) int   { return d.Z + n }
func (s S) Val(n int) int { return s.X + n }
func (c *C) Put(n int) int { c.N = n; return n }
func two(a, b int) int { return a + b }
func lit(n int, s string) bool { return len(s) == n }
func pick(b bool) int { return 0 }

var (
	early = map[int]int{}
	late  map[int]int
	moved map[int]int
)

func init()  { late = map[int]int{} }
func Move()  { moved = nil }

func f(c *C, a [3]int, m map[int]int) (r int) {
	`
	for in, want := range map[string]string{
		"r = two(c.N, c.Put(1))":                                 "pg1 := c.N; r = two(pg1, c.Put(1))",
		"r = two(r, c.Put(1))":                                   "r = two(r, c.Put(1))",
		"m[c.N] += c.Put(1)":                                     "pg1 := c.N; m[pg1] += c.Put(1)",
		"r = early[c.Put(1)]":                                    "r = early[c.Put(1)]",
		"r = late[c.Put(1)]":                                     "r = late[c.Put(1)]", // only init writes it
		"r = moved[c.Put(1)]":                                    "pg1 := moved; r = pg1[c.Put(1)]",
		"a[c.Put(1)]++":                                          "pg1 := c.Put(1); a[pg1]++",
		"c.P.N = c.Put(1)":                                       "pg1 := c.P; pg1.N = c.Put(1)",
		"r = c.S.Val(c.Put(1))":                                  "pg1 := c.S; r = pg1.Val(c.Put(1))",
		"r = c.Up(c.Put(1))":                                     "pg1 := c.D; r = pg1.Up(c.Put(1))",
		"r = c.At(c.Put(1))":                                     "pg1 := *c.D; r = pg1.At(c.Put(1))",
		"if c.N > 0 && two(c.N, c.Put(1)) > 0 { }":               "pg2 := c.N > 0; if pg2 { pg1 := c.N; pg2 = two(pg1, c.Put(1)) > 0 }; if pg2 { }",
		"r = [][]int{{c.N}, {c.Put(1)}}[0][0]":                   "pg1 := c.N; pg2 := [][]int{{pg1}, {c.Put(1)}}; pg3 := pg2[0]; r = pg3[0]",
		"r = c.F(two(c.Put(2), c.Put(1)))":                       "a function value",
		"r = func(s S, n int) int { return s.X }(c.S, c.Put(1))": "only once the whole list is read",
		"if r > 0 { } else if two(c.N, c.Put(1)) > 0 { } else if two(c.N, 1) > 0 { }": "if r > 0 { } else { pg1 := c.N; if two(pg1, c.Put(1)) > 0 { } else if two(c.N, 1) > 0 { } }",
		"if c.N > 0 && lit(two(c.N, c.Put(1)), `x\ny`) { }":                           "several lines",
		"a[c.Put(1)] = []int{c.N}[0]":                                                 "pg1 := c.Put(1); a[pg1] = []int{c.N}[0]", // made before the index is read
		"a[c.Put(1)] = r":                                                             "a[c.Put(1)] = r",
		"r = c.F(pick(c.N > 0 && two(c.N, c.Put(2)) > 0))":                            "a function value",
		"r = two(len([]struct {\n\tS\n\tD\n}{{c.S, D{}}}), c.Put(1))":                 "pg1 := len([]struct {", /* the line ends stay: they part the fields */
		"switch { case c.N > 0 && c.Put(1) > 0: }":                                    "switch { case c.N > 0 && c.Put(1) > 0: }",
		"for r, a[0] = range a { }":                                                   "for r, a[0] = range a { }",
		"for _, r = range a { r++ }":                                                  "for _, pg1 := range a { r = pg1; r++ }",
		"L: for r = range m { break L }":                                              "L: for pg1 := range m { r = pg1; break L }",
		"for two(c.N, c.Put(1)) > 0 { }":                                              "a loop condition",
	} {
		out, left := plainOf(t, t.TempDir(), head+in+"\n\treturn\n}\n")
		got := strings.Split(strings.TrimPrefix(out, head), "\n")[0]
		for _, why := range left {
			got += " // " + why
		}
		if !strings.Contains(got, want) {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

// TestPlainKeepsLines: text of several lines keeps each part on its line.
func TestPlainKeepsLines(t *testing.T) {
	const src = `package p

var n string

func set(s string) string { n = s; return s }

func F() string {
	return "a" + n + ~
~ + set("b") + ~ // c

~ + n +
		set("d")
}
`
	in := strings.ReplaceAll(src, "~", "`")
	out, left := plainOf(t, t.TempDir(), in)
	if len(left) > 0 || strings.Count(out, "\n") != strings.Count(in, "\n") {
		t.Fatalf("%v\n%s", left, out)
	}
	was, now := strings.Split(in, "\n"), strings.Split(out, "\n")
	for i, l := range was {
		for _, w := range []string{`"a"`, `set("b")`, "// c", `set("d")`} {
			if strings.Contains(l, w) && !strings.Contains(now[i], w) {
				t.Errorf("line %d: %s\nnow %s", i+1, l, now[i])
			}
		}
	}
}

// TestPlainAppendInLiteral: a list grown inside a function literal keeps its
// tickets when the layer names it first.
func TestPlainAppendInLiteral(t *testing.T) {
	const src = `package p

type S struct{ N int }

var n int

func mk() int { n++; return n }
func each(cb func(k int) bool) { cb(1) }

func F() []int {
	var out []int
	each(func(k int) bool {
		out = append(out, mk())
		return false
	})
	return out
}
`
	got, _ := translateOneBlind(t, src)
	if !strings.Contains(got, "pg1 := ") || !regexp.MustCompile(`acc\(fval\.lit1_env_out\.ptr_Ref\.slice_arr\)`).MatchString(got) {
		t.Errorf("the literal lost the tickets of the list it grows:\n%s", got)
	}
}

// TestPlainLeftSideFirst: the left side of && is read before the right side's
// call, which may change it.
func TestPlainLeftSideFirst(t *testing.T) {
	vpr, tr := translateOneBlind(t, `package x

type C struct{ n int }

// @ requires owns(c.n)
// @ ensures owns(c.n) && c.n == n && result == n
func (c *C) put(n int) int { c.n = n; return n }

func F() bool {
	c := &C{n: 5}
	r := c.n > 0 && c.put(0) == 0
	return r
}
`)
	body := vpr[strings.Index(vpr, "method F("):]
	read, call := strings.Index(body, ":= (c.C_n > 0)"), strings.Index(body, ":= C_put(")
	if len(tr.errs) > 0 || read < 0 || call < read {
		t.Errorf("c.n is read at %d, put runs at %d, refusals %v\n%s", read, call, tr.errs, body)
	}
}
