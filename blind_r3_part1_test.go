package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateR3(t *testing.T, src string) (string, *translator) {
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

func TestBlindR3_Part1(t *testing.T) {
	t.Run("C1_make_map_evaluates_hint_arg", func(t *testing.T) {
		src := `package p
type C struct{ n int }
func (c *C) bump() int { c.n++; return 4 }
func F(c *C) int {
	_ = make(map[int]int, c.bump())
	return c.n
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method F(")
		if idx < 0 {
			t.Fatalf("method F not emitted")
		}
		body := vpr[idx:]
		if !strings.Contains(body, "C_bump(") {
			t.Errorf("make(map[int]int, c.bump()) dropped hint argument:\n%s", body)
		}
	})

	t.Run("C1_make_map_hint_nopanic_divzero", func(t *testing.T) {
		src := `package p
// @ nopanic
func F(n int) map[int]int {
	return make(map[int]int, 1/n)
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "assert n != 0") && !strings.Contains(vpr, "requires n != 0") {
			t.Errorf("make(map[int]int, 1/n) omitted nopanic division-by-zero check:\n%s", vpr)
		}
	})

	t.Run("C2_C3_typed_nil_slice_and_map_boxed_into_any", func(t *testing.T) {
		src := `package p
func NilMap() bool {
	var m map[int]int
	var x any = m
	return x == nil
}
func NilSlice() bool {
	var s []int = nil
	var x any = s
	return x == nil
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "nilBox_") {
			t.Errorf("expected nilBox domain for typed nil map/slice in any:\n%s", vpr)
		}
		for _, fn := range []string{"method NilMap(", "method NilSlice("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("%s not emitted", fn)
			}
			body := vpr[idx:]
			if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
				body = body[:next+1]
			}
			if !strings.Contains(body, "nilBox_") {
				t.Errorf("%s did not box typed nil into nilBox:\n%s", fn, body)
			}
		}
	})

	t.Run("C4_typed_nil_boxed_in_parallel_and_multi_assign_call", func(t *testing.T) {
		src := `package p
type MyErr struct{ msg string }
func (e *MyErr) Error() string { return e.msg }
func retTypedNil() (int, *MyErr) { return 1, nil }

func Parallel() bool {
	var p *MyErr = nil
	var err error
	var y int
	err, y = p, 1
	_ = y
	return err == nil
}
func MultiAssign() bool {
	var err error
	var n int
	n, err = retTypedNil()
	_ = n
	return err == nil
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, fn := range []string{"method Parallel(", "method MultiAssign("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("%s not emitted", fn)
			}
			body := vpr[idx:]
			if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
				body = body[:next+1]
			}
			if !strings.Contains(body, "nilBox_") {
				t.Errorf("%s did not box *MyErr into nilBox:\n%s", fn, body)
			}
		}
	})

	t.Run("C5_refAlias_does_not_leak_out_of_if_branch", func(t *testing.T) {
		src := `package p
type S struct{ n int }
var g S
func Leak(cond bool) int {
	p := &S{n: 99}
	if cond {
		p = &g
	}
	return p.n
}
func WriteLeak(cond bool) {
	q := &g
	q.n = 1
	p := &S{n: 2}
	if cond {
		p = &g
	}
	p.n = 777
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method Leak(")
		if idx < 0 {
			t.Fatalf("method Leak not emitted")
		}
		body := vpr[idx:]
		if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
			body = body[:next+1]
		}
		if strings.Contains(body, "res0 := globals().glob_g.S_n") {
			t.Errorf("refAlias leaked out of if branch and rewrote p.n to globals().glob_g.S_n:\n%s", body)
		}
	})

	t.Run("C6_reassigning_callback_param_refused", func(t *testing.T) {
		src := `package p
/*@
contract ReturnsOne() int
  ensures result == 1
@*/
// @ requires cb is ReturnsOne
// @ ensures  result == 1
func Reassign(cb func() int) int {
	cb = func() int { return 2 }
	return cb()
}
`
		_, tr := translateR3(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "callback") {
			t.Errorf("expected refusal when reassigning callback parameter cb, got refusals=%q", joined)
		}
	})

	t.Run("C7_nil_slices_compare_equal_to_nil", func(t *testing.T) {
		src := `package p
type Holder struct{ s []int }
func VarNil() bool {
	var s []int
	return s == nil
}
func FieldNil() bool {
	h := &Holder{}
	return h.s == nil
}
func ConvNil() bool {
	s := []int(nil)
	return s == nil
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "isNilSlice(") {
			t.Errorf("expected isNilSlice domain predicate for slice == nil comparisons:\n%s", vpr)
		}
	})

	t.Run("C16_C17_sibling_blocks_separated_and_var_zero_initialized", func(t *testing.T) {
		src := `package p
func SiblingVar() int {
	if true {
		x := 42
		_ = x
	}
	if true {
		var x int
		return x
	}
	return 1
}
func SiblingDefer() (res int) {
	if true {
		x := 1
		defer func() { res = x }()
	}
	if true {
		x := 99
		_ = x
	}
	return 0
}
func SiblingClosure() int {
	var f func() int
	if true {
		x := 1
		f = func() int { return x }
	}
	if true {
		x := 99
		_ = x
	}
	return f()
}
func SiblingAddr() int {
	var p *int
	if true {
		x := 1
		p = &x
	}
	if true {
		x := 99
		_ = &x
	}
	return *p
}
`
		vpr, tr := translateR3(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, fn := range []string{"method SiblingDefer(", "method SiblingClosure(", "method SiblingAddr("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("%s not emitted", fn)
			}
			body := vpr[idx:]
			if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
				body = body[:next+1]
			}
			if !strings.Contains(body, "x_s") {
				t.Errorf("%s merged escaped sibling-block x into one Viper variable:\n%s", fn, body)
			}
		}
		idx := strings.Index(vpr, "method SiblingVar(")
		body := vpr[idx:]
		if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
			body = body[:next+1]
		}
		if !strings.Contains(body, "x := 0") && !strings.Contains(body, "x_s := 0") {
			t.Errorf("SiblingVar did not zero-initialize `var x int`:\n%s", body)
		}
	})
}
