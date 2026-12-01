// A loop inside a function that holds the globals clause carries that
// clause as an invariant, at the same share, so the body may read and
// write the globals and the function keeps them after the loop.
package globalloop

var (
	latest [3]int
	scores = map[string]int{}
	count  int
)

func ClearLatest() {
	// @ invariant 0 <= i
	for i := range latest {
		latest[i] = 0
	}
}

func SetScore(k string, v int) {
	scores[k] = v
}

func SumScores() int {
	total := 0
	for k := range scores {
		if scores[k] > 0 && scores[k] < 1000 && total < 1000000 {
			total += scores[k]
		}
	}
	return total
}

// @ requires count == 0
// @ ensures  count == 10
func Bump() {
	// @ invariant 0 <= j && j <= 10 && count == j
	for j := 0; j < 10; j++ {
		count++
	}
}

// A range over an array global reads its elements by the loop's index:
// the loop condition bounds it by the global's length.
// @ ensures res0 >= latest[0]
func MaxLatest() (res0 int) {
	m := 0
	// @ invariant i == 0 ==> m == 0
	// @ invariant i > 0 ==> m >= latest[0]
	for i := range latest {
		if latest[i] > m {
			m = latest[i]
		}
	}
	return m
}

func resetCount() { count = 0 }

// A call in the body forgets the globals and hands them back; the index
// is still bounded by the length the clause restates.
// @ ensures latest[0] == 0
func ClearAndReset() {
	// @ invariant i > 0 ==> latest[0] == 0
	for i, v := range latest {
		resetCount()
		if v != 0 {
			latest[i] = 0
		} else {
			latest[i] = v
		}
	}
}
