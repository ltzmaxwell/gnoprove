package demo

// Strings are their bytes, so they can be indexed, measured and compared --
// and the order is defined rather than assumed.

// @ requires 0 <= i && i < len(s)
// @ ensures  res == s[i]
func byteAt(s string, i int) (res byte) {
	return s[i]
}

// @ requires len(a) + len(b) <= 9223372036854775807
// @ ensures res == len(a) + len(b)
func joinedLen(a, b string) (res int) {
	return len(a) + len(b)
}

// "" is the least string: a theorem under this encoding, where Gobra has to
// assume it.
// @ ensures !res
func emptyIsNeverGreater(s string) (res bool) {
	return s < ""
}

// NOTE: in a specification you must write strLt(a, b), not a < b: annotations
// are passed through to Viper untranslated. That is the ghost-language gap.
// @ requires strLt(a, b) && strLt(b, c)
// @ ensures  res
func orderIsTransitive(a, b, c string) (res bool) {
	// @raw strLtTrans(a, b, c)
	return a < c
}

// Slicing a string is a subsequence, not a header over memory: a string is
// a value here, so the slice is one too and nothing aliases.
// @ ensures res0 == "ell"
func mid() string { return "hello"[1:4] }

// @ requires 0 <= n && n <= len(s)
// @ ensures  len(res0) == n
func head(s string, n int) string { return s[:n] }

// @ ensures res0 == "ab"
func stable() string {
	s := "abc"
	t := s[0:2]
	s = "zzz"
	_ = s
	return t
}

// `s += t` is concatenation, which Viper spells ++. Its + on sequences is
// something else entirely, so the compound form has to be translated with
// the same care as the plain one.
// @ ensures res0 == "ab"
func appendTo() string {
	s := "a"
	s += "b"
	return s
}
