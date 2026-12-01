package strlemma_pre

// The citation needs both antecedents; strLt(b, c) is not known here.

// @ requires strLt(a, b)
// @ ensures res
func MissingPre(a, b, c string) (res bool) {
	// @ assert strLtTransF(a, b, c)
	return a < c
}
