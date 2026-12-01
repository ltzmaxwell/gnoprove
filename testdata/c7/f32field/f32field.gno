package f32field

type P struct{ f float32 }

// @ nopanic
func F(x float64) int {
	p := P{f: 0.1}
	if x == float64(p.f) {
		if x != 0.1 {
			panic("struct field float32 constant is rounded")
		}
	}
	return 1
}

func main() {
	var f float32 = 0.1
	println(F(float64(f)))
}
