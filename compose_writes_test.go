package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A write that reaches a parameter through what a call or a closure gives back
// is exported as `mutates`, like one through a local name.
func TestComposeWritesThroughACall(t *testing.T) {
	bodies := map[string]string{
		"Plain":     "a.V = 1",
		"GivenBack": "g := func() *Box { return a }\n\tg().V = 1",
		"Called":    "func() *Box { return a }().V = 1",
		"Inside":    "func() { a.V = 1 }()",
		"InAList":   "[]*Box{a}[0].V = 1",
		"Copied":    "bs := make([]*Box, 1)\n\tcopy(bs, []*Box{a})\n\tbs[0].V = 1",
		"Counted":   "g := func() *Box { return a }\n\tg().V++",
		"Addressed": "g := func() *Box { return a }\n\tp := &g().V\n\t*p = 1",
		"Ranged":    "g := func() *Box { return a }\n\tfor g().V = range []int{1, 2} {\n\t}",
	}
	src := "package up\n\ntype Box struct{ V int }\n"
	for name, body := range bodies {
		src += "\n// @ ensures true\nfunc " + name + "(a *Box) {\n\t" + body + "\n}\n"
	}
	src += "\n// @ ensures true\nfunc Reads(a *Box) int {\n\tg := func() *Box { return a }\n\treturn g().V\n}\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "up.gno"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := emitVerifiedSpec(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	writes := func(name string) bool {
		_, block, ok := strings.Cut(spec, "assume func up."+name+"(")
		if !ok {
			t.Fatalf("%s is not exported:\n%s", name, spec)
		}
		block, _, _ = strings.Cut(block, "\nassume ")
		return strings.Contains(block+"\n", "\n  mutates\n")
	}
	for name := range bodies {
		if !writes(name) {
			t.Errorf("%s writes its parameter, but the exported promise has no `mutates`", name)
		}
	}
	if writes("Reads") {
		t.Error("Reads only reads its parameter, but the exported promise says `mutates`")
	}
}
