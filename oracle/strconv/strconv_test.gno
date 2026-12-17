package strconv

import (
	"math"
	"strconv"
	"testing"
)

var ints = []int{
	0, 1, -1, 7, 9, 10, -10, 99, 100, -100, 123456789, -987654321,
	math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1,
}

var uints = []uint64{
	0, 1, 9, 10, 11, 99, 100, 4294967296, math.MaxInt64, math.MaxInt64 + 1,
	math.MaxUint64,
}

// Strings Atoi is given: Itoa's own texts, and some that no Itoa returns.
var texts = []string{"", "0", "-0", "+5", "05", "x", "é", "1 ", "-", "9223372036854775808"}

func isDigit(c byte) bool { return 48 <= c && c <= 57 }

func itoaHolds(i int, r string) bool {
	if !(len(r) >= 1 && (r[0] == 45) == (i < 0)) {
		return false
	}
	for k := 0; k < len(r); k++ {
		if (k > 0 || i >= 0) && !isDigit(r[k]) {
			return false
		}
	}
	return true
}

// atoiHolds checks the clause for one s against every sample n.
func atoiHolds(s string, got int, err error) bool {
	for _, n := range ints {
		if s == strconv.Itoa(n) && !(got == n && err == nil) {
			return false
		}
	}
	return true
}

func formatHolds(i uint64, base int, r string) bool {
	if base != 10 {
		return true
	}
	if !(len(r) >= 1 && (len(r) == 1) == (i < 10)) {
		return false
	}
	for k := 0; k < len(r); k++ {
		if !isDigit(r[k]) {
			return false
		}
	}
	if i > 0 && !(len(r) >= 1 && r[0] != 48) {
		return false
	}
	return !(i <= math.MaxInt64) || r == strconv.Itoa(int(i))
}

// TestClausesHoldOnTheMachine restates `speclib/std/strconv.spec`.
func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, i := range ints {
		// assume pure func strconv.Itoa(i int) string
		//   ensures len(result) >= 1 && (result[0] == 45) == (i < 0)
		//   ensures forall k int :: 0 <= k && k < len(result) && (k > 0 || i >= 0) ==> 48 <= result[k] && result[k] <= 57
		if got := strconv.Itoa(i); !itoaHolds(i, got) {
			t.Errorf("Itoa(%d) = %q", i, got)
		}
	}
	all := append([]string{}, texts...)
	for _, n := range ints {
		all = append(all, strconv.Itoa(n))
	}
	for _, s := range all {
		// assume func strconv.Atoi(s string) (int, error)
		//   ensures forall n int :: {strconv.Itoa(n)} -9223372036854775808 <= n && n <= 9223372036854775807 && s == strconv.Itoa(n) ==> result0 == n && result1 == nil
		if got, err := strconv.Atoi(s); !atoiHolds(s, got, err) {
			t.Errorf("Atoi(%q) = %d, %v", s, got, err)
		}
	}
	for _, i := range uints {
		// assume pure func strconv.FormatUint(i uint64, base int) string
		//   requires i >= 0
		//   ensures base == 10 ==> len(result) >= 1 && len(result) <= 20 && (len(result) == 1) == (i < 10)
		//   ensures forall k int :: base == 10 && 0 <= k && k < len(result) ==> 48 <= result[k] && result[k] <= 57
		//   ensures base == 10 && i > 0 ==> len(result) >= 1 && result[0] != 48
		//   ensures base == 10 && i <= 9223372036854775807 ==> result == strconv.Itoa(i)
		if got := strconv.FormatUint(i, 10); !formatHolds(i, 10, got) || len(got) > 20 {
			t.Errorf("FormatUint(%d, 10) = %q", i, got)
		}
	}
}

func TestFormatIntAndBoolAndParse(t *testing.T) {
	for _, i := range ints {
		// assume pure func strconv.FormatInt(i int64, base int) string
		//   ensures base == 10 ==> len(result) >= 1 && (result[0] == 45) == (i < 0)
		//   ensures base == 10 ==> result == strconv.Itoa(i)
		if r := strconv.FormatInt(int64(i), 10); !(len(r) >= 1 && (r[0] == 45) == (i < 0)) || r != strconv.Itoa(i) {
			t.Fatalf("FormatInt(%d, 10) = %q failed", i, r)
		}
	}
	// assume pure func strconv.FormatBool(b bool) string
	//   ensures b ==> result == "true"
	//   ensures !b ==> result == "false"
	if strconv.FormatBool(true) != "true" || strconv.FormatBool(false) != "false" {
		t.Fatal("FormatBool mismatch")
	}
	// assume func strconv.ParseBool(str string) (bool, error)
	//   ensures str == "true" ==> result0 && result1 == nil
	//   ensures str == "false" ==> !result0 && result1 == nil
	if b, err := strconv.ParseBool("true"); !b || err != nil {
		t.Fatal("ParseBool(true) failed")
	}
	if b, err := strconv.ParseBool("false"); b || err != nil {
		t.Fatal("ParseBool(false) failed")
	}
	// assume func strconv.ParseInt(s string, base int, bitSize int) (int64, error)
	//   ensures base == 10 && bitSize == 64 && s == "0" ==> result0 == 0 && result1 == nil
	if n, err := strconv.ParseInt("0", 10, 64); n != 0 || err != nil {
		t.Fatal("ParseInt(0) failed")
	}
	// assume func strconv.ParseUint(s string, base int, bitSize int) (uint64, error)
	//   ensures base == 10 && bitSize == 64 && s == "0" ==> result0 == 0 && result1 == nil
	if u, err := strconv.ParseUint("0", 10, 64); u != 0 || err != nil {
		t.Fatal("ParseUint(0) failed")
	}
}
