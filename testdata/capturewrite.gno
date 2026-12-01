package capturewrite

// A literal that writes a captured variable, under every write shape:
// the variable lives in a cell for its whole life and the closure
// captures the cell, so the enclosing function reads what was written.
// The literals have no contract, so nothing here claims their effect.

type Point struct{ x, y int }

func incr() int {
	n := 0
	f := func() {
		n++
	}
	f()
	f()
	return n
}

func decr() int {
	n := 0
	f := func() {
		n--
	}
	f()
	return n
}

func opAssign() int {
	n := 0
	f := func() {
		n += 2
	}
	f()
	return n
}

func fieldWrite() int {
	var p Point
	f := func() {
		p.x++
	}
	f()
	return p.x
}

func fieldOpAssign() int {
	var p Point
	f := func() {
		p.x += 3
	}
	f()
	return p.x
}

func elemWrite() int {
	var a [3]int
	f := func() {
		a[1] = 7
	}
	f()
	return a[1]
}

func elemOpAssign(i int) int {
	if i < 0 || i >= 3 {
		return 0
	}
	var a [3]int
	// The literal knows nothing of i but what it checks itself.
	f := func() {
		if i >= 0 && i < 3 {
			a[i] += 1
		}
	}
	f()
	return a[i]
}

// A literal's own parameter, assigned by a literal nested in it.
func nestedParam() int {
	g := func(k int) int {
		h := func() {
			k++
		}
		h()
		return k
	}
	return g(1)
}

// A ghost statement reads a celled parameter through its cell, and inside
// the literal through the closure; neither needs the literal's effect.
func litParamSpec(k int) int {
	g := func(d int) int {
		x := d
		// @ assert d == x
		h := func() {
			if d < 10 {
				// @ assert d < 10
				d++
			}
		}
		h()
		return d
	}
	return g(k)
}

// An inner block of the literal declares its own n; the n++ after it
// writes the captured one.
func shadowKeep() int {
	n := 0
	f := func() {
		if n < 10 {
			n := 5
			_ = n
		}
		n++
	}
	f()
	return n
}

// A named result the literal writes lives in a cell; a bare return
// returns what the cell holds.
// @ ensures r == 5
func namedRes() (r int) {
	f := func() {
		r++
	}
	f()
	r = 5
	return
}

// A call on one path only: the closure is reopened on both, so the read
// after the if has its capture either way.
func inIf(c bool) int {
	n := 0
	f := func() {
		n++
	}
	if c {
		f()
	}
	f()
	return n
}

// Two literals capture one cell: each env holds a share of it, so both
// fold and both are lent to every call.
func twoLits() int {
	n := 0
	f := func() {
		n++
	}
	g := func() {
		n--
	}
	f()
	g()
	return n
}

/*@
contract Thunk(x int) int
  requires true
  ensures  true
@*/

// @ requires cb is Thunk
func runThunk(cb func(int) int) int {
	return cb(0)
}

// A literal run through a contract shares n with g: g is lent to the call.
func sharedViaContract() int {
	n := 0
	g := func() {
		n--
	}
	r := runThunk(func(x int) int {
		n++
		return x
	})
	_ = g
	_ = r
	return n
}

// The deferred r++ runs after the bare return set r.
// @ ensures r == 2
func bareReturnDefer() (r int) {
	defer func() {
		r++
	}()
	r = 1
	return
}

// The inner n gets a name the user's n_s does not have.
func renameCollides() int {
	n := 0
	f := func() int {
		if n_s := 1; n_s > 0 {
			n := 4
			n_s += n
			// @ assert n_s == 5
			return n_s
		}
		n++
		return n
	}
	return f()
}

// A ghost in a renamed block names the block's own n: g declares it and
// never captures the outer n, which only f writes.
func specRenamed() int {
	n := 0
	f := func() {
		g := func() {
			n := 7
			n++
			// @ assert n == 8
		}
		g()
		n++
	}
	f()
	return n
}

// A literal writes its captured cell in a loop, and the function calls it
// in one: both loops carry the env at the share held before them, and the
// function holds the cell again after.
// @ ensures res0 == 7
func inLoop(k int) int {
	n := 0
	f := func() {
		for j := 0; j < 3; j++ {
			n++
		}
	}
	for i := 0; i < k; i++ {
		f()
	}
	f()
	n = 7
	return n
}

// A cell read before the first call: the pending closure opens for it.
// @ ensures res0 == 0
func readBetween() int {
	n := 0
	f := func() {
		n++
	}
	x := n
	f()
	return x
}

// The result is read before the deferred call runs, which is lent the env.
// @ ensures res0 == 0
func deferredRead() int {
	n := 0
	f := func() {
		n++
	}
	defer f()
	return n
}

type Pair struct {
	arr [2]int
	k   int
}

// The array inside a struct held in a cell keeps its length in the env.
// @ ensures res0 == 0
func structArr() int {
	var p Pair
	f := func() {
		p.arr[1] = 3
	}
	f()
	return p.arr[1] * 0
}

// A literal's loop calls another closure: the call is lent the literal's
// own env, so the loop keeps only its permissions, not its values.
// @ ensures res0 == 2
func litCallsOther(k int) int {
	n := 0
	g := func() { n++ }
	h := func() {
		for i := 0; i < k; i++ {
			g()
		}
	}
	h()
	n = 2
	return n
}
