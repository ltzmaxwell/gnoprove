package b

import "math"

type F struct{ X float64 }

func (f F) M() {}

func NaN() interface{ M() } { return F{math.NaN()} }
