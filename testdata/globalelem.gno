// An element write into a package-level array or map goes through the
// globals object: the array's field takes the updated sequence, the map's
// object takes the updated map. Neither may be written to an accessor.
package globalelem

var (
	latest [3]int
	scores = map[string]int{}
)

// @ requires 0 <= i && i < 3
// @ ensures latest[i] == v
func SetLatest(i int, v int) {
	latest[i] = v
}

// @ ensures latest[0] == v && latest[1] == old(latest[0])
func Push(v int) {
	latest[1] = latest[0]
	latest[0] = v
}

// @ requires 0 <= i && i < 3
// @ ensures res0 == v
func ReadBack(i int, v int) (res0 int) {
	latest[i] = v
	return latest[i]
}

// @ ensures res0 == v
// @ ensures has(scores, k) && scores[k] == v
func SetScore(k string, v int) (res0 int) {
	scores[k] = v
	return scores[k]
}

var cnt int

// @ ensures cnt == 2
func SetCnt() { cnt = 2 }

// A := of a global's name declares a local: the global is untouched.
// @ requires cnt == 1 && latest[0] == 1
// @ ensures  cnt == 1 && latest[0] == 1 && res0 == 18
func Shadow(x int) (res0 int) {
	cnt := 9
	latest := [3]int{9, 9, 9}
	if x > 0 {
		cnt := 7
		_ = cnt
	}
	return cnt + latest[0]
}
