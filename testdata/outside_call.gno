// The cases of examples/lean-spike/OutsideCall.md (lean/outside-call): after
// a call that may run outside code only a private object keeps its facts.
// Closure, Handed and Exported are false on the VM and must fail here.
package outsidecall

type Hook interface {
	Ping(cur realm, b *Box, f func(cur realm, n int))
}

type Box struct{ N int }

var (
	hidden  = 100
	written = 100
	Public  = 100
	Ptr     = &Public
)

func Zero(cur realm, p *int) { *p = 7 }

// @ ensures res0 == 100
func Keeps(cur realm, h Hook) (int, int) {
	b := &Box{N: 100}
	h.Ping(cross(cur), nil, nil)
	return b.N, hidden
}

// @ requires written == 100
// @ ensures res0 == 100
func Closure(cur realm, h Hook) int {
	h.Ping(cross(cur), nil, func(cur realm, n int) { written = n })
	return written
}

// @ ensures res0 == 100
func Handed(cur realm, h Hook) int {
	b := &Box{N: 100}
	h.Ping(cross(cur), b, nil)
	return b.N
}

// @ requires Public == 100
// @ ensures res0 == 100
func Exported(cur realm, h Hook) int {
	h.Ping(cross(cur), nil, nil)
	return Public
}
