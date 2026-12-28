package oswe

func Bad(o *Outer) { *o = Outer{Inner{9}} }
