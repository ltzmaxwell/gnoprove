package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func translateForVacTest(t *testing.T, src string) (*translator, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, t0, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(t0.refusals()) > 0 {
		t.Fatalf("unexpected refusals: %v", t0.refusals())
	}
	if errs := selfCheck(vpr); len(errs) > 0 {
		t.Fatalf("selfCheck failed: %v", errs)
	}
	return t0, vpr
}

// CRIT-01: cert/mutate/realms vacuity must include Go sized-integer facts (vacTypeFacts)
// just like -verify -vacuity, including for pure functions.
func TestR14Crit01CertAndPureVacTypeFacts(t *testing.T) {
	src := `package p

// @ pure
// @ requires x > 300
// @ ensures result == 42
func BadPure(x uint8) int {
	return 42
}

// @ ensures result == 1
func Ok() int {
	return 1
}
`
	tr, vpr := translateForVacTest(t, src)
	facts := tr.vacTypeFacts()
	if facts == nil {
		t.Fatalf("expected non-nil vacTypeFacts for uint8 pure func")
	}
	probeVpr, probes := vacuityProbeWithFacts(vpr, tr.pureEmitted(), facts)
	if !strings.Contains(probeVpr, "inU8(x)") {
		t.Fatalf("expected inU8(x) in pure entry vacuity probe, got:\n%s", probeVpr)
	}
	foundPure := false
	for _, p := range probes {
		if p.name == "BadPure" {
			foundPure = true
		}
	}
	if !foundPure {
		t.Fatalf("expected BadPure entry vacuity probe, got %+v", probes)
	}
}

// CRIT-02: deep linear recursive predicate (N > vacMaxLinearDepth) and arbitrary-N
// helper-callee unfolding (`Deep(1000)` + `UnfoldAll(1000)` inside a branch) must
// both be probed cleanly.
func TestR14Crit02DeepRecursivePredAndHelperCallProbe(t *testing.T) {
	src := `package p

/*@
predicate Deep(n int) {
	(n == 1 ==> false) && (n > 1 ==> Deep(n - 1))
}
@*/

// @ requires n >= 0 && Deep(n)
// @ ensures n == 0
func UnfoldAll(n int) {
	if n == 0 {
		return
	}
	// @ unfold Deep(n)
	if n == 1 {
		return
	}
	UnfoldAll(n - 1)
}

// @ requires Deep(10)
// @ ensures result == 42
func Sneaky(flag bool) int {
	if flag {
		UnfoldAll(10)
		return 0
	}
	return 42
}
`
	tr, vpr := translateForVacTest(t, src)
	entryVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
	if cnt := strings.Count(entryVpr, "unfold acc(Deep("); cnt < 10 {
		t.Fatalf("expected >= 10 linear unfolds for Deep(10) in entry probe, got %d:\n%s", cnt, entryVpr)
	}
	bodyVpr, bProbes := bodyProbe(vpr)
	foundAfterCall := false
	for _, p := range bProbes {
		if p.name == "Sneaky (after call UnfoldAll)" {
			foundAfterCall = true
		}
	}
	if !foundAfterCall {
		t.Fatalf("expected Sneaky (after call UnfoldAll) body probe, got %+v", bProbes)
	}
	if errs := selfCheck(bodyVpr); len(errs) > 0 {
		t.Fatalf("bodyProbe emitted invalid Viper: %v", errs)
	}

	// Arbitrary depth N=1000: body probe must still emit the call-site probe.
	src1000 := strings.ReplaceAll(src, "10", "1000")
	_, vpr1000 := translateForVacTest(t, src1000)
	_, bProbes1000 := bodyProbe(vpr1000)
	found1000 := false
	for _, p := range bProbes1000 {
		if p.name == "Sneaky (after call UnfoldAll)" {
			found1000 = true
		}
	}
	if !found1000 {
		t.Fatalf("expected Sneaky (after call UnfoldAll) body probe for Deep(1000), got %+v", bProbes1000)
	}
}

// CRIT-03: sized-integer globals hidden inside predicates and sized-integer
// predicate parameters must receive in<W>(...) bounds in both entry and
// predicate vacuity probes.
func TestR14Crit03GlobalAndParamInsidePredicateVacFacts(t *testing.T) {
	src := `package p

var g uint8

/*@
predicate BadGlobal() {
	g > 300
}
predicate BadParam(u uint8) {
	u > 300
}
@*/

// @ requires BadGlobal()
// @ ensures result == 42
func SneakyGlobal(flag bool) int {
	if flag {
		// @ unfold BadGlobal()
		_ = g
		return 0
	}
	return 42
}
`
	tr, vpr := translateForVacTest(t, src)
	probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
	if !strings.Contains(probeVpr, "inU8(glob_g())") {
		t.Fatalf("expected inU8(glob_g()) in vacuity probe for BadGlobal/SneakyGlobal:\n%s", probeVpr)
	}
	if !strings.Contains(probeVpr, "inU8(u)") {
		t.Fatalf("expected inU8(u) in BadParam__vprobe_pred:\n%s", probeVpr)
	}
}

