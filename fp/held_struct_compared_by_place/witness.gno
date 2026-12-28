package hsc

type In struct{ x int }
type O struct{ in In }

// @ ensures !result
func Same() bool {
	a := &O{in: In{1}}
	b := &O{in: In{1}}
	p := &a.in
	p.x = 1
	return a.in == b.in
}
