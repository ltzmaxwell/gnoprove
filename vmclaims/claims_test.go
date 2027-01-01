package main

import (
	"fmt"
	"strings"
	"testing"
)

const sample = `package main

import "fmt"

type T struct{ n int }

func (t T) Show() {
	f := func() { println(t.n, "a|b"[:1]) }
	f()
}

func main() {
	T{3}.Show()
	fmt.Println([]int{1, 2})
}

// Output:
// 3 a
// slice[(1 int),(2 int)]
`

func TestClaims(t *testing.T) {
	c, err := read(sample)
	if err != nil {
		t.Fatal(err)
	}
	ask := c.asking()
	for _, want := range []string{`vt__p(0, t.n, "a|b"[:1])`, `vt__p(1, []int{1, 2})`, `import vt__s "strconv"`} {
		if !strings.Contains(ask, want) {
			t.Errorf("the VM's copy lacks %q:\n%s", want, ask)
		}
	}
	vals := printed("// @@0|int|3|string|\"a\"\n// @@0|int|4|string|\"b\"\n// @@1|?|slice[(1 int),(2 int)]\n")
	text, n := c.claims(vals, "")
	if n != 2 {
		t.Errorf("%d points, want 2:\n%s", n, text)
	}
	for _, want := range []string{
		"func (t T) Show_vn0() {", `// @ assert !(vt0_0 == 3 && vt0_1 == "a")`,
		"func main_vp1() {", "// @ assert len(vt1_0) == 2 && vt1_0[0] == 1 && vt1_0[1] == 2",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the claims lack %q:\n%s", want, text)
		}
	}
	if alone, _ := c.claims(vals, "_vn1"); strings.Count(alone, "@ assert") != 1 {
		t.Errorf("more than the claim asked for:\n%s", alone)
	}
}

// A claim is wrong only when it was given, the prover answered, and no error
// stands in its function, whatever name the error gives.
func TestVerdicts(t *testing.T) {
	const text = "package main\n\nfunc F_vn0() {\n\tf := func() {\n\t\t// @ assert false\n\t}\n\tf()\n}\n\nfunc G_vn1() {\n}\n\nfunc H_vn2() {\n}\n\nfunc G_vp1() {\n}\n"
	const vpr = "method F_vn0()\n  requires true\n{\n}\n\nmethod G_vn1()\n{\n}\n\nmethod H_vn2()\n\nmethod T_G_vp1()\n{\n}\n"
	for out, want := range map[string]string{
		"w.gno:5: in lit1: [0] Assert might fail. Assertion false might not hold.":                        "G_vn1",
		"gate passed: 3 of 3 functions":                                                                   "F_vn0 G_vn1",
		"w.gno:5: in lit1: [0] Parse error":                                                               "",
		"gate passed: 3 of 3 functions\n" + outOfTime:                                                     "",
		"gate passed: 3 of 3 functions\nw.gno:5: the contract line `assert false` is attached to nothing": "G_vn1",
		"something broke": "",
	} {
		if got := strings.Join(verdicts(text, out, vpr).wrong, " "); got != want {
			t.Errorf("%q: wrong %q, want %q", out, got, want)
		}
	}
	if a := verdicts(text, "w.gno:5: in lit1: [0] Assert might fail.", vpr); a.answered != 2 || a.known != 1 {
		t.Errorf("answered %d known %d, want 2 and 1", a.answered, a.known)
	}
	const more = text + "\nfunc K() {\n}\n\nfunc main() {\n}\n"
	for line, want := range map[int]string{5: "", 19: "K", 22: ""} {
		if got := verdicts(more, fmt.Sprintf("w.gno:%d: in x: [0] Assert might fail.", line), vpr).fails; got != want {
			t.Errorf("line %d: %q fails, want %q", line, got, want)
		}
	}
}
