package main

import (
	"fmt"
	"regexp"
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
		low := strings.ToLower(src)
		for i := range strings.Count(low, fmt.Sprintf("\nvar g%d_", id)) {
			l := strings.ToLower(lines[i])
			if !strings.HasPrefix(l, fmt.Sprintf("\tg%d_%d = ", id, i)) || strings.Count(l, fmt.Sprintf("g%d_", id)) != 1 {
				t.Fatalf("line %d of P%d is %q:\n%s", i, id, lines[i], src)
			}
		}
	}
}

// Loops with rules and helpers with promises must keep being written: without
// them the hunt says nothing of invariants, or of what several calls add up to.
func TestProgramsCarryRules(t *testing.T) {
	for name, write := range map[string]func(int64, int) string{"plain": program, "realm": realmProgram} {
		loops, promises := 0, 0
		for id := range 300 {
			src := write(7, id)
			if strings.Contains(src, "// @ invariant 0 <= i") {
				loops++
			}
			if strings.Contains(src, "// @ ensures") {
				promises++
			}
		}
		if loops < 30 || promises < 60 {
			t.Errorf("%s: %d of 300 programs have a loop with rules, %d a helper with a promise", name, loops, promises)
		}
	}
}

// Calls that write must keep standing inside other statements: without them the
// hunt says nothing of what is read before a call and what after it.
func TestProgramsCallInsideStatements(t *testing.T) {
	target := regexp.MustCompile(`(?m)^\t+\w+(\.\w+)?\[\w+\.put\(\d+, \d\)\] = `)
	for name, write := range map[string]func(int64, int) string{"plain": program, "realm": realmProgram} {
		calls, targets := 0, 0
		for id := range 1000 {
			src := write(7, id)
			if strings.Contains(src, ".put(") {
				calls++
			}
			if target.MatchString(src) {
				targets++
			}
		}
		t.Logf("%s: %d of 1000 programs call put inside a statement, %d in the index they write", name, calls, targets)
		if calls < 60 || targets < 10 {
			t.Errorf("%s: only %d and %d", name, calls, targets)
		}
	}
}

// A claim about the state stands above the package, and any function may be
// what rejects it.
func TestStateClaim(t *testing.T) {
	*realm = true
	defer func() { *realm = false }()
	p := &prog{id: 2, src: realmProgram(7, 2), val: "4", state: "9"}
	src := source([]*prog{p}, falsePromise)
	if !strings.Contains(src, "// @ invariant g2_0 != 9\npackage pg\n") || strings.Contains(src, "ensures result != 4") {
		t.Fatalf("the claim is not above the package:\n%s", src)
	}
	for _, who := range []string{"P2", "C2", "h2_0", "init", "lit1"} {
		if !blames(who, p, falsePromise(p)) {
			t.Errorf("%s does not answer for the state", who)
		}
	}
	p.state = "0" // it holds 0 before any call: the claim would be false at once
	if got := falsePromise(p); got != "// @ ensures result != 4\n" {
		t.Errorf("got %q", got)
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

// A helper that writes with no rule for it is rejected itself: its caller is
// asked only what holds if the helper is right.
func TestLeansOn(t *testing.T) {
	p := &prog{id: 3, src: "func h3_0(a map[int]int) int {}\nfunc h3_1() int {}\nfunc P3() int { return h3_0(nil) }"}
	const perm = "There might be insufficient permission to access a.map_Int_Int"
	if !leansOn(p, "h3_0", perm) || !leansOn(p, "lit2", perm) {
		t.Error("a helper P calls, or a closure, excuses it")
	}
	if leansOn(p, "h3_1", perm) || leansOn(p, "h3_0", "Postcondition of h3_0 might not hold.") {
		t.Error("one P does not call, or that fails for another reason, does not")
	}
}

// The VM prints the test's stack, then the panic's; the panic's first file is
// the one that stopped.
func TestStopFile(t *testing.T) {
	const out = "gno stacktrace:\nP16<VPBlock(3,7)>(cur)\n    gno.land/r/gnoprove/pg/p.gno:17\n" +
		"; panic: runtime error: nil pointer dereference\nref(pgl).Swap(G16_1,G16_1)\n    gno.land/p/gnoprove/pgl/pgl.gno:17\n" +
		"P16<VPBlock(3,7)>(cur)\n    gno.land/r/gnoprove/pg/p.gno:33\n"
	if got := stopFile(out); got != "gno.land/p/gnoprove/pgl/pgl.gno" {
		t.Errorf("stopFile = %q", got)
	}
	if got := stopFile("ok"); got != "" {
		t.Errorf("stopFile without a panic = %q", got)
	}
}
