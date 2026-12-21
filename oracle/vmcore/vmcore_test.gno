package vmcore

import "testing"

func panics(fn func()) (did bool) {
	defer func() {
		if recover() != nil {
			did = true
		}
	}()
	fn()
	return false
}

// Written GnoVM rule (docs/vm-core.md): int/uint are 64-bit, two's-complement
// wrapping on overflow; sized int8..uint64 wrap identically.
func TestVMCoreIntegerWrapping(t *testing.T) {
	maxI64 := int64(1<<63 - 1)
	minI64 := -maxI64 - 1
	if maxI64+1 != minI64 {
		t.Errorf("int64 wrap: got %d, want %d", maxI64+1, minI64)
	}
	maxI := int(1<<63 - 1)
	minI := -maxI - 1
	if maxI+1 != minI {
		t.Errorf("int 64-bit wrap: got %d, want %d", maxI+1, minI)
	}
	a8 := int8(127)
	if a8+1 != -128 {
		t.Errorf("int8 wrap: got %d, want -128", a8+1)
	}
	u8 := uint8(0)
	if u8-1 != 255 {
		t.Errorf("uint8 wrap: got %d, want 255", u8-1)
	}
	// Signed MinInt / -1 wraps to MinInt in GnoVM for every signed width;
	// division by zero panics.
	negOne := int64(-1)
	if minI64/negOne != minI64 {
		t.Errorf("minI64 / -1: got %d, want %d", minI64/negOne, minI64)
	}
	if minI64%negOne != 0 {
		t.Errorf("minI64 %% -1: got %d, want 0", minI64%negOne)
	}
	minI8 := int8(-128)
	negOne8 := int8(-1)
	if minI8/negOne8 != minI8 {
		t.Errorf("int8(-128) / -1: got %d, want %d", minI8/negOne8, minI8)
	}
	if minI8%negOne8 != 0 {
		t.Errorf("int8(-128) %% -1: got %d, want 0", minI8%negOne8)
	}
	zero := int64(0)
	if !panics(func() { _ = minI64 / zero }) {
		t.Errorf("division by zero did not panic")
	}
	if !panics(func() { _ = minI64 % zero }) {
		t.Errorf("remainder by zero did not panic")
	}
}

// Written GnoVM rule (docs/vm-core.md): / and % truncate toward zero
// (unlike Viper's native Euclidean \ and %).
func TestVMCoreTruncatingDivRem(t *testing.T) {
	a, b := -7, 2
	if a/b != -3 || a%b != -1 {
		t.Errorf("-7 / 2 = %d, %% = %d; want -3, -1", a/b, a%b)
	}
	c, d := 7, -2
	if c/d != -3 || c%d != 1 {
		t.Errorf("7 / -2 = %d, %% = %d; want -3, 1", c/d, c%d)
	}
	e, f := -7, -2
	if e/f != 3 || e%f != -1 {
		t.Errorf("-7 / -2 = %d, %% = %d; want 3, -1", e/f, e%f)
	}
}

// Written GnoVM rule (docs/vm-core.md): strings are immutable UTF-8 byte
// sequences; len and indexing operate on bytes, range decodes runes.
func TestVMCoreStringsUTF8(t *testing.T) {
	s := "héé"
	if len(s) != 5 {
		t.Errorf("len(%q) = %d, want 5 bytes", s, len(s))
	}
	if s[0] != 'h' || s[1] != 0xc3 || s[2] != 0xa9 {
		t.Errorf("bytes of %q = [%x %x %x], want [68 c3 a9]", s, s[0], s[1], s[2])
	}
	runes := 0
	for range s {
		runes++
	}
	if runes != 3 {
		t.Errorf("rune count of %q = %d, want 3", s, runes)
	}
	// Invalid UTF-8 byte sequence: len counts raw bytes (1), range decodes
	// U+FFFD (0xFFFD) advancing 1 byte.
	bad := "\xff"
	if len(bad) != 1 || bad[0] != 0xff {
		t.Errorf("invalid UTF-8 raw bytes: len=%d byte=%x, want 1/ff", len(bad), bad[0])
	}
	badCount := 0
	for i, r := range bad {
		if i != 0 || r != '\uFFFD' {
			t.Errorf("range over invalid UTF-8: i=%d r=%x, want 0/fffd", i, r)
		}
		badCount++
	}
	if badCount != 1 {
		t.Errorf("range over invalid UTF-8 iterations = %d, want 1", badCount)
	}
	// Truncated multi-byte UTF-8 sequence ("\xe2\x82"): len == 2, range yields
	// two U+FFFD runes advancing 1 byte each (indices 0 and 1).
	trunc := "\xe2\x82"
	if len(trunc) != 2 {
		t.Errorf("len(truncated UTF-8) = %d, want 2", len(trunc))
	}
	var gotIdx []int
	for i, r := range trunc {
		if r != '\uFFFD' {
			t.Errorf("range over truncated UTF-8 at %d: got %x, want fffd", i, r)
		}
		gotIdx = append(gotIdx, i)
	}
	if len(gotIdx) != 2 || gotIdx[0] != 0 || gotIdx[1] != 1 {
		t.Errorf("range over truncated UTF-8 indices = %v, want [0 1]", gotIdx)
	}
}

// Written GnoVM rule (docs/vm-core.md): fixed-size arrays copy and detach on
// assignment; slices share their backing array.
func TestVMCoreArraysVsSlices(t *testing.T) {
	a := [2]int{1, 2}
	b := a
	b[0] = 99
	if a[0] != 1 {
		t.Errorf("array copy aliased original: a[0] = %d, want 1", a[0])
	}
	s := []int{1, 2}
	u := s
	u[0] = 99
	if s[0] != 99 {
		t.Errorf("slice assignment failed to share backing array: s[0] = %d, want 99", s[0])
	}
}

// Written OutsideCall.lean rule (docs/vm-core.md): private object + frozen
// unexported global survive an outside callback; closure-written global,
// handed-out object, and exported global mutated via pointer helper change.
// Note: this test exercises same-realm callbacks; cross-realm call boundaries
// and realm write-ownership panics are verified separately in
// TestCrossRealmOutsideCallOnRealGnoVM (lean_gap_test.go).
func TestVMCoreOutsideCallRule(t *testing.T) {
	bn, hid := RunKeeps(func(b *Box, f func(int)) {
		Zero(&Public)
	})
	if bn != 100 || hid != 100 {
		t.Errorf("RunKeeps = (%d, %d), want (100, 100)", bn, hid)
	}
	if got := RunClosure(func(b *Box, f func(int)) { f(7) }); got != 7 {
		t.Errorf("RunClosure = %d, want 7", got)
	}
	if got := RunHanded(func(b *Box, f func(int)) { Zero(&b.N) }); got != 7 {
		t.Errorf("RunHanded = %d, want 7", got)
	}
	if got := RunExported(func(b *Box, f func(int)) { Zero(&Public) }); got != 7 {
		t.Errorf("RunExported = %d, want 7", got)
	}
}
