package hsn

type In struct{ x int }
type O struct{ in In }

// @ ensures result
func IsNil() bool {
	a := &O{}
	p := &a.in
	return p == nil
}
