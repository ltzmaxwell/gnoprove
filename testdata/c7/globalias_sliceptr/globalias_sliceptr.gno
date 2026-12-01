package globalias_sliceptr

type A struct{ n int }

var s1 = []*A{&A{}, &A{}}
var s2 = s1[0:2]

// VM: s2 shares s1's array, so Bump returns 5. Must not verify.
// @ requires owns(s1) && owns(s2) && len(s1) == 2 && len(s2) == 2 && owns(s1[0]) && owns(s2[0]) && owns(s1[0].n) && owns(s2[0].n)
// @ ensures res0 == 0
func Bump() int {
	s2[0].n = 0
	s1[0].n = 5
	return s2[0].n
}
