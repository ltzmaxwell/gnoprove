package main

import (
	"strings"
	"testing"
)

// methodText is the emitted method name, from its header to its closing brace.
func methodText(vpr, name string) string {
	i := strings.Index(vpr, "\nmethod "+name+"(")
	if i < 0 {
		return ""
	}
	rest := vpr[i+1:]
	if j := strings.Index(rest, "\n}\n"); j >= 0 {
		return rest[:j+2]
	}
	return rest
}

// A parameter named after a global hides it in the contract: no permission.
func TestParamShadowsGlobal(t *testing.T) {
	src := "var total int\nvar limit = 3\nfunc set(d int) { total = d }\n" +
		"// @ ensures res0 == total + limit\nfunc f(total int, limit int) int {\n\ttotal = total + limit\n\treturn total\n}\n" +
		"func g(c bool) int {\n\tif c {\n\t\tlimit := 3\n\t\t_ = limit\n\t}\n\treturn limit\n}"
	vpr := emitFor(t, src)
	if m := methodText(vpr, "f"); m == "" || strings.Contains(m, "globals()") || strings.Contains(m, "glob_limit") {
		t.Errorf("a shadowed global is used:\n%s", m)
	}
	if m := methodText(vpr, "g"); !strings.Contains(m, "res0 := glob_limit()") {
		t.Errorf("a block's := of an unassigned global's name is read as the global:\n%s", m)
	}
}

// A local named like an unnamed result is renamed apart from it.
func TestResultNamedLocal(t *testing.T) {
	m := methodText(emitFor(t, "func f() (int, int) {\n\tres0 := 1\n\tres1 := 2\n\treturn res1, res0\n}"), "f")
	if !strings.Contains(m, "res0 := res1_s") || !strings.Contains(m, "res1 := res0_s") {
		t.Errorf("locals not renamed apart from the results:\n%s", m)
	}
}

// A loop in a function holding a closure carries its env; a deferred call
// through a function value is lent it.
func TestClosureLoopAndDefer(t *testing.T) {
	src := "func f(k int) int {\n\tn := 0\n\tg := func() { n++ }\n\tfor i := 0; i < k; i++ {\n\t\tg()\n\t}\n\treturn n\n}\n" +
		"func d() int {\n\tn := 0\n\tg := func() { n++ }\n\tdefer g()\n\treturn n\n}"
	vpr := emitFor(t, src)
	if m := methodText(vpr, "f"); !strings.Contains(m, "acc(n_c.ptr_Int, ") || !strings.Contains(m, "invariant") {
		t.Errorf("loop does not carry the env:\n%s", m)
	}
	if m := methodText(vpr, "d"); strings.Count(m, "exhale ClosureEnv(") != 1 {
		t.Errorf("deferred call not lent the env:\n%s", m)
	}
}
