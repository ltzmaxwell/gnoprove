package nopanicpointerthatpointstoitself

type Q *Q

// @ nopanic
func F() bool {
	var q Q
	q = &q
	return q == nil
}
