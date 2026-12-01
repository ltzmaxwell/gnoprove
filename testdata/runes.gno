package demo

// A string is its bytes here and UTF-8 is variable-length, so the two
// directions between bytes and code points are carried rather than
// described. runesOf gives a string's code points and stringOf one code
// point's bytes; the only claims are what no encoding can violate.


// string(r) is one code point's bytes: which bytes is not said, that
// there is at least one is.
// @ ensures len(res0) >= 1
func one(r rune) string { return string(r) }

// @ ensures len(res0) >= 1
func fromByte(b byte) string { return string(b) }

// []rune(s) is the code points of s: no more of them than there are bytes.
// @ ensures acc(res) && len(res) <= len(s)
func points(s string) (res []rune) { return []rune(s) }

// A loop over a string's code points, discarding the index.
// @ ensures res0 >= 0
func countPoints(s string) int {
	n := 0
	// @ invariant n <= i_range
	// @ invariant n >= 0
	for _, c := range s {
		if c > 0 {
			n = n + 1
		}
	}
	return n
}

// string([]rune) is the bytes of those code points. Which bytes is not
// described -- the same choice runesOf makes -- so what survives is only
// what no encoding can violate: a code point is at least one byte.
// @ requires accAll(rs)
// @ ensures  accAll(rs) && len(res0) >= len(rs)
func encode(rs []rune) (res0 string) {
	return string(rs)
}
