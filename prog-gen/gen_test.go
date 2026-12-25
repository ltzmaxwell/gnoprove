package main

import (
	"fmt"
	"strings"
	"testing"
)

// The generator must repeat itself for a seed, and mostly write programs that
// compile: a hunt over programs nobody can run finds nothing.
func TestProgramsCompile(t *testing.T) {
	const n = 300
	for name, write := range map[string]func(int64, int) string{"plain": program, "realm": realmProgram} {
		good := 0
		for id := range n {
			src := write(7, id)
			if src != write(7, id) {
				t.Fatalf("%s program %d differs between two calls", name, id)
			}
			if wellTyped(src) == nil {
				good++
			}
		}
		if good < n*8/10 {
			t.Fatalf("%d of %d %s programs compile, want at least 80%%", good, n, name)
		}
	}
}

// A realm program's answer must not hang on what an earlier call left behind:
// P sets every package variable before anything else.
func TestRealmProgramSetsItsState(t *testing.T) {
	for id := range 100 {
		src := realmProgram(7, id)
		_, body, _ := strings.Cut(src, fmt.Sprintf("func P%d(cur realm) int {\n", id))
		lines := strings.Split(body, "\n")
		for i := range strings.Count(src, fmt.Sprintf("\nvar G%d_", id)) {
			if !strings.HasPrefix(lines[i], fmt.Sprintf("\tG%d_%d = ", id, i)) || strings.Count(lines[i], fmt.Sprintf("G%d_", id)) != 1 {
				t.Fatalf("line %d of P%d is %q:\n%s", i, id, lines[i], src)
			}
		}
	}
}

// The other realm fails on its own account, which says nothing of a program.
func TestOursIsTheProgramsPart(t *testing.T) {
	*realm = true
	defer func() { *realm = false }()
	out := "== realm " + realmPath + " (r/pg.gno)\ngate passed: 3 of 3 functions\n== realm " + pgoPath + " (r/pgo.gno)\nr/pgo.gno:38: in WriteKept: [0] Assert might fail.\n"
	if got := ours(out); !gatePassed.MatchString(got) || errorLine.MatchString(got) {
		t.Fatalf("got %q", got)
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
	p := &prog{id: 12}
	if !blames("P12", p, "x") || blames("h12_0", p, "x") || !blames("h12_0", p, "") || !blames("lit1", p, "") || blames("lit1", p, "x") || blames("h1_0", p, "") {
		t.Error("a helper answers only for a program with no promise of its own")
	}
	for _, who := range []string{"h12_0", "S12_get", "P12", "C12"} {
		if o := owner.FindStringSubmatch(who); o == nil || o[1] != "12" {
			t.Errorf("%s: owner %q, want 12", who, o)
		}
	}
}
