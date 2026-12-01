package nest1

import "x/fnlib2"

var secret int

func Get() int { return secret }

// @ ensures res0 == 0
func Field() int {
	secret = 0
	fnlib2.TakeH(fnlib2.H{F: func() { secret = 1 }})
	return secret
}

// @ ensures res0 == 0
func Slice() int {
	secret = 0
	fnlib2.TakeSlice([]func(){func() { secret = 2 }})
	return secret
}

// @ ensures res0 == 0
func Map() int {
	secret = 0
	fnlib2.TakeMap(map[string]func(){"k": func() { secret = 3 }})
	return secret
}

// @ ensures res0 == 0
func Recv() int {
	r := fnlib2.NewR()
	r.Add(func() { secret = 4 })
	secret = 0
	r.Serve()
	return secret
}

// ViaFunc hands g to the function value f: neither has a static target.
func ViaFunc(f func(), g func()) { f(g) }
