package typeofaloopvariablefromoutside

type P [2]int

// F walks xs and asks for the type of the variable x.
// @ ensures result == 1
func F(xs [1][2]int) int {
	var x P
	for _, x = range xs {
	}
	if _, ok := any(x).(P); ok {
		return 1
	}
	return 0
}
