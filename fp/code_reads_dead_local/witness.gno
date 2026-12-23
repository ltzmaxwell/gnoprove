package main

const limit = 58

// The return reads the constant: the block's limit is gone.
//
// @ requires 1 <= n && n <= 4
// @ ensures result == n
func bug(n int) int {
	if n > 0 {
		limit := n
		_ = limit
	}
	return limit
}
