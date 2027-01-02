package main

import (
	"slices"
	"strings"
	"testing"
)

// A thing that is outside the range is seen in every place of a program that
// takes an expression or a type, and the same place with a plain one is inside.
func TestRangeEveryPlace(t *testing.T) {
	values := map[string]string{ // all are 2
		"int(1.5 + .5)":                outFloat,
		"len([2]func(){})":             outNested,
		"len([2]interface{}{})":        outNested,
		"len([2]struct{ a, b int }{})": outNested,
	}
	const plain = "(1 + 1)"
	for _, place := range []string{
		"var x int = @", "const x = @", "var x, y = 1, @", "var x = [@]int{}", "var x [@]int", "var _ [@]int", "var _ = @",
		"type T [@]int", "type T = [@]int", "type T *[@]int",
		"func F(a [@]int) {}", "func F(_ [@]int) {}", "func F([@]int) {}", "func F() (a [@]int) { return }",
		"type N int\nfunc (n N) F(a [@]int) {}",
		"func F() int { return @ }", "func F() { var x [@]int; x[0] = 1 }", "func F() { const c = @; println(c) }",
		"func F() { var _ = @ }", "func F() { _ = @ }", "func F() { _ = [@]int{} }", "func F() { type T [@]int }",
		"func F() { x := 0; x += @; println(x) }", "func F(l []int) { l[@] = 1 }", "func F(l []int) { l[@]++ }",
		"func F(l []int) []int { return l[@:] }", "func F(l []int) []int { return l[:@] }", "func F(l []int) []int { return l[0:1:@] }",
		"func F(m map[int]int) { delete(m, @) }", "func F() []int { return make([]int, @) }", "func F() []int { return make([]int, 0, @) }",
		"func F() []int { return []int{@} }", "func F() []int { return []int{@: 1} }", "func F() map[int]int { return map[int]int{@: 1} }",
		"func F() map[int]int { return map[int]int{1: @} }", "type T struct{ a int }\nfunc F() *T { return &T{@} }", "type T struct{ a int }\nfunc F() *T { return &T{a: @} }",
		"func F() *[@]int { return &[@]int{} }", "func F() *[@]int { return new([@]int) }", "func F(a [2]int) { b := [@]int(a); println(b[0]) }",
		"func F(a int) { if a == @ { println(a) } }", "func F() { if a := @; a > 0 { println(a) } }", "func F() { for i := @; i < 3; i++ { println(i) } }",
		"func F() { for i := 0; i < @; i++ { println(i) } }", "func F() { for i := 0; i < 9; i += @ { println(i) } }",
		"func F() { for i, c := range [@]int{} { println(i, c) } }", "func F() { for range [@]int{} { println(1) } }",
		"func F() { switch @ { case 1: println(1) } }", "func F(a int) { switch a { case @: println(1) } }", "func F() { switch a := @; a { case 1: println(1) } }",
		"func F(a int) { switch { case a > @: println(1) } }", "func G(a int) {}\nfunc F() { G(@) }", "func F() { println(-@) }",
		"func F() { println(uint8(@)) }", "func F() { panic(string(rune(@))) }", "func F() string { return strings.Repeat(\"a\", @) }",
		"func F() { a, b := 1, @; println(a, b) }", "func F(p *int) { *p = @ }", "func F(l []int) { { l[0] = @ } }",
	} {
		if out := outsideOf(t, rangeSource(strings.ReplaceAll(place, "@", plain))); len(out) > 0 {
			t.Errorf("%s: outside with a plain number: %q", place, out)
		}
		for v, want := range values {
			if out := rangeNames(outsideOf(t, rangeSource(strings.ReplaceAll(place, "@", v)))); !slices.Contains(out, want) {
				t.Errorf("%s, @ being %s: got %q, want %q", place, v, out, want)
			}
		}
	}
	for _, place := range []string{
		"var x @", "var _ @", "var x, _ @", "var x *@", "var x []@", "var x map[string]@", "type T struct{ a, b @ }", "type T struct{ _ @ }",
		"func F() { var x @; _ = x }", "func F() { var _ @ }", "func F() { _ = new(@) }", "func F() { _ = []@{} }", "func F() { var _, _ @ }",
		"func F() { _ = make(map[int]@) }", "func F() { type T struct{ a @ } }",
	} {
		if out := outsideOf(t, rangeSource(strings.ReplaceAll(place, "@", "string"))); len(out) > 0 {
			t.Errorf("%s: outside with a string: %q", place, out)
		}
		for _, typ := range []string{"float64", "func()", "interface{}", "**int", "map[float64]int", "[2][2]int", "realm"} {
			if out := outsideOf(t, rangeSource(strings.ReplaceAll(place, "@", typ))); len(out) == 0 {
				t.Errorf("%s, @ being %s: inside", place, typ)
			}
		}
	}
}
