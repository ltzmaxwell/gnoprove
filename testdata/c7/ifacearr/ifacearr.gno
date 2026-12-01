package ifacearr

// @ ensures res == 1
func F(x float64) (res int) {
	var i any = [1]float64{x}
	if i != i {
		return 0
	}
	return 1
}

func main() {
	z := 0.0
	println(F(z / z))
}
