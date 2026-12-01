package b

import "math"

type F struct{ X float64 }

func NaN() any { return F{math.NaN()} }

func Fl() any { return math.NaN() }
