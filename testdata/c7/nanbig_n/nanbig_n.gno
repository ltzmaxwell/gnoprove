package nanbig_n

// @ ensures res == 1
func F(a [65]float64) (res int) {
	if a != a {
		return 0
	}
	return 1
}

func main() {
	z := 0.0
	var a [65]float64
	a[3] = z / z
	println(F(a))
}
