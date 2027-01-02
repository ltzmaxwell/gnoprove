package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"strings"
)

// Starts are packages whose start takes some thought: first values that need
// one another or a call, init functions, and what a library's start value does
// for a caller. Each part stands in a file of its own in some layouts. A line
// `~ kind name` asks for a rule about a variable, always a true one: without it
// gnoprove keeps nothing of it. `=` says what P reads; # is 1 to 8, ## two digits.
var starts = []string{
	"~ int g h\nvar g = #\n\nvar h = g + 1\n= g*10 + h",
	"~ int g h\nvar h = g + 1\n\nvar g = #\n= g*10 + h",
	"~ int g h\nvar g = f()\n\nfunc f() int { return h }\n\nvar h = #\n= g*10 + h",
	"~ int g h c\nvar c int\n\nvar g, h = inc(), inc()\n\nfunc inc() int {\n\tc++\n\treturn c\n}\n= g*100 + h*10 + c",
	"~ int g h c\nvar g = inc()\n\nvar h = inc()\n\nvar c = #\n\nfunc inc() int {\n\tc++\n\treturn c\n}\n= g*100 + h*10 + c",
	"~ int g h\nvar g, h = two()\n\nfunc two() (int, int) { return #, ## }\n= g*100 + h",
	"~ int g h\nvar g, h = h0, #\n\nvar h0 = #\n= g*10 + h",
	"~ int g\nvar g int\n\nfunc init() { g = # }\n= g",
	"~ int g\nvar g = #\n\nfunc init() { g += 2 }\n\nfunc init() { g *= 3 }\n= g",
	"~ int g h\nvar g, h = #, #\n\nfunc init() { g, h = h, g+1 }\n\nfunc init() { h = g*2 + h }\n= g*100 + h",
	"~ int g\nvar g = #\n\nfunc init() { set(##) }\n\nfunc set(n int) { g = n }\n= g",
	"~ int g\nvar g = #\n\nvar _ = set(##)\n\nfunc set(n int) int {\n\tg = n\n\treturn n\n}\n= g",
	"~ int g\nvar _ = set(##)\n\nvar g = #\n\nfunc set(n int) int {\n\tg = n\n\treturn n\n}\n= g",
	"~ int g\nvar g int\n\nvar _ = set(##)\n\nfunc set(n int) int {\n\tg = n\n\treturn n\n}\n= g",
	"~ int g h\nvar h = set(##)\n\nvar g int\n\nfunc set(n int) int {\n\tg = n\n\treturn g + 1\n}\n= g*100 + h",
	"~ int g\n~ arr a\nvar a = [3]int{#, #, #}\n\nvar g = a[1]\n\nfunc init() { a[1] = ## }\n= g*100 + a[1]",
	"~ arr a b\nvar a = [3]int{#, #}\n\nvar b = a\n\nfunc init() { a[0] = ## }\n= a[0]*100 + b[0]*10 + b[2]",
	"~ int g\n~ list l\nvar l = []int{#, #}\n\nvar g = len(l)\n\nfunc init() { l = append(l, ##) }\n= g*100 + len(l)*10 + l[0]",
	"~ list l\nvar l = []int{#, #}\n\nfunc init() { l[0], l[1] = l[1], l[0] }\n= l[0]*10 + l[1]",
	"~ list l\nvar l = make([]int, 2)\n\nfunc init() { l[0] = # }\n= l[0]*10 + l[1]",
	"~ list l\nvar l = make([]int, 2, 5)\n\nfunc init() { l = append(l, #) }\n= len(l)*10 + cap(l)",
	"~ list l\nvar l []int\n\nfunc init() { l = append(l, #, #) }\n= l[0]*10 + l[1]",
	"~ list l\n~ int g h\nvar l = []int{g, h}\n\nvar g = #\n\nvar h = g + 1\n= l[0]*10 + l[1]",
	"~ list l\n~ int c\nvar l = []int{inc(), inc()}\n\nvar c int\n\nfunc inc() int {\n\tc++\n\treturn c\n}\n= l[0]*100 + l[1]*10 + c",
	"~ list l\nvar l = []int{2: #, 0: #}\n\nfunc init() { l = l[1:] }\n= len(l)*10 + l[1]",
	"~ int g\n~ map m\nvar m = map[string]int{\"a\": #}\n\nvar g = m[\"a\"]\n\nfunc init() {\n\tm[\"a\"] = ##\n\tm[\"b\"]++\n}\n= g*1000 + m[\"a\"]*10 + m[\"b\"]",
	"~ map m\nvar m = make(map[string]int)\n\nfunc init() {\n\tif m != nil {\n\t\tm[\"a\"] = #\n\t}\n}\n= len(m)*10 + m[\"a\"]",
	"~ ptr t\nvar t = &T{x: #}\n\nfunc init() { t.y = t.x + 1 }\n= t.x*10 + t.y",
	"~ ptr t\nvar t = &T{#, #}\n\nfunc init() { t = &T{x: t.y, y: t.x} }\n= t.x*10 + t.y",
	"~ ptr t\nvar t *T\n\nfunc init() {\n\tt = &T{y: #}\n\tt.x = t.y + 1\n}\n= t.x*10 + t.y",
	"~ ptr t\nvar t = new(T)\n\nfunc init() { t.y = # }\n= t.x*10 + t.y",
	"~ ptr t\nvar t = mk(#)\n\n// @ ensures result != nil && owns(result.x) && owns(result.y)\nfunc mk(n int) *T { return &T{n, n + 1} }\n= t.x*10 + t.y",
	"~ ptr t u\nvar t = mk(3)\n\nvar u = mk(3)\n\n// @ ensures result != nil && owns(result.x) && owns(result.y)\nfunc mk(n int) *T { return &T{n, n + 1} }\n= same(t == u)",
	"~ ptr t u\nvar t = &T{x: 3}\n\nvar u = &T{x: 3}\n= same(t == u)",
	"~ map m k\nvar m = mk()\n\nvar k = mk()\n\n// @ ensures result != nil && owns(result)\nfunc mk() map[string]int { return map[string]int{} }\n\nfunc init() { m[\"a\"] = # }\n= len(m)*10 + len(k)",
	"~ list l k\nvar l = mk()\n\nvar k = mk()\n\n// @ ensures ownsAll(result) && len(result) == 2\nfunc mk() []int { return []int{#, 2} }\n\nfunc init() { l[0] = ## }\n= l[0]*10 + k[0]",
	"~ ptr t u\nvar t = &T{x: #}\n\nvar u = t\n\nfunc init() { u.x = ## }\n= t.x",
	"~ map m k\nvar m = map[string]int{}\n\nvar k = m\n\nfunc init() { k[\"a\"] = # }\n= len(m)",
	"~ list l k\nvar l = []int{#, #}\n\nvar k = l[:1]\n\nfunc init() { k[0] = ## }\n= l[0]",
	"~ int g\nvar a = [2]int{#, #}\n\nvar k = a[:]\n\nvar g = a[0]\n\nfunc init() { k[0] = ## }\n= g*100 + a[0]",
	"~ int g\nvar g int\n\nvar _ = cnt()\n\nfunc cnt() int {\n\tg = #\n\treturn 7\n}\n= g",
	"~ nil m\nvar m map[string]int\n= len(m)",
	"~ map m\nvar m map[string]int\n\nvar _ = put()\n\nfunc put() int {\n\tm = map[string]int{\"a\": #}\n\treturn 0\n}\n= m[\"a\"]",
	"~ list l\nvar l []int\n\nvar _ = put()\n\nfunc put() int {\n\tl = []int{#, #}\n\treturn 0\n}\n= l[1]",
	"~ ptr t\nvar t *T\n\nvar _ = put()\n\nfunc put() int {\n\tt = &T{#, #}\n\treturn 0\n}\n= t.y",
	"~ val t\nvar t T\n\nvar _ = put()\n\nfunc put() int {\n\tt.y = #\n\treturn 0\n}\n= t.y",
	"~ str s\nvar s string\n\nvar _ = put()\n\nfunc put() int {\n\ts = \"ab\"\n\treturn 0\n}\n= len(s)",
	"~ int g late\nvar late int\n\nfunc init() { late = # }\n\nfunc get() int { return late }\n\nvar g = get()\n= g*10 + late",
	"~ val t\nvar t = mk(#)\n\nfunc mk(n int) T { return T{x: n + 1} }\n= t.x + mk(3).x",
	"~ int g\nvar g = add(-#)\n\nfunc add(x int) int { return x }\n= g",
	"~ ptr t u\nvar t, u = mk(#), mk(#)\n\n// @ ensures result != nil && owns(result.x) && owns(result.y)\nfunc mk(n int) *T { return &T{n, n + 1} }\n\nfunc init() { t.x = ## }\n= t.x*10 + u.x",
	"~ ptr t\nvar t = &T{#, #}\n\nfunc init() { t.set(##) }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc (t *T) set(n int) { t.x = n }\n= t.x*10 + t.y",
	"~ ptr t\n~ int g\nvar t = &T{y: #, x: g}\n\nvar g = #\n\nfunc init() { g = ## }\n= t.x*100 + t.y*10 + g",
	"~ val t u\nvar t = T{#, #}\n\nvar u = t\n\nfunc init() { t.x = ## }\n= t.x*100 + u.x*10 + u.y",
	"~ val t\nvar t T\n\nfunc init() { t.y = # }\n= t.x*10 + t.y",
	"~ val t\nvar t = T{#, #}\n\nfunc init() { t = T{t.y, t.x} }\n= t.x*10 + t.y",
	"~ val t\nvar t = T{#, #}\n\nfunc init() { t.set(##) }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc (t *T) set(n int) { t.x = n }\n= t.x*10 + t.y",
	"~ val t\n~ int g\nvar g = t.get()\n\nvar t = T{#, #}\n\nfunc (t T) get() int { return t.x + 1 }\n= g*10 + t.y",
	"~ int b\nvar b uint8 = 250\n\nfunc init() { b += 1# }\n= int(b)",
	"~ int b g\nvar b = uint8(g)\n\nvar g = 25# + 3\n= int(b)",
	"~ int g h\nvar g = -7 / 2\n\nvar h = -# % 4\n= g*10 + h",
	"~ int g h\nvar g = 1 << #\n\nvar h = ^uint8(#)\n= g + int(h)",
	"~ int g r\nvar r rune = 'a' + #\n\nvar g = int(r)\n= g",
	"~ str s u\nvar s = \"a\"\n\nvar u = s + \"b\"\n\nfunc init() { s += \"cd\" }\n= len(s)*10 + len(u)",
	"~ str s\n~ int g\nvar g = len(s)\n\nvar s = \"h\u00e9llo\"\n= g",
	"~ bool ok\n~ int g\nvar ok = g > 3\n\nvar g = #\n\nfunc init() {\n\tif !ok {\n\t\tg = ##\n\t}\n}\n= g",
	"~ int g\nconst k = #\n\nvar g = k * 2\n\nfunc init() {\n\tk := ##\n\tg += k\n}\n= g",
	"~ int g\nvar g = #\n\nfunc init() {\n\tg := ##\n\t_ = g\n}\n= g",
	"~ int g h\nvar g, h = #, #\n\nfunc init() { set(##) }\n\nfunc set(g int) { h = g }\n= g*100 + h",
	"~ int g h\nvar g, h = #, #\n\nfunc init() { set(##) }\n\nfunc set(h int) { g = h }\n= g*100 + h",
	"~ int g\nvar g = #\n\nfunc init() {\n\tif g > 4 {\n\t\tg = ##\n\t\treturn\n\t}\n\tg = 1\n}\n\nfunc init() { g++ }\n= g",
	"~ int g\nvar g = #\n\nfunc init() {\n\tfor i := 0; i < 3; i++ {\n\t\tg += i\n\t}\n}\n= g",
	"~ int g\nvar g = #\n\nfunc init() {\n\tswitch {\n\tcase g > 5:\n\t\tg = ##\n\tcase g > 2:\n\t\tg = 7\n\tdefault:\n\t\tg--\n\t}\n}\n= g",
	"~ int g\nvar g = #\n\nfunc init() { add(&g) }\n\nfunc add(p *int) { *p += 2 }\n= g",
	"~ int g h\nvar g = #\n\nvar h = g\n\nfunc init() { g = ## }\n\nfunc init() { h = g - h }\n= g*100 + h",
	"~ int g a\nvar (\n\ta = b + 1\n\tb = c() + 1\n)\n\nfunc c() int { return # }\n\nvar g = a * 2\n= g*10 + a",
	"~ int g\nconst (\n\tx = iota + #\n\ty\n\tz\n)\n\nvar g = z\n= g",
	"~ int g\ntype N int\n\nconst big N = 9\n\nvar g = int(big) / 2\n= g",
	"~ int g\nvar g N = #\n\ntype N int\n\nfunc (n N) twice() N { return n * 2 }\n\nfunc init() { g = g.twice() }\n= int(g)",
	"~ int g h\nfunc init() { h = g + 1 }\n\nvar g, h = #, #\n= g*10 + h",
	"~ int g h\nvar g = h\n\nvar h = k\n\nvar k = #\n= g*10 + h",
	"~ int g h\nvar g = one()\n\nfunc one() int { return two() + 1 }\n\nfunc two() int { return h }\n\nvar h = #\n= g*10 + h",
	"~ int g h\nvar g = pick(true)\n\nfunc pick(b bool) int {\n\tif b {\n\t\treturn #\n\t}\n\treturn h\n}\n\nvar h = ##\n= g*100 + h",
	"~ int g h\nvar g, h = #, #\n\nfunc init() { swap() }\n\nfunc swap() { g, h = h, g }\n\nfunc init() { swap() }\n\nfunc init() { swap() }\n= g*10 + h",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\to := &T{}\n\tt.fill(o)\n\treturn o.x\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) fill(o *T) { o.x = t.y }\n= via()",
	"~ val t\nvar t = T{#, #}\n\nfunc via() int {\n\to := &T{}\n\tt.fill(o)\n\treturn o.x\n}\n\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t T) fill(o *T) { o.x = t.y }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\to, q := &T{}, *t\n\tq.fill(o)\n\treturn o.x\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) fill(o *T) { o.x = t.y }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\to := t.twin()\n\to.x += 2\n\treturn o.x\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ ensures result != nil && owns(result.x) && owns(result.y)\nfunc (t *T) twin() *T { return &T{t.y, t.x} }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\tl := t.list()\n\tl[0] = ##\n\treturn l[0] + l[1]\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ ensures ownsAll(result) && len(result) == 2\nfunc (t *T) list() []int { return []int{t.y, t.x} }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\tl := append(t.list(), ##)\n\treturn l[0] + l[2]\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ ensures ownsAll(result) && len(result) == 2 && cap(result) == 2\nfunc (t *T) list() []int { return []int{t.y, t.x} }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\to, u := &T{}, t\n\tu.fill(o)\n\treturn o.x\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) fill(o *T) { o.x = t.y }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int {\n\to := &T{x: #}\n\to.fill(t.twin())\n\treturn o.x\n}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ ensures result != nil && owns(result.x) && owns(result.y)\nfunc (t *T) twin() *T { return &T{t.y, t.x} }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) fill(o *T) { t.x = o.y }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int { return t.use(&T{x: #}) }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) use(o *T) int {\n\tl := o.list()\n\tl[0] = ##\n\treturn l[0] + l[1]*100 + t.y\n}\n\n// @ preserves o != nil && owns(o.x) && owns(o.y)\n// @ ensures ownsAll(result) && len(result) == 2\nfunc (o *T) list() []int { return []int{o.y, o.x} }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int { return t.use(&T{x: #}) }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) use(o *T) int {\n\tl := []int{t.x, t.y}\n\to.put(l)\n\treturn l[0]*100 + l[1]\n}\n\n// @ preserves o != nil && owns(o.x) && owns(o.y)\n// @ preserves ownsAll(l) && len(l) == 2\nfunc (o *T) put(l []int) { l[1] = o.x }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int { return t.use(&T{x: #}) }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) use(o *T) int {\n\tq := o.twin()\n\tq.x += 2\n\treturn q.x*10 + o.x\n}\n\n// @ preserves o != nil && owns(o.x) && owns(o.y)\n// @ ensures result != nil && owns(result.x) && owns(result.y)\nfunc (o *T) twin() *T { return &T{o.y, o.x} }\n= via()",
	"~ ptr t\nvar t = &T{#, #}\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\nfunc via() int { return t.use(&T{x: #}) }\n\n// @ preserves t != nil && owns(t.x) && owns(t.y)\n// @ preserves o != nil && owns(o.x) && owns(o.y)\nfunc (t *T) use(o *T) int {\n\tl := o.list()\n\treturn l[1]*10 + t.x\n}\n\n// @ preserves o != nil && owns(o.x) && owns(o.y)\n// @ ensures ownsAll(result) && len(result) == 2\nfunc (o *T) list() []int { return []int{o.y, o.x} }\n= via()",
	"~ int old result\nvar old = #\n\nvar result = old + 1\n\nfunc init() { old, result = result, old }\n= old*10 + result",
}

