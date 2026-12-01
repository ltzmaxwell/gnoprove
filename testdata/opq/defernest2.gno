package defernest2

import "x/lib"

/*@
contract P1() *lib.T
  requires true
  ensures acc(result.X) && result.X == 1
@*/

// @ requires cb is P1
func useP1(cb func() *lib.T) int { r := cb(); return r.X }

func S4Bad() int {
	return useP1(func() *lib.T { q := &lib.T{}; lib.Keep(q); defer func() { defer lib.Fire(); q.X = 1 }(); return q })
}

// @ ensures acc(res0.X) && res0.X == 1
func TopBad() *lib.T {
	q := &lib.T{}
	lib.Keep(q)
	defer func() { defer lib.Fire(); q.X = 1 }()
	return q
}

// @ ensures acc(res0.X) && res0.X == 7
func TopOk() *lib.T {
	q := &lib.T{}
	lib.Keep(q)
	defer func() { defer lib.Fire(); q.X = 1 }()
	return q
}
