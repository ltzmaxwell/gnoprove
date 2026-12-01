package arrfld_tuple_bad

type Q struct{ c [2][2]int }

// @ ensures res == 0
func Tup() (res int) {
	var q Q
	i := 0
	i, q.c[i][0] = 1, 5
	return q.c[0][0]
}
