package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR12_Part1_CoreTranslationAndSpecSoundness(t *testing.T) {
	t.Run("C01_multival_lhs_left_to_right_order", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "mv.gno")
		src := `package mv

// @ ensures v == 99 && arr[0] == 10 && arr[1] == 20
func pairArr() (v int, arr [2]int) {
	return 99, [2]int{10, 20}
}

// @ ensures result == 10
func ArrOverwrite() int {
	a := [2]int{1, 2}
	a[0], a = pairArr()
	return a[0]
}

// @ ensures a == 1 && b == 2
func pairInts() (a, b int) { return 1, 2 }

// @ ensures result == 2
func DupDirect() int {
	x := 0
	x, x = pairInts()
	return x
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		// In ArrOverwrite, a := a[0 := tmp] must precede a := tmp2.
		mStart := strings.Index(vpr, "method ArrOverwrite")
		if mStart < 0 {
			t.Fatalf("missing ArrOverwrite in:\n%s", vpr)
		}
		body := vpr[mStart:]
		if end := strings.Index(body, "\n}\n"); end > 0 {
			body = body[:end]
		}
		idxElem := strings.Index(body, "a := a[0 := ")
		idxWhole := strings.LastIndex(body, "a := tmp")
		if idxElem < 0 || idxWhole < 0 || idxElem >= idxWhole {
			t.Fatalf("expected a[0] update before whole-array overwrite a := tmp in:\n%s", body)
		}
		// In DupDirect, pairInts must bind distinct staging temps, not x, x := pairInts().
		if strings.Contains(vpr, "x, x := pairInts") {
			t.Fatalf("duplicate LHS target emitted directly into call:\n%s", vpr)
		}
	})

	t.Run("C02_named_return_boxed_staging", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "retptr.gno")
		src := `package retptr

// @ ensures a == 99 && b == 1
func NamedReturnPtr() (a, b int) {
	a = 1
	p := &a
	return 99, *p
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		// *p must be evaluated into a staging temp BEFORE a_c.ptr_Int := 99.
		idxRead := strings.Index(vpr, ":= p.ptr_Int")
		idxWrite := strings.Index(vpr, "a_c.ptr_Int := 99")
		if idxRead < 0 || idxWrite < 0 || idxRead >= idxWrite {
			t.Fatalf("expected *p staged before writing a_c.ptr_Int := 99 in:\n%s", vpr)
		}
	})

	t.Run("C03_spec_any_eq_always_uses_ifaceEq_and_same_builtin", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "speceq.gno")
		src := `package speceq

// @ ensures result == (a == a)
func AnyEqRefl(a any) bool {
	return a == a
}

// @ ensures same(result, a)
func IdAny(a any) any {
	return a
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "ifaceRefEq(a, a)") {
			t.Fatalf("expected spec `a == a` on any to emit ifaceRefEq even without local floats:\n%s", vpr)
		}
		if !strings.Contains(vpr, "ensures (res0 == a)") {
			t.Fatalf("expected `same(result, a)` to emit Viper identity (res0 == a):\n%s", vpr)
		}
	})

	t.Run("H01_array_of_struct_param_type", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "arrstruct.gno")
		src := `package arrstruct

type Box struct { V int }
type Wrap struct { P *Box }

func MutateArr(a [1]Wrap) {
	a[0].P.V = 99
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "method MutateArr(a: Seq[Wrap_v])") {
			t.Fatalf("expected [1]Wrap parameter to have sort Seq[Wrap_v], got:\n%s", vpr)
		}
	})

	t.Run("H02_and_poc27c_nested_array_param_and_closure_capture", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "arr2d.gno")
		src := `package arr2d

type Runner func()

/*@
contract Runner()
  requires true
  ensures  true
@*/

// @ requires r is Runner
func run(r Runner) { r() }

func Param2D(a [1][1]int) int {
	a[0][0] = 99
	return a[0][0]
}

type Cell struct { V int }

func ParamArrStruct(a [1]Cell) int {
	a[0].V = 99
	return a[0].V
}

func Closure2D() int {
	a := [1][1]int{{1}}
	run(func() {
		a[0][0] = 99
	})
	return a[0][0]
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "a_l := a_l[0 := a_l[0][0 := 99]]") {
			t.Fatalf("expected mutable local copy a_l for 2D array param:\n%s", vpr)
		}
		if !strings.Contains(vpr, "var a_c: Ref") {
			t.Fatalf("expected closure-written 2D array a to be boxed into a_c:\n%s", vpr)
		}
		// SelfCheck must catch direct assignment to immutable formal parameter.
		badVpr := "method Bad(a: Int) returns (res0: Int)\n{\n  a := 5\n  res0 := a\n}\n"
		if faults := selfCheck(badVpr); len(faults) == 0 {
			t.Fatalf("expected selfCheck to catch immutable formal parameter assignment")
		}
	})

	t.Run("H03_spec_float_unary_neg_and_untyped_int_coercion", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "specfloat.gno")
		src := `package specfloat

// @ requires f == f
// @ ensures result == -f
func NegFloat(f float64) float64 {
	return -f
}

// @ requires (f + 1) == (f + 1)
// @ ensures result == f + 1
func AddFloatInt(f float64) float64 {
	return f + 1
}

// @ requires (f / 2) == (f / 2)
// @ ensures result == f / 2
func DivFloatInt(f float32) float32 {
	return f / 2
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		for _, want := range []string{
			"ensures fEq(res0, fNeg(f))",
			"ensures fEq(res0, fAdd(f, fLit_1()))",
			"ensures fEq(res0, fRound32(fDiv(f, fRound32(fLit_2()))))",
		} {
			if !strings.Contains(vpr, want) {
				t.Fatalf("expected %q in:\n%s", want, vpr)
			}
		}
	})
}
