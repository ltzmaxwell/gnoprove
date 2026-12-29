package fieldnamedresult2

type P struct{ result2, z int }

// @ ensures result == P{result2: 5}
func F() (y P, z int) { return P{z: 5}, 0 }

func G() P {
	y, _ := F()
	return y
}
