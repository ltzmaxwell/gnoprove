package boxkinds

// Each claim is false on the VM (oracle/box runs the honest side).

type T struct{ n int }

func (p *T) String() string { return "t" }

type Stringer interface{ String() string }

// @ ensures !result
func IfaceAssert() bool {
	var x any = &T{n: 1}
	_, ok := x.(Stringer)
	return ok
}

// @ ensures result
func ValPtr() bool {
	var x any = T{n: 1}
	_, ok := x.(*T)
	return ok
}

// @ ensures result
func U64() bool {
	var x any = uint64(1)
	_, ok := x.(int)
	return ok
}

// @ ensures !result
func TypedNilEq() bool {
	var p *T = nil
	var x any = p
	return x == p
}
