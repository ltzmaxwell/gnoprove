package f32lit

// @ nopanic
func F(x float64) int {
	var f float32 = 0.1
	if x == float64(f) {
		if x != 0.1 {
			panic("float32 literal is rounded on the VM")
		}
	}
	return 1
}

func main() {
	var f float32 = 0.1
	println(F(float64(f)))
}
