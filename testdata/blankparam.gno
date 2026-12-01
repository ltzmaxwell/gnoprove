package blankparam

// A function literal with a blank parameter: the lifted method still
// needs a name for it, or Viper cannot parse the signature.

func apply(f func(string) bool, s string) bool {
	return f(s)
}

func Always() bool {
	return apply(func(_ string) bool { return true }, "x")
}

func Unnamed() bool {
	var g func(string) bool = func(string) bool { return false }
	return apply(g, "y")
}
