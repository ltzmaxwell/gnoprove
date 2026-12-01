package flitcoll

// @ nopanic
func F(x float64) int {
	if x == 1_0.5 {
		if x != 1.0_5 {
			panic("10.5 is not 1.05")
		}
	}
	return 1
}

func main() {
	println(F(10.5))
}
