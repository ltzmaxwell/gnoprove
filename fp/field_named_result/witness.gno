package fieldnamedresult

type P struct{ result, y int }

// @ ensures z == P{result: 5}
func F() (y int, z P) { return 0, P{y: 5} }

func G() P {
	_, z := F()
	return z
}
