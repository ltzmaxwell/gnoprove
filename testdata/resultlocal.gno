package avl

// A local named `result` is a Viper keyword, declared as result_g. A
// literal capturing it was not given the capture on the base, and its body
// read the enclosing method's local: `undeclared identifier result_g`.

type Box struct{ n int }

/*@
contract Reader(b *Box) bool
  requires acc(b.n, 1/2)
  ensures  acc(b.n, 1/2)
@*/

// @ requires cb is Reader
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func call(b *Box, cb func(*Box) bool) bool {
	return cb(b)
}

// The p/nt/bptree/list shape: a named result, and a local `result` the
// literal reads.
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func capturesResult(b *Box, limit int) (ok bool) {
	result := limit + 1
	ok = call(b, func(x *Box) bool { return x.n < result })
	return ok
}
