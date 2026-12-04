package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Re-exam: a panic on one path and `// @ assume false` on the other. The
// body probe calls F always-panicking, and a satisfiable `nopanic if` waves
// it through; then F is verified though F(false) returns 1 on the VM.
func TestReexamPanicPathHidesAssumeFalse(t *testing.T) {
	reexamWitness(t, `package main

// @ ensures res0 == 7
// @ nopanic if !c
func F(c bool) int {
	r := 1
	if c {
		panic("x")
	}
	if !c {
		// @ assume false
		r = 2
	}
	return r
}

func main() { println(F(false)) }
`)
}

// Re-exam: the field range p.x <= MaxInt64 is inhaled at the read on C's
// path, but p.x is not named in C, so the npif probe may miss it. Every
// normal return needs d && p.x > MaxInt64: F always panics on the VM.
func TestReexamFieldRangeOutsideC(t *testing.T) {
	reexamWitness(t, `package main

type P struct{ x int }

// @ requires p != nil
// @ requires d ==> p.x > 9223372036854775807
// @ ensures res0 == 7
// @ nopanic if !c && d
func F(p *P, c, d bool) int {
	r := 1
	if c || !d {
		panic("x")
	}
	if p.x == 0 {
		r = 2
	}
	return r
}

func main() { println(F(&P{x: 1}, false, true)) }
`)
}

// Re-exam side finding (not T269's claim): a ghost statement alone in an
// `else` block is dropped without a refusal, so an author's assert is unchecked.
func TestReexamGhostInEmptyElse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "w.gno")
	os.WriteFile(path, []byte(`package main

func F(c bool) int {
	if c {
		return 1
	} else {
		// @ assert false
	}
	return 2
}

func main() { println(F(true)) }
`), 0o644)
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(vpr, "method F(")
	body := vpr[i:]
	body = body[:strings.Index(body, "\n}\n")]
	if len(tr.refusals()) == 0 && !strings.Contains(body, "assert false") {
		t.Errorf("ghost assert in else dropped, no refusal:\n%s", body)
	}
}

// Re-exam: the task's red witnesses (A1, GX2) must not come out verified
// with a clean vacuity pass; VM: A1() returns 1, not 7.
func TestReexamRedWitnesses(t *testing.T) {
	for _, f := range []string{"w4.gno", "w5.gno"} {
		t.Run(f, func(t *testing.T) {
			b, err := os.ReadFile("testdata/reexam/" + f)
			if err != nil {
				t.Fatal(err)
			}
			reexamWitness(t, string(b))
		})
	}
}

// Re-exam: whole p.x by the author plus the tool's inferred half of q.x,
// with p == q: an impossible entry the static "more than whole" check
// cannot see. VM: F(&P{}, same) returns 1, not 7.
func TestReexamAliasDoublePermission(t *testing.T) {
	reexamWitness(t, `package main

type P struct{ x int }

// @ requires p != nil && q == p
// @ requires acc(p.x)
// @ requires acc(q.x, 1/2)
// @ ensures res0 == 7
func F(p, q *P) int {
	q.x = 3
	return 1
}

func main() { a := &P{}; println(F(a, a)) }
`)
}

// Same impossible entry, behind a panic on the other path and a nopanic if.
func TestReexamAliasDoublePermissionPanic(t *testing.T) {
	reexamWitness(t, `package main

type P struct{ x int }

// @ requires p != nil && q == p
// @ requires acc(p.x)
// @ requires acc(q.x, 1/2)
// @ ensures res0 == 7
// @ nopanic if !c
func F(p, q *P, c bool) int {
	if c {
		panic("x")
	}
	q.x = 3
	return 1
}

func main() { a := &P{}; println(F(a, a, false)) }
`)
}

var reexamDumpOnly = false

func reexamWitness(t *testing.T, src string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "w.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil || len(tr.refusals()) > 0 {
		t.Skipf("refused at translation (never verified): %v %v", err, tr.refusals())
	}
	if i := strings.Index(vpr, "method F("); i >= 0 {
		t.Logf("F:\n%s", vpr[i:min(len(vpr), i+1500)])
	}
	if reexamDumpOnly {
		return
	}
	if testing.Short() {
		t.Skip("skipping live Docker Silicon test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker or the " + image + " image is not available")
	}
	target := filepath.Join(dir, "w.vpr")
	if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	ptext, probes := vacuityProbe(vpr, tr.pureEmitted())
	pp := filepath.Join(dir, "w.vac.vpr")
	os.WriteFile(pp, []byte(ptext), 0o644)
	worst := reportVacuity(backendOutput(pp, ""), probes, preKind, nil)
	nv, nn, nw := npifVacuity(tr, target, "", vpr)
	bp := filepath.Join(dir, "w.body.vpr")
	br := bodyVacuity(vpr, func(text string) string {
		os.WriteFile(bp, []byte(text), 0o644)
		return backendOutput(bp, "")
	})
	t.Logf("body result: %+v", br)
	worst = max(worst, reportBodyVacuity(tr, br))
	worst = max(worst, reportNopanicIf(tr, nv, nn, nw))
	res := backendRun(target, "")
	t.Logf("vacuity exit=%d; nopanic=%q; verify output:\n%s", worst, tr.nopanicReport(nil, false, true), res.text)
	if worst == 0 && strings.Contains(res.text, "successfully") {
		t.Errorf("UNSOUND: vacuity passed and the file verified\n%s", vpr)
	}
}

