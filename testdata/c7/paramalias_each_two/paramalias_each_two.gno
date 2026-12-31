package paramalias_each_two

// @ requires reads(s) && reads(t) && len(s) == 1 && len(t) == 1
// @ requires forall i int :: 0 <= i && i < len(s) ==> owns(s[i])
// @ requires forall i int :: 0 <= i && i < len(t) ==> owns(t[i])
// @ ensures result == 1
func F(s, t []int) int {
	s[0] = 1
	t[0] = 2
	return s[0]
}
