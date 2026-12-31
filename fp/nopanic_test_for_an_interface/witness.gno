package nopanictestforaninterface

type I interface{ M() int }

// @ nopanic
func F(a any) int {
	if _, ok := a.(I); ok {
		return 1
	}
	return 0
}
