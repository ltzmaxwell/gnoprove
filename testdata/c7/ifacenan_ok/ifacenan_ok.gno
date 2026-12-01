package ifacenan_ok

// @ ensures res == 1
func F(x float64) (res int) {
	var i any = x
	if i != i {
		return 1
	}
	return 1
}

func main() {
	z := 0.0
	println(F(z / z))
}
