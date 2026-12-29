package lkiv

// @ ensures result2 == 0
func G() (n, r int) {
	n = 5
	return 7, map[int]int{n: 1}[5]
}
