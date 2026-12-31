package num

type N int

func (i *N) Set(n int) { *i = N(n) }
