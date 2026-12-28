package oswe

// @ invariant Inner(i): i.f == 0
type Inner struct{ f int }

type Outer struct{ In Inner }

// @ requires i != nil
// @ ensures  result == 0
func Look(i *Inner) int { return i.f }
