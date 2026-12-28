package caal

func F(n int) int {
	n = 7
	// @ assert n == 5
L:
	n++
	if n < 5 {
		goto L
	}
	return n
}
