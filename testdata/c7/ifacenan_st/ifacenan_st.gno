package ifacenan_st

type P struct{ f float64 }

// @ ensures res == 1
func F(x float64) (res int) {
	var i any = P{x}
	if i != i {
		return 0
	}
	return 1
}

func main() {
	z := 0.0
	println(F(z / z))
}
