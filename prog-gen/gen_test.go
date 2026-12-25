package main

import (
	"strings"
	"testing"
)

// The generator must repeat itself for a seed, and mostly write programs that
// compile: a hunt over programs nobody can run finds nothing.
func TestProgramsCompile(t *testing.T) {
	const n = 300
	good := 0
	for id := range n {
		src := program(7, id)
		if src != program(7, id) {
			t.Fatalf("program %d differs between two calls", id)
		}
		if wellTyped(src) == nil {
			good++
		}
	}
	if good < n*8/10 {
		t.Fatalf("%d of %d programs compile, want at least 80%%", good, n)
	}
}

func TestSourcePutsThePromiseOnTheProgram(t *testing.T) {
	ps := []*prog{{id: 1, src: program(7, 1), val: "-4"}, {id: 11, src: program(7, 11), panics: true}}
	src := source(ps, falsePromise)
	for _, want := range []string{"// @ ensures result != -4\nfunc P1(", "// @ nopanic\nfunc P11("} {
		if strings.Count(src, want) != 1 {
			t.Errorf("want one %q in:\n%s", want, src)
		}
	}
}

// A type error of the prover is about the file, not about a promise.
func TestErrorLines(t *testing.T) {
	m := errorLine.FindStringSubmatch("b.gno:20: in P12: [0] found incompatible type `Ref`, expected `Int`")
	if m == nil || owner.FindStringSubmatch(m[1])[1] != "12" || strings.Contains(m[2], " might ") {
		t.Fatalf("got %q", m)
	}
	// The number is padded once there are ten errors.
	if m := errorLine.FindStringSubmatch("b.gno:15: in P0: [ 0] Inhale might fail."); m == nil || m[1] != "P0" {
		t.Fatalf("a padded number is not read: %q", m)
	}
	if m := errorLine.FindStringSubmatch("b.gno: in lit4: [0] found incompatible type `Int`, expected `Ref`"); m == nil || owner.MatchString(m[1]) {
		t.Fatalf("a closure's error has no line and no owner: %q", m)
	}
	for _, who := range []string{"h12_0", "S12_get", "P12"} {
		if o := owner.FindStringSubmatch(who); o == nil || o[1] != "12" {
			t.Errorf("%s: owner %q, want 12", who, o)
		}
	}
}
