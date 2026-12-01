package globalias_mapsh_ok

var m1 = map[string]int{}
var m2 = make(map[string]int)

// Two fresh maps are separate objects.
// @ ensures true
// @ ensures res0 == 0
func Bump() int {
	m2["k"] = 0
	m1["k"] = 5
	return m2["k"]
}
