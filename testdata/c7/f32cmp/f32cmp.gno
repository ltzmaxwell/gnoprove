package f32cmp

// @ nopanic
func F(f float32) int {
	if f == 0.1 {
		if float64(f) != 0.1 {
			panic("0.1 beside a float32 is rounded")
		}
	}
	return 1
}

func main() {
	println(F(0.1))
}
