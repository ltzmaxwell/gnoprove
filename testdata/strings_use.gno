package stringsuse

import (
	"strconv"
	"strings"
)

// @ use "std/strings"
// @ use "std/strconv"

// @ ensures res0 == strings.Contains(s, "x")
func hasX(s string) bool {
	return strings.Contains(s, "x")
}

// @ ensures res0 ==> len(s) >= 1
func mentionsX(s string) bool {
	return strings.Contains(s, "x")
}

// @ ensures res0 ==> len(s) >= 2
func tagged(s string) bool {
	return strings.HasPrefix(s, "ab")
}

// @ ensures res0 >= 0 ==> res0 + 1 <= len(s) && s[res0] == 58
func colon(s string) int {
	return strings.Index(s, ":")
}

// @ ensures len(res0) == 3 * len(s)
func triple(s string) string {
	return strings.Repeat(s, 3)
}

// @ ensures len(res0) <= len(s)
func trimmed(s string) string {
	return strings.TrimSpace(s)
}

// @ requires -9223372036854775808 <= n && n <= 9223372036854775807
// @ ensures res0 == n
func roundTrip(n int) int {
	text := strconv.Itoa(n)
	m, err := strconv.Atoi(text)
	if err != nil {
		panic("unreachable")
	}
	return m
}

// @ requires n <= 9223372036854775807
// @ ensures res0 == strconv.Itoa(n)
func decimal(n uint64) string {
	return strconv.FormatUint(n, 10)
}
