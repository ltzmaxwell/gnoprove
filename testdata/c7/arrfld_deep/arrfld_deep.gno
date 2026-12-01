package arrfld_deep

type Q struct{ c [2][2][2]int }

// @ ensures res == 9
func Deep() (res int) {
	var q Q
	q.c[1][0][1] = 9
	q.c[0][1][1] = 4
	return q.c[1][0][1]
}
