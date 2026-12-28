// @ invariant ownsAll(g1)
package bindq

type I interface{ M() }

var (
	g1 []string
	h  I
)

// @ ensures result == 1
func Call() int {
	q := 1
	h.M()
	return q
}
