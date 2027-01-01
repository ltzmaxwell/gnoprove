package ruletakenbyamethodofastartvalue

type T struct{}

type I interface{ Get() int }

// @ invariant late == 5
var late int

func init() { late = 5 }

// @ ensures result == 5
func (T) Get() int { return late }

func fi(i I) int { return i.Get() }

var v = fi(T{})
