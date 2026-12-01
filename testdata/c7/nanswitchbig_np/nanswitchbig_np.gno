package nanswitchbig_np

// @ nopanic
func F(a [65]float64) int {
	switch a {
	case a:
		return 1
	}
	panic("nan big array matches no case")
}

func main() {
	z := 0.0
	var a [65]float64
	a[3] = z / z
	println(F(a))
}
