package defimath

// @ use "math/defi"

// @ requires amount >= 0 && feeBps >= 0 && feeBps <= 10000
// @ requires fee == bpsFee(amount, feeBps)
// @ ensures  result >= 0 && result <= amount && result + fee == amount
func NetAfterFee(amount, feeBps, fee int64) int64 {
	return amount - fee
}

// @ requires x > 0 && y > 0 && dx >= 0
// @ requires dy == ammSwapOut(x, y, dx)
// @ ensures  result > 0 && result <= y
// @ ensures  x * y <= (x + dx) * result
func ReserveAfterSwap(x, y, dx, dy int64) int64 {
	return y - dy
}
