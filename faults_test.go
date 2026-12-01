package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A local named after a function of a SIBLING file that this file calls:
// on the base, `lower` was declared as a local and as the sibling's stub
// (stdlibs/strconv ftoa.gno). The local is renamed; the call is not.
func TestLocalShadowingSiblingFunction(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\nfunc lower(c int) int { return c + 32 }\n",
		"b.gno": "package demo\n\nfunc Bounds(x int) int {\n\tlower := x - 1\n\treturn lower\n}\n\n" +
			"func Lowered(c int) int { return lower(c) }\n",
	}, "b.gno")
	if got := selfCheck(vpr); len(got) > 0 {
		t.Errorf("the file contradicts itself: %v", got)
	}
	if got := tr.refusals(); len(got) > 0 {
		t.Errorf("refused: %v", got)
	}
	for _, want := range []string{"lower_l := wrapI64((x - 1))", "lower(c)"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

// A parameter the body decrements is assigned like any other: Viper's
// parameters are immutable, so it needs the local copy (stdlibs/sort's
// `maxDepth--` assigned the parameter itself).
func TestIncDecParamGetsLocalCopy(t *testing.T) {
	vpr, _ := translateIn(t, map[string]string{
		"a.gno": "package demo\n\nfunc Down(n int) int {\n\tn--\n\treturn n\n}\n",
	}, "a.gno")
	for _, want := range []string{"var n_l: Int", "n_l := n\n", "n_l := wrapI64(n_l - 1)"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q:\n%s", want, vpr)
		}
	}
}

// translateIn writes files into a fresh package directory under a fake gno
// root and translates one of them.
func translateIn(t *testing.T, files map[string]string, which string) (string, *translator) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "gnovm", "stdlibs"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOROOT", root)
	dir := filepath.Join(root, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, which)}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return vpr, tr
}

// A contract names the parameter the author wrote. Renamed because it
// shadows a package function, it is still that parameter in the contract,
// not a call to the function.
func TestContractNamesRenamedParameter(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\nfunc lower(c int) int { return c + 32 }\n\n" +
			"// @ requires lower > 0\n// @ ensures res == lower\nfunc Keep(lower int) (res int) {\n\treturn lower\n}\n\n" +
			"func Use(c int) int { return lower(c) }\n",
	}, "a.gno")
	if got := tr.refusals(); len(got) > 0 {
		t.Errorf("refused: %v", got)
	}
	for _, want := range []string{"requires lower_l > 0", "ensures res == lower_l"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	for _, line := range strings.Split(vpr, "\n") {
		if l := strings.TrimSpace(line); (strings.HasPrefix(l, "requires") || strings.HasPrefix(l, "ensures")) &&
			strings.Contains(l, "lower(") {
			t.Errorf("a contract calls the function: %s", l)
		}
	}
}

// A ghost statement's quantifier reads the body's state, like the rest of
// the statement: a reassigned parameter is its local copy there too, and a
// bound variable is never taken for a body local of the same name.
func TestGhostQuantifierNamesBodyCopy(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\n" +
			"// @ requires x > 0\nfunc F(x int, k int) int {\n\tx = x + 1\n\tk = k + 1\n" +
			"\t// @ assert x > 1 && k == k\n" +
			"\t// @ assert forall i int :: {i + x} i + x > i\n" +
			"\t// @ assert forall k int :: {k + x} k + x > k\n" +
			"\treturn x + k\n}\n",
	}, "a.gno")
	if got := tr.refusals(); len(got) > 0 {
		t.Errorf("refused: %v", got)
	}
	for _, want := range []string{"assert x_l > 1 && k_l == k_l",
		"(forall i: Int :: {i + x_l} i + x_l > i)", "(forall k: Int :: {k + x_l} k + x_l > k)"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

// A ghost statement reads a field of a body local (`l := n.left`).
func TestGhostSelectorOnLocal(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\ntype N struct {\n\tk int\n\tl *N\n}\n\n" +
			"// @ requires acc(n.l) && n.l != nil && acc(n.l.k)\nfunc F(n *N) int {\n\tl := n.l\n" +
			"\t// @ assert l.k == l.k\n" +
			"\treturn l.k\n}\n",
	}, "a.gno")
	if got := tr.refusals(); len(got) > 0 {
		t.Errorf("refused: %v", got)
	}
	if !strings.Contains(vpr, "assert l.N_k == l.N_k") {
		t.Errorf("output lacks the local selector:\n%s", vpr)
	}
}

// `unfolding` nests under old(...) and inside a comparison.
func TestNestedUnfolding(t *testing.T) {
	got := nestedUnfolding("old(unfolding acc(P(n), 1/2) in f(n, (unfolding acc(Q(n)) in n.k))) == x")
	want := "old(unfolding(acc(P(n), 1/2), f(n, (unfolding(acc(Q(n)), n.k))))) == x"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// `label L` names a point; old[L](e) reads e there.
func TestLabelledOld(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\ntype N struct {\n\tk int\n}\n\n" +
			"// @ requires acc(n.k)\n// @ ensures acc(n.k)\nfunc F(n *N) {\n" +
			"\t// @ label pre\n\tn.k = n.k + 1\n" +
			"\t// @ assert n.k == old[pre](n.k) + 1\n" +
			"\treturn\n}\n",
	}, "a.gno")
	if got := tr.refusals(); len(got) > 0 {
		t.Errorf("refused: %v", got)
	}
	for _, w := range []string{"label pre", "old[pre](n.N_k)"} {
		if !strings.Contains(vpr, w) {
			t.Errorf("output lacks %q:\n%s", w, vpr)
		}
	}
}
