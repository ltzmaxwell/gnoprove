package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateR3P2(t *testing.T, src string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "poc.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	return vpr, tr
}

func extractMethodBody(t *testing.T, vpr, header string) string {
	t.Helper()
	idx := strings.Index(vpr, header)
	if idx < 0 {
		t.Fatalf("header %q not found in Viper output", header)
	}
	body := vpr[idx:]
	if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
		body = body[:next+1]
	}
	if next := strings.Index(body[1:], "\nfunction "); next >= 0 {
		body = body[:next+1]
	}
	return body
}

func TestBlindR3_Part2(t *testing.T) {
	t.Run("C8_named_return_swap_staged", func(t *testing.T) {
		src := `package p
func Swap() (a, b int) {
	a = 1
	b = 2
	return b, a
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method Swap(")
		if strings.Contains(body, "a := b\n  b := a") {
			t.Errorf("Swap assigned named results sequentially without staging:\n%s", body)
		}
	})

	t.Run("C9_shortcircuit_guards_copy_and_make", func(t *testing.T) {
		src := `package p
func GuardCopy() int {
	dst := []int{10}
	src := []int{99}
	_ = false && copy(dst, src) > 0
	return dst[0]
}
func GuardMake(b bool, n int) int {
	if b && len(make([]int, n)) > 0 {
		return 1
	}
	return 0
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		b1 := extractMethodBody(t, vpr, "method GuardCopy(")
		if !strings.Contains(b1, "if (false) {") {
			t.Errorf("copy() inside false && ... was not guarded under if (false):\n%s", b1)
		}
		b2 := extractMethodBody(t, vpr, "method GuardMake(")
		if !strings.Contains(b2, "if (b) {") {
			t.Errorf("make() inside b && ... was not guarded under if (b):\n%s", b2)
		}
	})

	t.Run("C10_comma_ok_type_assert_zeroes_on_failure", func(t *testing.T) {
		src := `package p
type A struct{ n int }
type B struct{ m int }
func Check(x any) (*B, bool) {
	b, ok := x.(*B)
	return b, ok
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method Check(")
		if !strings.Contains(body, "? ") || !strings.Contains(body, ": null") {
			t.Errorf("comma-ok type assertion did not zero target when !ok:\n%s", body)
		}
	})

	t.Run("C11_map_comma_ok_snapshots_key_before_writing_ok", func(t *testing.T) {
		src := `package p
func Lookup() (v int, ok bool) {
	m := map[bool]int{false: 10, true: 20}
	ok = false
	v, ok = m[ok]
	return v, ok
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method Lookup(")
		if strings.Contains(body, "ok := (ok in domain(") && strings.Contains(body, "[ok]") {
			t.Errorf("v, ok = m[ok] overwrote ok before reading m[ok]:\n%s", body)
		}
	})

	t.Run("C12_parallel_assign_snapshots_slice_base", func(t *testing.T) {
		src := `// PKGPATH: gno.land/p/demo/poc09
package p
func Rebind() (int, int) {
	s1 := []int{10}
	s2 := []int{20}
	orig := s1
	s1, s1[0] = s2, 99
	return orig[0], s2[0]
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method Rebind(")
		if strings.Contains(body, "aloc(s1.slice_arr, s1.slice_off + 0).elem_Int := ") {
			t.Errorf("s1, s1[0] = s2, 99 wrote through reassigned s1 instead of snapshotted old s1:\n%s", body)
		}
	})

	t.Run("C13_range_mutating_index_uses_hidden_counter", func(t *testing.T) {
		src := `package p
func MutateIdx() int {
	s := []int{10, 20, 30}
	count := 0
	for i := range s {
		i = 100
		_ = i
		count++
	}
	return count
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method MutateIdx(")
		if strings.Contains(body, "i := i + 1") {
			t.Errorf("range loop mutated by `i = 100` still used `i` as the loop counter:\n%s", body)
		}
		if !strings.Contains(body, "i_range") {
			t.Errorf("expected hidden i_range counter when loop body mutates range key:\n%s", body)
		}
	})

	t.Run("C14_append_snapshots_slice_before_call_arg", func(t *testing.T) {
		src := `package p
type Holder struct{ s []int }
func (h *Holder) swap(alt []int) int { h.s = alt; return 99 }
func Run(h *Holder, s2 []int) []int {
	return append(h.s, h.swap(s2))
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method Run(")
		if strings.Contains(body, "appendInt(h.Holder_s,") {
			t.Errorf("append(h.s, h.swap(s2)) read h.s after h.swap(s2) mutated it:\n%s", body)
		}
	})

	t.Run("C15_for_loop_init_var_gets_fresh_cell_per_iteration", func(t *testing.T) {
		// Scalar for-init variables get a fresh cell per iteration (matching GnoVM).
		scalarSrc := `package p
func LoopAddrScalar() int {
	var p0 *int
	for i := 0; i < 1; i++ {
		p0 = &i
	}
	return *p0
}
`
		vpr, tr := translateR3P2(t, scalarSrc)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals on scalar for-init var: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method LoopAddrScalar(")
		whileIdx := strings.Index(body, "while (")
		if whileIdx < 0 {
			t.Fatalf("no while loop in LoopAddrScalar:\n%s", body)
		}
		loopBody := body[whileIdx:]
		if !strings.Contains(loopBody, "new(ptr_Int)") {
			t.Errorf("for loop with addressed scalar init var did not allocate fresh cell per iteration:\n%s", loopBody)
		}

		// Addressed struct for-init variables must be refused: GnoVM OpForLoop
		// shallow-copies HeapItemValue without copying *StructValue (FP-27).
		structSrc := `package p
type S struct{ n int }
func LoopAddr() int {
	var p0 *S
	for i := (S{n: 0}); i.n < 1; i.n++ {
		p0 = &i
	}
	return p0.n
}
`
		_, tr2 := translateR3P2(t, structSrc)
		if !strings.Contains(strings.Join(tr2.refusals(), "\n"), "GnoVM shallow-copies") {
			t.Fatalf("expected GnoVM shallow-copy refusal for addressed struct for-init var, got: %v", tr2.refusals())
		}
	})

	t.Run("C18_print_keeps_copy_and_binary_snapshots_before_copy", func(t *testing.T) {
		src := `package p
func PrintCopy() int {
	dst := []int{10}
	src := []int{99}
	println(copy(dst, src))
	return dst[0]
}
func BinaryCopy() int {
	dst := []int{10}
	src := []int{99}
	return dst[0] + copy(dst, src)
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		b1 := extractMethodBody(t, vpr, "method PrintCopy(")
		if !strings.Contains(b1, "copyInt(") {
			t.Errorf("println(copy(dst, src)) dropped copy call:\n%s", b1)
		}
		b2 := extractMethodBody(t, vpr, "method BinaryCopy(")
		copyPos := strings.Index(b2, "copyInt(")
		readPos := strings.Index(b2, "aloc(dst.slice_arr, dst.slice_off + 0).elem_Int")
		if copyPos < 0 || readPos < 0 || readPos > copyPos {
			t.Errorf("dst[0] + copy(dst, src) read dst[0] AFTER copyInt:\n%s", b2)
		}
	})

	t.Run("C19_struct_addr_lit_snapshots_before_call", func(t *testing.T) {
		src := `package p
type Counter struct{ n int }
func (c *Counter) bump() int { c.n = 1; return 2 }
type Pair struct{ a, b int }
func MakePair(c *Counter) *Pair {
	return &Pair{a: c.n, b: c.bump()}
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method MakePair(")
		if strings.Contains(body, "Pair_a := c.Counter_n") {
			t.Errorf("&Pair{a: c.n, b: c.bump()} evaluated c.n AFTER c.bump():\n%s", body)
		}
	})

	t.Run("C20_spec_float_and_blank_struct_equality", func(t *testing.T) {
		src := `package p
type K struct {
	a int
	_ int
}
// @ ensures result == result
func NaN() float64 {
	z := 0.0
	return z / z
}
// @ ensures result != result2
func Blanks() (K, K) {
	return K{1, 10}, K{1, 20}
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		b1 := extractMethodBody(t, vpr, "method NaN(")
		if !strings.Contains(b1, "fEq(res0, res0)") {
			t.Errorf("spec float equality emitted reflexive == instead of fEq:\n%s", b1)
		}
		b2 := extractMethodBody(t, vpr, "method Blanks(")
		if !strings.Contains(b2, "K_v_a") {
			t.Errorf("spec equality on struct with blank field did not expand non-blank fields:\n%s", b2)
		}
	})

	t.Run("D3_check_overflow_checks_pure_functions", func(t *testing.T) {
		prev := checkOverflow
		checkOverflow = true
		defer func() { checkOverflow = prev }()
		src := `package p
// @ pure
func PureAddI8(a, b int8) int8 {
	return a + b
}
`
		vpr, tr := translateR3P2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "method pureOverflow_PureAddI8(") || !strings.Contains(vpr, "assert inI8(") {
			t.Errorf("-check-overflow did not emit overflow verification method for pure function:\n%s", vpr)
		}
	})
}
