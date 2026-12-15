package early

type Box struct{ v int }

// @ ensures result == 2
func MapCopy() int {
	m := map[string]Box{"k": {v: 1}}
	b := m["k"]
	b.v = 2
	return m["k"].v
}