// CRIT-04: nested pointer and slice/map container fields on *Struct parameters
// must emit recursive sized-integer bounds in entry vacuity probes.
func TestR14Crit04NestedContainerAndPtrVacFacts(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "struct_slice_uint8",
			src: `package p

type Holder struct {
	Buf []uint8
}

// @ requires h != nil && ownsAll(h.Buf)
// @ requires len(h.Buf) > 0 && h.Buf[0] > 300
// @ ensures result == 42
func BadHolder(h *Holder, flag bool) int {
	if flag {
		_ = h.Buf[0]
		return 0
	}
	return 42
}
`,
			want: "inU8(aloc(",
		},
		{
			name: "struct_nested_ptr_uint8",
			src: `package p

type Inner struct {
	U uint8
}
type Outer struct {
	In *Inner
}

// @ requires o != nil && owns(o.In) && o.In != nil && owns(o.In.U)
// @ requires o.In.U > 300
// @ ensures result == 42
func BadNestedPtr(o *Outer, flag bool) int {
	if flag {
		_ = o.In.U
		return 0
	}
	return 42
}
`,
			want: ".Inner_U) > none) { inhale inU8(",
		},
		{
			name: "slice_of_struct_ptr_uint8",
			src: `package p

type Inner struct {
	U uint8
}

// @ requires ownsAll(xs) && len(xs) > 0 && xs[0] != nil && owns(xs[0].U) && xs[0].U > 300
// @ ensures result == 42
func BadSlicePtr(xs []*Inner, flag bool) int {
	if flag {
		_ = xs[0].U
		return 0
	}
	return 42
}
`,
			want: "inU8(aloc(",
		},
		{
			name: "map_of_struct_ptr_uint8",
			src: `package p

type Inner struct {
	U uint8
}

// @ requires owns(m) && has(m, "k") && m["k"] != nil && owns(m["k"].U) && m["k"].U > 300
// @ ensures result == 42
func BadMapPtr(m map[string]*Inner, flag bool) int {
	if flag {
		_ = m["k"].U
		return 0
	}
	return 42
}
`,
			want: ".Inner_U) > none ==> inU8(",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr, vpr := translateForVacTest(t, tc.src)
			probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
			if errs := selfCheck(probeVpr); len(errs) > 0 {
				t.Fatalf("vacuity probe selfCheck failed: %v\n%s", errs, probeVpr)
			}
			if !strings.Contains(probeVpr, tc.want) {
				t.Fatalf("expected %q in vacuity probe, got:\n%s", tc.want, probeVpr)
			}
		})
	}
}

// A struct-valued field whose address is taken is held as an object, so the
// probe's range fact reads it as one; the value's destructor on a Ref is a
// type error that silenced the whole probe file (agree.gno: 54 "VACUOUS").
func TestVacFactBoxedStructField(t *testing.T) {
	src := `package p

type Pt struct{ n int }

type Holder struct{ byRef Pt }

// @ requires acc(p.n)
// @ ensures  acc(p.n)
func (p *Pt) touch() { p.n = p.n }

// @ requires acc(h.byRef) && acc(h.byRef.n)
// @ ensures  acc(h.byRef) && acc(h.byRef.n)
func bump(h *Holder) { h.byRef.touch() }
`
	tr, vpr := translateForVacTest(t, src)
	probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
	if strings.Contains(probeVpr, ".Pt_v_n") {
		t.Fatalf("boxed field read through the value's destructor:\n%s", probeVpr)
	}
	if !strings.Contains(probeVpr, ".Pt_n)") {
		t.Fatalf("no range fact on the boxed field:\n%s", probeVpr)
	}
}

// An array field the package slices is a slice header on the heap; its
// range fact must index the buffer, not the Ref as a sequence.
func TestVacFactHeapArrayField(t *testing.T) {
	src := `package p

type Buf struct{ arr [4]uint64 }

// @ requires accAll(b.arr) && len(b.arr) == 4
// @ ensures  accAll(b.arr) && len(b.arr) == 4
func writeThrough(b *Buf) {
	s := b.arr[:]
	s[0] = 7
}
`
	tr, vpr := translateForVacTest(t, src)
	probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
	for _, l := range strings.Split(probeVpr, "\n") {
		if strings.Contains(l, "inU64(vp_r_") && strings.Contains(l, "|vp_r_") {
			t.Fatalf("heap array read as a sequence: %s", l)
		}
	}
}

