package b

import "math"

type E struct{ X float64 }

func (e E) Error() string { return "e" }

func New(s string) error { return E{math.NaN()} }