// startLayouts times startInits: a package with several init functions is
// translated in another way, so each start is also tried with one and two more.
const startLayouts, startInits = 5, 3

var ruleFor = map[string]string{
	"int":  "$ <= 0 || $ > 0",
	"bool": "$ || !$",
	"str":  "len($) >= 0",
	"arr":  "$[0] <= 0 || $[0] > 0",
	"val":  "$.x <= 0 || $.x > 0",
	"list": "ownsAll($) && owned($)",
	"nil":  "$ == nil",
	"map":  "$ != nil && owns($) && owned($)",
	"ptr":  "$ != nil && owns($.x) && owns($.y) && owned($)",
}

// startProgram is every start by itself: id counts through them, in each
// layout: as written, turned round, and every other part in a file that comes
// before or after this one.
func startProgram(seed int64, id int) string {
	r := rand.New(rand.NewSource(seed*1_000_003 + int64(id)))
	text, layout := starts[id%len(starts)], id/len(starts)%startLayouts
	inits := id / len(starts) / startLayouts % startInits
	text = regexp.MustCompile(`##?`).ReplaceAllStringFunc(text, func(s string) string {
		if s == "##" {
			return fmt.Sprint(10 + r.Intn(90))
		}
		return fmt.Sprint(1 + r.Intn(8))
	})
	text, sum, _ := strings.Cut(text, "\n= ")
	var rules strings.Builder
	for strings.HasPrefix(text, "~ ") {
		var l string
		l, text, _ = strings.Cut(text, "\n")
		w := strings.Fields(l)[1:]
		for _, v := range w[1:] {
			if *after && strings.Contains(text, "var "+v+" *T\n\nfunc init()") {
				continue // nil until P runs
			}
			rule := strings.ReplaceAll(ruleFor[w[0]], "$", v)
			if !*realm {
				rule = strings.ReplaceAll(rule, " && owned("+v+")", "")
			}
			rules.WriteString(stateClaim + rule + "\n")
		}
	}
	if *realm {
		text = strings.ReplaceAll(text, "owns(t.y)\nfunc", "owns(t.y) && owned(t)\nfunc")
		text = strings.ReplaceAll(text, "owns(o.y)\nfunc", "owns(o.y) && owned(o)\nfunc")
	}
	parts := strings.Split(text, "\n\n")
	if regexp.MustCompile(`\bT\b`).MatchString(text) {
		parts = append(parts, "type T struct{ x, y int }")
	}
	for range inits {
		parts = append(parts, "func init() { ran++ }")
	}
	if inits > 0 {
		parts = append(parts, "var ran int")
	}
	if strings.Contains(sum, "same(") {
		parts = append(parts, "func same(b bool) int {\n\tif b {\n\t\treturn 1\n\t}\n\treturn 2\n}")
	}
	calls := ""
	if *after {
		for i, p := range parts {
			if strings.HasPrefix(p, "func init()") {
				name := fmt.Sprintf("later%d()", i)
				parts[i] = strings.Replace(p, "init()", name, 1)
				calls += "\t" + name + "\n"
			}
		}
	}
	if layout == 1 || layout == 4 {
		slices.Reverse(parts)
	}
	arg := ""
	if *realm {
		arg = "cur realm"
	}
	body := fmt.Sprintf(" return %s, \"\", false ", sum)
	if calls != "" {
		body = "\n" + calls + "\t" + strings.TrimSpace(body) + "\n"
	}
	here, there := []string{fmt.Sprintf("func P%d(%s) (int, string, bool) {%s}", id, arg, body)}, []string(nil)
	for i, p := range parts {
		if layout >= 2 && i%2 == 1 {
			there = append(there, p)
		} else {
			here = append(here, p)
		}
	}
	src := rules.String() + "\n" + strings.Join(here, "\n\n") + "\n"
	if there != nil {
		src += fileMark + map[int]string{2: "z.gno", 3: "a.gno", 4: "a.gno"}[layout] + "\n" + strings.Join(there, "\n\n") + "\n"
	}
	return src
}

// fileMark starts the part of a program's text that goes into another file.
const fileMark = "// FILE: "

// split gives each part of a text its file, in the folder of name.
func split(name, text string) map[string]string {
	out := map[string]string{}
	dir, head := name[:strings.LastIndex(name, "/")+1], "package pg\n\n"
	if strings.HasPrefix(text, "// PKGPATH: ") {
		l, _, _ := strings.Cut(text, "\n")
		head = l + "\n\n" + head
	}
	for i, part := range strings.Split(text, fileMark) {
		if i > 0 {
			name, part, _ = strings.Cut(part, "\n")
			name, part = dir+name, head+part
		}
		out[name] = part
	}
	return out
}
