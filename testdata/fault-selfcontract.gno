package avl

// A contract that names self speaks of a method value's receiver. A named
// function or a literal has no receiver, so supplying one is refused by
// name rather than fitted against a self bound to nothing.

type Counter struct{ n int }

/*@
contract Bump(d int) int
  requires acc(self.n)
  ensures  acc(self.n)
@*/

// @ requires cb is Bump
func apply(cb func(int) int) int {
	return cb(1)
}

func plain(d int) int { return d }

func useNamed() int { return apply(plain) }

func useLit() int { return apply(func(d int) int { return d }) }