// A struct-valued global held as an object (the A180 fixture) gets the
// same conversion as a field.
func TestVacFactBoxedStructGlobal(t *testing.T) {
	src := `package p

type A struct{ n int }

var gs A

// @ requires owns(p.n)
// @ ensures owns(p.n) && res0 == 0
func Bump(p *A) int {
	p.n = 0
	gs.n = 5
	return p.n
}
`
	tr, vpr := translateForVacTest(t, src)
	probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
	if !strings.Contains(vpr, "field glob_gs: Ref") {
		t.Skip("gs is no longer held as an object")
	}
	if strings.Contains(probeVpr, ".A_v_n") {
		t.Fatalf("boxed global read through the value's destructor:\n%s", probeVpr)
	}
}

// A contract rejected on the ensures probe's spec method is that probe's
// rejection; it must not make the whole file unreadable.
func TestVacEnsuresSpecLineBelongsToProbe(t *testing.T) {
	p := filepath.Join(t.TempDir(), "specline.gno")
	src := "package specline\n\n// @ requires x > 0\n// @ ensures res0 > 0\nfunc F(x int) int { return x }\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	probeVpr, probes := vacuityProbe(vpr, tr.pureEmitted())
	lines := strings.Split(probeVpr, "\n")
	spec := 0
	for i, l := range lines {
		if strings.HasPrefix(l, "method F__vprobe_spec(") {
			spec = i + 2 // its first contract line, 1-based
		}
	}
	if spec == 0 {
		t.Fatalf("no spec method:\n%s", probeVpr)
	}
	out := fmt.Sprintf("[0] Contract might not be well-formed. (specline.vpr@%d.3)\nVerification failed\n", spec)
	_, unread, why := vacuityVerdict(out, probes, nil)
	if why != "" || !slices.Contains(unread, "F (ensures)") {
		t.Fatalf("want F (ensures) unread, got unread=%v why=%q", unread, why)
	}
}

// A one-line literal takes no ghost lines from above its line: they are the
// enclosing function's contract, and a body holding `ensures` is not Viper.
func TestOneLineLitTakesNoContractLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "onelit.gno")
	src := "package onelit\n\nvar hits int\n\nfunc run(f func()) { f() }\n\n" +
		"// @ ensures hits == 7\nfunc Do() { run(func() { hits = 7 }) }\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(vpr, "\nmethod lit1(")
	if i < 0 {
		t.Fatalf("no lit1:\n%s", vpr)
	}
	body := vpr[i:]
	body = body[strings.Index(body, "{"):strings.Index(body, "\n}")]
	if strings.Contains(body, "ensures") {
		t.Fatalf("contract line inside the literal's body:\n%s", body)
	}
	if f := selfCheck(vpr); len(f) > 0 {
		t.Fatalf("selfcheck: %v", f)
	}
}

// A callback probe copies the whole body: a failure past its assert is in the
// probe, and leaves that probe unread rather than the whole file or a verdict.
func TestCbProbeOwnsLinesPastItsAssert(t *testing.T) {
	p := probe{name: "F (after call g)", start: 10, assert: 20, end: 40}
	if !accountedFor(30, []probe{p}) {
		t.Fatal("line 30 is inside the probe method")
	}
	if accountedFor(41, []probe{p}) {
		t.Fatal("line 41 is past the probe method")
	}
	if !p.rejected(map[int]bool{30: true}) {
		t.Fatal("a failure past the assert must leave the probe unread")
	}
	if p.rejected(map[int]bool{20: true}) {
		t.Fatal("the assert's own failure is the answer, not a rejection")
	}
}

// An error inside another method is that method's own: the backend checks each
// alone, so the probes stay readable. One outside every method does not.
func TestVacErrorInOtherMethodIsReadable(t *testing.T) {
	text := "method P()\n{\n  assert false\n}\nmethod Q(s: Seq[Int])\n  ensures s[0] == 1\n\ndomain D {\n  axiom { true }\n}\n"
	probes := withOtherMembers(text, []probe{{name: "P", start: 1, assert: 3}})
	out := "Silicon found 2 errors:\n  [0] Assert might fail. Assertion false might not hold. (f.vpr@3.3--3.15)\n" +
		"  [1] Contract might not be well-formed. Index 0 into s might exceed sequence length. (f.vpr@6.11--6.20)\n"
	if vac, _, why := vacuityVerdict(out, probes, nil); why != "" || len(vac) != 0 {
		t.Fatalf("error in Q made P unreadable: vac=%v why=%q", vac, why)
	}
	out = strings.Replace(out, "f.vpr@6.11", "f.vpr@9.3", 1)
	if _, _, why := vacuityVerdict(out, probes, nil); why == "" {
		t.Fatal("an error inside a domain must leave the file unread")
	}
}
