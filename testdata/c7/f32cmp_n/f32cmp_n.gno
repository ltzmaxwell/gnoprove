package f32cmp_n

// @ ensures res == 1
func F(f float32) (res int) {
	if f == 0.1 {
		if float64(f) != 0.1 {
			return 0
		}
	}
	return 1
}

func main() {
	println(F(0.1))
}
