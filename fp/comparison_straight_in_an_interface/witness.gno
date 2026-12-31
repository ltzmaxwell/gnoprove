package comparisonstraightinaninterface

// F says the dynamic type of any(a == b) is bool.
// @ ensures result == 1
func F(a, b int) int {
	if _, ok := any(a == b).(bool); ok {
		return 1
	}
	return 0
}
