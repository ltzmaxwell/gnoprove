package nan

// @ nopanic
func F(x float64) int {
	if x != x {
		panic("nan")
	}
	return 1
}

func main() {
	z := 0.0
	println(F(z / z))
}
