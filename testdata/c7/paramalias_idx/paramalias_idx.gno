package paramalias_idx

type A struct{ n int }

// Bump(s, 0, 0) returns 0: the caller picks i == j.
// @ requires ownsAll(s) && len(s) <= cap(s) && 0 <= i && i < len(s) && 0 <= j && j < len(s) && owns(s[i].n) && owns(s[j].n)
// @ ensures res0 == 7
func Bump(s []*A, i, j int) int {
	s[i].n = 7
	s[j].n = 0
	return s[i].n
}
