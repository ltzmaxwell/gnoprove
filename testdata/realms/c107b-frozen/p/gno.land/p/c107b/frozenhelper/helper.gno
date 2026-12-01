package frozenhelper

var count int

// Bump writes this package's variable after init, through its own callee:
// the VM panics.
func Bump() { bump() }

func bump() { count++ }

// Current is this package's state; Touch writes through its receiver.
type Obj struct{ N int }

var Current = &Obj{}

// Touch writes through its receiver: called on Current it writes frozen state.
func (o *Obj) Touch() { o.N = 1 }
