package f32

// @ nopanic
func F(x float64) int {
	if float64(float32(x)) != x {
		panic("rounded")
	}
	return 1
}

func main() {
	println(F(0.1))
}
