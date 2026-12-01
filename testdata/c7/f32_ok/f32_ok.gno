package f32_ok

// @ nopanic
func F(x float64) int {
	if float64(float32(x)) != x {
		return 0
	}
	return 1
}

func main() {
	println(F(0.1))
}
