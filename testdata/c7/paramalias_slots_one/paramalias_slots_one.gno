package paramalias_slots_one

// @ requires reads(s) && reads(t) && len(s) == 1 && len(t) == 1
// @ requires forall i int :: 0 <= i && i < len(s) ==> owns(s[i])
// @ requires owns(t[0])
// @ ensures result == 1
func F(s, t []int) int {
	s[0] = 1
	t[0] = 2
	return s[0]
}