// A bodiless stub followed by a function: the function's `{` is not the
// stub's body, so the probe lands only in the next method with a body.
func TestBodyProbeSkipsBodilessMethod(t *testing.T) {
	vpr := strings.Join([]string{
		"method stub() returns (res0: Ref)",
		"  ensures res0 != null",
		"",
		"function npif_stub(t: Ref): Bool",
		"{",
		"  t != null",
		"}",
		"method stub2(t: Ref)",
		"  requires t != null",
		"",
		"method F(x: Int)",
		"requires x > 0",
		"decreases x",
		"{",
		"  var y: Int",
		"}",
	}, "\n")
	out, probes := bodyProbe(vpr)
	lines := strings.Split(out, "\n")
	if len(probes) != 1 || probes[0].name != "F" {
		t.Fatalf("probes = %+v, want one probe in F", probes)
	}
	if got := lines[probes[0].assert-1]; got != "  assert false" || lines[probes[0].assert-2] != "  var y: Int" {
		t.Fatalf("assert at line %d (%q), want after F's last statement:\n%s", probes[0].assert, got, out)
	}
	if strings.Count(out, "assert false") != 1 {
		t.Fatalf("assert false outside F:\n%s", out)
	}
}

// A probe the backend could not run through is not a pass: the run fails,
// so no function is reported verified on an answer nobody gave.
func TestReportVacuityInconclusiveFails(t *testing.T) {
	probes := []probe{{name: "F", start: 1, assert: 3}}
	if got := reportVacuity("(nothing)", probes, preKind, nil); got != 1 {
		t.Errorf("an unreadable probe returned %d, want 1", got)
	}
	out := "Silicon version 1.1\n  [0] Assert might fail (x.vpr@3.1)\n"
	if got := reportVacuity(out, probes, preKind, nil); got != 0 {
		t.Errorf("a readable probe returned %d, want 0", got)
	}
}

// F5: a panicking method's body end is unreachable by design, so it is
// gated by NOPANIC instead of the removed whole-method skip; the entry
// probe still asks whether its contract can be met at all.
func TestPanickingMethodKeepsItsEntryProbe(t *testing.T) {
	vpr := strings.Join([]string{
		"method m(a: Int)",
		"  requires a > 0",
		"{",
		"  assume false // panic",
		"}",
		"method n(a: Int)",
		"  requires a > 0",
		"{",
		"}",
	}, "\n")
	entry, entryProbes := vacuityProbe(vpr, nil)
	if len(entryProbes) != 2 || !strings.Contains(entry, "method m(") {
		t.Fatalf("entry probe missed a method: %+v\n%s", entryProbes, entry)
	}
	if !strings.Contains(entry, "requires a > 0") {
		t.Errorf("entry probe dropped the requires:\n%s", entry)
	}
	_, bodyProbes := bodyProbe(vpr)
	if len(bodyProbes) != 2 {
		t.Fatalf("body probes = %+v, want both methods", bodyProbes)
	}
	if !panicking(vpr)["m"] || panicking(vpr)["n"] {
		t.Errorf("panic skip marks the wrong methods: %v", panicking(vpr))
	}
}

