package flitcoll_n

// @ ensures res == 1
func F(x float64) (res int) {
	if x == 1_0.5 {
		if x != 1.0_5 {
			return 0
		}
	}
	return 1
}

func main() {
	println(F(10.5))
}
