package main

import (
	"regexp"
	"strings"
	"testing"
)

// callPlaces is every place of a body a call may stand in. add, str, lst, arr
// and box each require x >= 0 and are given -5.
var callPlaces = []string{
	"add(-5)", "_ = add(-5)", "x := add(-5)\n\t_ = x", "var y = add(-5)\n\t_ = y", "x := 0\n\tx = add(-5)\n\t_ = x",
	"x := 0\n\tx += add(-5)\n\t_ = x", "x := 0\n\tx |= add(-5)\n\t_ = x", "x, y := add(-5), 1\n\t_, _ = x, y",
	"x, y := 1, 2\n\tx, y = y, add(-5)\n\t_, _ = x, y", "var x [2]int\n\tx[add(-5)+5]++", "var x [2]int\n\tp := &x[0]\n\t*p += add(-5)",
	"_ = -add(-5)", "_ = 1 + add(-5)", "_ = add(-5) == 1", "_ = int64(add(-5))", "_ = float64(add(-5))", "_ = string(rune(add(-5) + 70))",
	"x := 3\n\tx = x << uint(add(-5)+5)\n\t_ = x", "_ = add(add(-5) + 9)", "_ = min(add(-5), 2)", "_ = max(2, add(-5))",
	"if add(-5) == 1 {\n\t}", "if true && add(-5) == 1 {\n\t}", "if false || add(-5) == 1 {\n\t}", "if x := add(-5); x > 0 {\n\t}",
	"if false {\n\t} else if add(-5) == 1 {\n\t}", "for add(-5) > 0 {\n\t}", "for x := add(-5); x > 0; {\n\t}",
	"for i := 0; i < 1; i += 1 + add(-5)*0 {\n\t}", "for i := range add(-5) {\n\t\t_ = i\n\t}", "for range arr(-5) {\n\t}",
	"for i := range lst(-5) {\n\t\t_ = i\n\t}", "for i, c := range str(-5) {\n\t\t_, _ = i, c\n\t}", "s := \"ab\"\n\tfor range s[add(-5)+5:] {\n\t}",
	"switch add(-5) {\n\tcase 1:\n\t}", "switch {\n\tcase add(-5) == 1:\n\t}", "switch x := add(-5); {\n\tcase x > 0:\n\t}",
	"switch 1 {\n\tcase 2:\n\tcase add(-5):\n\t}", "switch 1 {\n\tdefault:\n\tcase 2, add(-5):\n\t}",
	"switch box(-5).(type) {\n\tcase int:\n\t}", "x := any(1)\n\tswitch x.(type) {\n\tcase int:\n\t\tadd(-5)\n\t}",
	"_, _ = box(-5).(int)", "_ = box(-5).(int)", "if _, ok := box(-5).(string); ok {\n\t}", "var i any = add(-5)\n\t_ = i",
	"_ = []int{add(-5)}", "_ = [][]int{{add(-5)}}", "_ = map[int]int{add(-5): 1}", "_ = map[string][]int{\"a\": {add(-5)}}",
	"x := [3]int{2: add(-5)}\n\t_ = x", "_ = &struct{ a int }{add(-5)}", "_ = struct{ a int }{a: add(-5)}", "_ = make([]int, add(-5)+5)",
	"var a [3]int\n\t_ = a[add(-5)+5]", "_ = lst(-5)[0]", "_ = lst(-5)[1:]", "_ = str(-5)[0]", "lst(-5)[0] = 3", "lst(-5)[0]++",
	"m := map[int]int{}\n\tm[add(-5)] = 1", "m := map[int]int{}\n\tm[1] = add(-5)", "m := map[int]int{}\n\t_, ok := m[add(-5)]\n\t_ = ok",
	"m := map[int]int{}\n\tdelete(m, add(-5))", "_ = append([]int{}, add(-5))", "_ = append([]int{1}, lst(-5)...)", "copy([]int{1}, lst(-5))",
	"_ = len(str(-5))", "_ = cap(lst(-5))", "_ = len(arr(-5))", "_ = []byte(str(-5))", "println(add(-5))", "print(add(-5))", "panic(add(-5))",
	"panic(str(-5) + \"!\")", "var e error\n\tif e == nil {\n\t\tpanic(add(-5))\n\t}", "defer add(-5)", "defer func() { add(-5) }()",
	"defer func(x int) {}(add(-5))", "func() { add(-5) }()", "_ = func(x int) int { return x }(add(-5))", "f := func(x int) {}\n\tf(add(-5))",
	"f := func() int { return add(-5) }\n\t_ = f", "goto E\nE:\n\tadd(-5)", "{\n\t\tadd(-5)\n\t}", "const k = len([3]int{})\n\t_ = k + add(-5)",
}

const callHelpers = `package p

// @ requires x >= 0
func add(x int) int { return x }

// @ requires x >= 0
func str(x int) string { return "ab" }

// @ requires x >= 0
func lst(x int) []int { return []int{1, 2} }

// @ requires x >= 0
func arr(x int) [2]int { return [2]int{1, 2} }

// @ requires x >= 0
func box(x int) any { return 1 }

`

// TestCallInEveryPlace: what a function requires is asked wherever a call to it
// stands, or the place is refused; a call that is left out asks nobody.
func TestCallInEveryPlace(t *testing.T) {
	setGnoRoot(t)
	asked := regexp.MustCompile(`(?m)^[^/\n]*:= (add|str|lst|arr|box)\(-5\)`)
	refused := 0
	for _, body := range callPlaces {
		vpr, tr := translateSrcWithTranslator(t, callHelpers+"func F() {\n\t"+body+"\n}\n")
		if got := tr.refusals(); len(got) > 0 {
			refused++
			t.Logf("refused %q: %s", body, strings.Join(got, "; "))
		} else if !asked.MatchString(vpr) {
			t.Errorf("%q: nothing asks what the call requires:\n%s", body, vpr[max(0, len(vpr)-900):])
		}
	}
	if refused > 20 {
		t.Errorf("%d of %d places are refused", refused, len(callPlaces))
	}
}
