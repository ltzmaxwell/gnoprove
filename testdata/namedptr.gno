package namedptr

type T struct{ n int }
type P *T

// A typed-nil P stored in an interface is a non-nil interface: the
// assignment boxes the nil pointer, so x == nil is false. The var-decl
// path must route the named pointer through boxPtr, not store it raw.
// @ ensures !result
func Wrong() bool {
	var p P = nil
	var x any = p
	return x == nil
}

// nil P and nil *P are different dynamic types, so the two interfaces are
// unequal; their nil boxes must not share one name (nilBox_P vs nilBox__P).
// @ ensures !result
func Collide() bool {
	var p P = nil
	var q *P = nil
	var x any = p
	var y any = q
	return x == y
}

func isNil(a any) bool { return a == nil }

// A named pointer passed as an interface argument boxes the same way as the
// var-decl path: the call-argument site of box, not boxTo.
// @ ensures !result
func WrongCall() bool {
	var p P = nil
	return isNil(p)
}

// A named pointer compared against an interface boxes the same way: the
// comparison-operand site of box.
// @ ensures !result
func WrongCmp() bool {
	var p P = nil
	var x any = nil
	return x == p
}
