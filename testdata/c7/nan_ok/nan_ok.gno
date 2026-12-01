package nan_ok

// @ nopanic
func F(x float64) int {
	if x != x {
		return 0
	}
	return 1
}

func main() {
	println(F(0.1))
}
