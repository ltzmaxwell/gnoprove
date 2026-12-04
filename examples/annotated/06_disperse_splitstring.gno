// Excerpt from gno.land/r/demo/disperse/util.gno (splitString).
//
// Bug: splitString initializes `pos = 0` and only sets `pos = i` when a non-digit
// is encountered. On an all-digit input (e.g. "100"), `pos` stays 0, returning
// ("", "100") instead of ("100", "").
//
// Run:
//   gnoprove -verify -vacuity examples/annotated/06_disperse_splitstring.gno
package disperse_showcase

// SplitPosBuggy models splitString's split-index calculation on an all-digit
// string of length n > 0 (every byte satisfies '0' <= s[i] && s[i] <= '9').
// Fails `ensures result == len(s)` because pos stays 0.
// @ requires len(s) > 0
// @ requires forall i int :: 0 <= i && i < len(s) ==> '0' <= s[i] && s[i] <= '9'
// @ ensures  result == len(s)
func SplitPosBuggy(s string) int {
	pos := 0
	// @ invariant 0 <= i && i <= len(s)
	// @ invariant pos == 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			pos = i
			break
		}
	}
	return pos
}

// SplitPosFixed initializes `pos = len(s)` so an all-digit string splits at len(s).
// @ requires len(s) > 0
// @ requires forall i int :: 0 <= i && i < len(s) ==> '0' <= s[i] && s[i] <= '9'
// @ ensures  result == len(s)
func SplitPosFixed(s string) int {
	pos := len(s)
	// @ invariant 0 <= i && i <= len(s)
	// @ invariant pos == len(s)
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			pos = i
			break
		}
	}
	return pos
}
