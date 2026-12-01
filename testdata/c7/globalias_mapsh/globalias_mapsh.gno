package globalias_mapsh

var m1 = map[string]int{}
var m2 = m1

// VM: m2 is m1, so Bump returns 5. Must not verify.
// @ requires owns(m2)
// @ ensures res0 == 0
func Bump() int {
	m2["k"] = 0
	m1["k"] = 5
	return m2["k"]
}
