package main

import (
	"strings"
	"testing"
)

// T270 R93: a named result literally called `result` is emitted as the local
// result_g, so a loop invariant does not name Viper's postcondition-only
// `result`. This fails on the base, which emits `invariant 0 <= result`.
func TestNamedResultInLoopInvariant(t *testing.T) {
	got, _, err := translatePackage([]string{"testdata/loopcond.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	for _, want := range []string{
		"method accumulate(n: Int) returns (result_g: Int)",
		"ensures result_g >= 0",
		"invariant 0 <= result_g && result_g <= n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(got, "invariant 0 <= result &&") {
		t.Errorf("a loop invariant still names Viper's `result`")
	}
}

// T270 R94: len of a local slice is the Ref header's length, in the loop
// condition and in the invariant -- also when a comma-ok or multi-value
// declaration left localGoType to go/types. On the base the invariant
// emitted |xs| over a Ref and the backend rejected the file.
func TestLenOfLocalSliceInLoop(t *testing.T) {
	got, _, err := translatePackage([]string{"testdata/loopcond.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	for _, want := range []string{
		"method sliceFromMap(m: Ref) returns (total: Int)",
		"while ((i < xs.slice_len))",
		"invariant 0 <= i && i <= xs.slice_len",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(got, "|xs|") {
		t.Errorf("len of a Ref-backed local slice is still |xs|")
	}
}

// Re-exam: dump helper for attack shapes.
func reexamLoopDump(t *testing.T, src string) string {
	t.Helper()
	got, refs := translateSrc(t, src)
	t.Logf("REFUSALS: %v", refs)
	t.Logf("VPR:\n%s", got)
	return got
}

// A: an inner shadow of a named result `result`; the ghost names the shadow.
func TestReexamResultShadow(t *testing.T) {
	reexamLoopDump(t, `package p

func f(n int) (result int) {
	result = 1
	if n > 0 {
		result := 5
		// @ assert result == 5
		_ = result
	}
	return result
}
`)
}

// B: `result` is the SECOND named result; contract and body both name it.
func TestReexamResultSecond(t *testing.T) {
	reexamLoopDump(t, `package p

// @ ensures result == 7
func g() (n int, result int) {
	n = 7
	result = 0
	// @ assert result == 0
	return n, result
}
`)
}

// C: a named result r in a loop invariant; `result` as a plain local.
func TestReexamNamedR(t *testing.T) {
	reexamLoopDump(t, `package p

// @ ensures r >= 0
func h(n int) (r int) {
	// @ invariant 0 <= r
	for i := 0; i < n; i++ {
		r = r + 1
	}
	return r
}

func k() int {
	result := 3
	// @ assert result == 3
	return result
}
`)
}

// D: same local name, multi-value in one scope and a different type in another.
func TestReexamLenTypeClash(t *testing.T) {
	reexamLoopDump(t, `package p

func q(m map[string][]int, s string) (total int) {
	if s == "" {
		xs, ok := m["k"]
		_ = ok
		// @ invariant 0 <= i && i <= len(xs)
		for i := 0; i < len(xs); i++ {
			total = total + 1
		}
	} else {
		xs := s
		_ = xs
	}
	return total
}

func r2(m map[string]map[string]int) (total int) {
	xs, ok := m["k"]
	_ = ok
	// @ invariant 0 <= total && total <= len(xs)
	for k := range xs {
		_ = k
		if total < len(xs) {
			total = total + 1
		}
	}
	return total
}

func r3(m map[string]string) (total int) {
	xs, ok := m["k"]
	_ = ok
	// @ invariant 0 <= i && i <= len(xs)
	for i := 0; i < len(xs); i++ {
		total = total + 1
	}
	return total
}
`)
}

// F: len of a comma-ok array value, and of a slice from a two-result call.
func TestReexamLenArrayAndCall(t *testing.T) {
	reexamLoopDump(t, `package p

func two() ([]int, int) { return make([]int, 3), 0 }

func a(m map[string][3]int) (total int) {
	xs, ok := m["k"]
	_ = ok
	// @ invariant 0 <= i && i <= len(xs)
	for i := 0; i < len(xs); i++ {
		total = total + 1
	}
	return total
}

func b() (total int) {
	xs, e := two()
	_ = e
	// @ invariant 0 <= i && i <= len(xs)
	for i := 0; i < len(xs); i++ {
		total = total + xs[i]
	}
	return total
}

func d(m map[string][]int) (total int) {
	xs, ok := m["k"]
	_ = ok
	if ok {
		xs := []int{1}
		_ = xs
	}
	// @ invariant 0 <= i && i <= len(xs)
	for i := 0; i < len(xs); i++ {
		total = total + 1
	}
	return total
}
`)
}

// E: a closure captures the named result `result`, ghost in body.
func TestReexamResultCaptured(t *testing.T) {
	reexamLoopDump(t, `package p

func c(n int) (result int) {
	inc := func() { result = result + 1 }
	// @ invariant 0 <= result
	for i := 0; i < n; i++ {
		inc()
	}
	return result
}
`)
}
