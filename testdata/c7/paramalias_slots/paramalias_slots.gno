package paramalias_slots

// @ requires ownsAll(s) && ownsAll(t) && len(s) == 1 && len(t) == 2
// @ ensures result == 1
func F(s, t []int) int {
	s[0] = 1
	t[0] = 2
	return s[0]
}
