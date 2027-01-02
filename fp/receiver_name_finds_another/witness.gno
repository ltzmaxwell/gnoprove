// PKGPATH: gno.land/r/rcvother
package rcvother

type N int

type L = N

func (n L) Get() int { return 1 }

// @ ensures result == 5
func N_Get(n N) int { return 5 }

// @ ensures result == 5
func F() int { return N(3).Get() }
