// @ invariant ownsAll(g1)
package demo

type I interface{ M() }

var (
	g1    []string
	saved []string
	h     I
)

func sink(s []string) { saved = s }

// @ ensures result == "a"
func Call() string {
	sink([]string{"a"})
	h.M()
	return saved[0]
}
