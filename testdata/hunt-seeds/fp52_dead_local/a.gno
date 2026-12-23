package a

// A block's local hides the constant only inside the block; every claim is false.
const k = 58

// @ requires 1 <= n && n <= 4
// @ ensures result == n
func Return(n int) int {
	if n > 0 {
		k := n
		_ = k
	}
	return k
}

// @ requires 1 <= n && n <= 4
// @ ensures result == 0
func Compare(n int) int {
	if k := n + 1; k > 5 {
		return 1
	}
	if k == 58 {
		return 7
	}
	return 0
}

// @ requires n == 1
// @ ensures result == 1
func MapKey(n int) int {
	for k := n; k < 2; k++ {
	}
	m := map[int]int{k: 5}
	if _, ok := m[2]; ok {
		return 1
	}
	return 0
}

// @ requires n == 1
// @ ensures result == 1
func Case(n int) int {
	for _, k := range []int{n} {
		_ = k
	}
	switch n + 57 {
	case k:
		return 0
	}
	return 1
}

// @ ensures result == 3
func Const(n int) int {
	if n > 0 {
		const k = 3
		_ = k
	}
	return k
}
