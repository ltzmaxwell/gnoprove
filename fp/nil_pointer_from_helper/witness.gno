package npfhz

type P struct{ X int }

// @ invariant p == nil

var p interface{} = mk()

func mk() *P { return nil }

// @ ensures result == 1
func Look() int {
	if p == nil {
		return 1
	}
	return 0
}