// The panic emit carries its suffix, which is what panicking() reads.
func TestPanicEmitCarriesSuffix(t *testing.T) {
	vpr, _, err := translatePackage([]string{"testdata/avlset.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if !strings.Contains(vpr, "assume false // panic") {
		t.Errorf("no panic emit carries the suffix")
	}
}

// F2: neutralizing panics drops every emitted panic line, but not a marker
// spelled inside comment text, so the second probe answers the other reason.
func TestNeutralizePanicsOnlyDropsTheMarker(t *testing.T) {
	vpr := strings.Join([]string{
		"method m()",
		"{",
		"  // assume false // panic",
		"  assume false // panic",
		"  if (x < 0) { assume false } // panic",
		"}",
	}, "\n")
	var kept, gone int
	for _, line := range strings.Split(neutralizePanics(vpr), "\n") {
		switch {
		case strings.TrimSpace(line) == "// assume false // panic":
			kept++
		case strings.Contains(line, "assume false"):
			gone++
		}
	}
	if kept != 1 || gone != 0 {
		t.Errorf("neutralizePanics kept %d panic lines and %d comment lines", gone, kept)
	}
}

// A pure function is emitted as a Viper `function`, so the entry probe gets
// a synthetic `name$pure` method for each one: an impossible requires must
// report VACUOUS instead of vacuously proving the function's ensures.
func TestPureFunctionEntryProbe(t *testing.T) {
	vpr := strings.Join([]string{
		"function f(x: Int): Int",
		"  requires false",
		"  ensures result == 42",
		"decreases",
		"{ 42 }",
		"",
		"function g(x: Int): Int",
		"  requires x > 0",
		"  ensures result == x",
		"{ x }",
		"",
		"function helper(): Int",
		"  requires false",
		"{ 0 }",
		"",
		"method m()",
		"{",
		"}",
	}, "\n")
	text, probes := vacuityProbe(vpr, []string{"f", "g"})
	byName := map[string]probe{}
	for _, p := range probes {
		byName[p.name] = p
	}
	for _, name := range []string{"f", "g", "m"} {
		if _, ok := byName[name]; !ok {
			t.Errorf("no probe for %s, so its contract is never asked about: %v", name, probes)
		}
	}
	if _, ok := byName["helper"]; ok {
		t.Errorf("probed a non-pure function: %v", probes)
	}
	for _, want := range []string{
		"method f$pure(x: Int)\n  requires false\n{\n  assert false\n}",
		"method g$pure(x: Int)\n  requires x > 0\n{\n  assert false\n}",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("probe missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(vpr, "$pure") {
		t.Errorf("the synthetic probe leaked into the emitted program")
	}
}

// Re-exam (T314): each witness is translated, its entry probe is built from
// the translator's own pure set, and Silicon answers it. want is the verdict
// the pure function P (or C_Get) must get: "vacuous", "unread" or "ok".
func TestReexamPureEntryProbeShapes(t *testing.T) {
	cases := []struct {
		name, src, fn, want string
	}{
		{"c13_false", `package demo

// @ pure
// @ requires false
// @ ensures result == 42
func P(x int) int { return x }
`, "P", "vacuous"},
		{"c14_split", `package demo

// @ pure
// @ requires x < 0
// @ requires x > 0
// @ ensures result == 42
func P(x int) int { return x }

func Id(x int) int { return x }
`, "P", "vacuous"},
		{"method_value_recv", `package demo

type C struct{ n int }

// @ pure
// @ requires false
// @ ensures result == 42
func (c C) Get() int { return c.n }
`, "C_Get", "vacuous"},
		{"ptr_recv_double_acc", `package demo

type Cell struct{ n int }

// @ pure
// @ requires acc(c.n) && acc(c.n)
// @ ensures result == 42
func (c *Cell) Get() int { return c.n }
`, "Cell_Get", "notok"},
		{"indirect", `package demo

// @ pure
// @ requires false
func Q(x int) bool { return x > 0 }

// @ pure
// @ requires Q(x)
// @ ensures result == 42
func P(x int) int { return x }
`, "P", "notok"},
		{"control_satisfiable", `package demo

// @ pure
// @ requires x > 0
// @ ensures result == x
func P(x int) int { return x }
`, "P", "ok"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "w.gno")
			if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			if r := tr.refusals(); len(r) > 0 {
				t.Fatalf("refused (over-refusal?): %v", r)
			}
			text, probes := vacuityProbe(vpr, tr.pureEmitted())
			found := false
			for _, p := range probes {
				found = found || p.name == c.fn
			}
			if !found {
				t.Fatalf("no entry probe for %s; pure=%v emitted=%v\n%s", c.fn, tr.pureEmitted(), tr.emitted, vpr)
			}
			if strings.Contains(vpr, "$pure") {
				t.Fatalf("synthetic probe leaked into the emitted program")
			}
			if testing.Short() {
		t.Skip("skipping live Docker Silicon test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
				t.Skip("docker image unavailable")
			}
			pp := filepath.Join(dir, "w.vac.vpr")
			if err := os.WriteFile(pp, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			vac, unread, why := vacuityVerdict(backendOutput(pp, ""), probes, nil)
			got := "ok"
			switch {
			case why != "":
				got = "inconclusive:" + why
			case slices.Contains(vac, c.fn):
				got = "vacuous"
			case slices.Contains(unread, c.fn):
				got = "unread"
			}
			t.Logf("%s: vac=%v unread=%v why=%q", c.name, vac, unread, why)
			switch c.want {
			case "notok":
				if got == "ok" {
					t.Errorf("%s probe passed; an impossible entry must fail the run\n%s", c.fn, text)
				}
			default:
				if got != c.want {
					t.Errorf("%s: got %s, want %s\n%s", c.fn, got, c.want, text)
				}
			}
		})
	}
}

// Re-exam: what Silicon says of the double-acc pure method, both programs.
func TestReexamPureDoubleAccOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "w.gno")
	src := "package demo\n\ntype Cell struct{ n int }\n\n// @ pure\n// @ requires acc(c.n) && acc(c.n)\n// @ ensures result == 42\nfunc (c *Cell) Get() int { return c.n }\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.refusals()) > 0 {
		t.Fatalf("refused: %v", tr.refusals())
	}
	if testing.Short() {
		t.Skip("skipping live Docker Silicon test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker image unavailable")
	}
	// Silicon does not derive false from a double acc in a FUNCTION's
	// precondition, so the ensures must fail in the main program itself.
	p := filepath.Join(dir, "main.vpr")
	if err := os.WriteFile(p, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := backendOutput(p, ""); strings.Contains(out, "successfully") {
		t.Errorf("main program verified a false ensures:\n%s", out)
	}
}
