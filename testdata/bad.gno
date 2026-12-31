package bad

import (
	"chain"
	"chain/banker"
	"chain/runtime/unsafe"

	"gno.land/p/moul/addrset/v0"
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/mux/v0"
	"gno.land/p/nt/ownable/v0"
	"gno.land/p/nt/ufmt/v0"
)

// @ use "avl/objects" grc20.Token

// @ use "avl/ledger"

// @ use "grc20/token"

// @ use "chain/banker"

// @ use "bptree/map"

// @ use "addrset/set"

// A deliberately wrong contract, to exercise the error path: max is not
// strictly greater than both arguments.

// @ ensures res > a && res > b
func maxInt8(a, b int8) (res int8) {
	if a > b {
		return a
	}
	return b
}

// The slice appended to is consumed: append may have moved its elements to
// fresh storage, so reading the old header afterwards is refused rather
// than guessed at. This costs a legal Gno program; the alternative is a
// model that cannot see aliasing through spare capacity.
func stale() int {
	var a []int
	a = append(a, 1)
	b := append(a, 2)
	return len(a) + len(b)
}

// break really leaves the loop. If the model dropped it, this contract --
// which says the loop ran all the way to n -- would verify.
// @ requires n >= 10
// @ ensures  res == n
func brokeEarly(n int) (res int) {
	res = 0
	// @ invariant 0 <= i && res == i
	for i := 0; i < n; i = i + 1 {
		if i == 3 {
			break
		}
		res = res + 1
	}
	return res
}

// a, b = b, a is simultaneous. Were it sequential both would end up
// holding b, and this contract -- which says exactly that -- would verify.
// @ ensures res == 0
func swapped(a int, b int) (res int) {
	a, b = b, a
	return a - b
}

// &c.n and c.n are the same location, so claiming the field is untouched
// after a write through the pointer must fail.
type Cell struct{ n int }

// @ requires acc(c.n) && c.n == 1
// @ ensures  acc(c.n) && c.n == 1
func aliased(c *Cell) {
	p := &c.n
	*p = 2
}

// Two slice literals are two slices. Claiming a write through one shows up
// in the other must fail, or slice literals would be sharing memory.
// @ ensures res == 9
func literalsAlias() (res int) {
	a := []int{1}
	b := []int{1}
	a[0] = 9
	return b[0]
}

// Two maps made separately are separate. Claiming a write to one shows up
// in the other must fail, or map allocation would be sharing storage.
// @ ensures res == 7
func mapsShare() (res int) {
	a := make(map[string]int)
	b := make(map[string]int)
	a["k"] = 7
	return b["k"]
}

// Float arithmetic is uninterpreted: it is a function of its arguments and
// nothing else. Commutativity is not available, and claiming it must fail.
// @ ensures res == b + a
func floatCommutes(a float64, b float64) (res float64) {
	return a + b
}

/*@
contract Visitor(c *Cell) bool
  requires acc(c.n, 1/2)
  ensures  acc(c.n, 1/2)
@*/

// @ requires cb is Visitor
// @ requires acc(c.n, 1/2)
// @ ensures  acc(c.n, 1/2)
func visit(c *Cell, cb func(*Cell) bool) bool {
	return cb(c)
}

// A closure's write to a captured variable is not lost to a copy, so
// claiming the variable is untouched after the callback ran must fail.
// @ requires acc(c.n, 1/2)
// @ ensures  acc(c.n, 1/2) && res == 0
func captureUntouched(c *Cell) (res int) {
	total := 0
	visit(c, func(x *Cell) bool {
		total = total + 1
		return true
	})
	return total
}

// Nothing says which bytes a code point encodes to, so claiming a rune is
// one byte must fail: that is true only below 0x80.
// @ ensures len(res) == 1
func oneByte(r rune) (res string) {
	return string(r)
}

// A counter that refuses to wrap does not advance at its maximum, so
// claiming it always advances must fail.
type Ctr uint64

const ctrMax Ctr = 1<<64 - 1

// @ requires acc(c)
// @ ensures  acc(c) && *c == old(*c) + 1
func alwaysAdvances(c *Ctr) {
	if *c == ctrMax {
		return
	}
	*c++
}

// Adding nothing to a collector does not grow it, so claiming it always
// grows must fail.
type Bag struct{ items []int }

// @ requires accAll(b.items)
// @ ensures  accAll(b.items) && len(b.items) == old(len(b.items)) + 1
func alwaysGrows(b *Bag, n int, add bool) {
	if !add {
		return
	}
	b.items = append(b.items, n)
}

// The deferred body runs at the exit, not at the defer, so it sees the
// later value. Claiming it saw the earlier one must fail.
type Late struct{ n int }

// @ requires acc(l.n)
// @ ensures  acc(l.n) && l.n == 3
func deferSeesTheEnd(l *Late) {
	l.n = 1
	defer func() { l.n = l.n + 2 }()
	l.n = 9
}

// A type assertion to a type from another package gets a tag of its own,
// not a promise. Claiming the value must be of that type must fail.
// @ ensures res0
func assertionIsNotAPromise(v any) bool {
	_, ok := v.(*Late)
	return ok
}

// v, ok := m[k] says which of the two happened. Claiming the key is
// always there must fail.
// @ requires acc(m)
// @ ensures  acc(m) && res0
func keyIsNotAlwaysThere(m map[string]int, k string) bool {
	_, ok := m[k]
	return ok
}

// Falling through runs the next clause too, so claiming only the matched
// clause ran must fail.
// @ ensures res0 == 1
func fallthroughRunsBoth() int {
	n := 0
	switch 1 {
	case 1:
		n = n + 1
		fallthrough
	case 2:
		n = n + 2
	}
	return n
}

// The jump really skips what is between. Claiming the skipped statement
// ran -- 4 rather than 3 -- must fail.
// @ ensures res0 == 4
func gotoReallySkips() int {
	n := 0
	goto done
	n = n + 1
done:
	n = n + 3
	return n
}

// string([]rune) is not described byte for byte, so claiming the result
// is exactly as long as the slice must fail: a code point can be more
// than one byte.
// @ requires accAll(rs)
// @ ensures  accAll(rs) && len(res0) == len(rs)
func encodingIsNotOneToOne(rs []rune) (res0 string) {
	return string(rs)
}

// Half the permission is enough to read and not enough to write, so a
// method given only half cannot promise the field changed.
type Guarded struct{ n int }

// @ requires acc(g.n, 1/2)
// @ ensures  acc(g.n, 1/2) && res0 == g.n && g.n == old(g.n) + 1
func halfCannotWrite(g *Guarded) (res0 int) {
	return g.n
}

// The slice and the array field are the same memory, so a write through
// one is visible in the other. Claiming the field kept its old value
// must fail.
type Shared struct{ arr [4]uint64 }

// @ requires accAll(s.arr) && len(s.arr) == 4 && s.arr[0] == 1
// @ ensures  accAll(s.arr) && len(s.arr) == 4 && s.arr[0] == 1
func sliceSharesTheBuffer(s *Shared) {
	v := s.arr[:]
	v[0] = 2
}

// The authorization property has to be earned by the check that makes
// it true. A transfer that never looks at who called must not be able
// to claim that a caller who is not the owner leaves the owner alone.
type Held struct{ owner address }

// @ use "std/realm"
// @ requires acc(h.owner)
// @ ensures  acc(h.owner)
// @ ensures  rlm.Previous().Address() != old(h.owner) ==> h.owner == old(h.owner)
func takesWithoutAsking(h *Held, rlm realm, newOwner address) {
	h.owner = newOwner
}

// A call through an interface can come back in. grc20.Teller holds
// whatever realm registered the token, and that realm can call the
// exported Credit below while this call is in flight -- so a claim
// that the total survived the call must not be provable.
type Vault struct{ total int64 }

// @ requires acc(v.total)
// @ ensures  acc(v.total)
func (v *Vault) Credit(amount int64) { v.total = v.total + amount }

// @ requires acc(v.total)
// @ ensures  acc(v.total) && v.total == old(v.total)
func (v *Vault) Payout(_ int, rlm realm, token grc20.Teller, to address, amount int64) error {
	return token.Transfer(0, rlm, to, amount)
}

// A share is forgotten too, under any name: the callee can hand this
// very vault to Credit, whatever the receiver here is called.
// @ requires acc(w.total, 1/2)
// @ ensures  acc(w.total, 1/2) && w.total == old(w.total)
func (w *Vault) partialShare(_ int, rlm realm, token grc20.Teller, to address, amount int64) error {
	return token.Transfer(0, rlm, to, amount)
}

// Two quarters are a half: forgetting one leaves the other, and the value.
// @ requires acc(v.total, 1/4) && acc(v.total, 1/4)
// @ ensures  acc(v.total, 1/4) && acc(v.total, 1/4) && v.total == old(v.total)
func (v *Vault) partialShareSplit(_ int, rlm realm, token grc20.Teller, to address, amount int64) error {
	return token.Transfer(0, rlm, to, amount)
}

/*@
predicate VaultInv(v *Vault) { acc(v.total) }

pure func VaultTotal(v *Vault) int64
  requires acc(VaultInv(v), wildcard)
{ unfolding acc(VaultInv(v), wildcard) in v.total }
@*/

// A share of a predicate covers the field Credit writes.
// @ requires acc(VaultInv(v), 1/2)
// @ ensures  acc(VaultInv(v), 1/2) && VaultTotal(v) == old(VaultTotal(v))
func (v *Vault) partialShareFolded(_ int, rlm realm, token grc20.Teller, to address, amount int64) error {
	return token.Transfer(0, rlm, to, amount)
}

// The VM wraps: at MaxInt64, a + 1 is MinInt64. A claim true over the
// integers and false at the bound must not be provable.
// @ ensures res0 > a
func incBound(a int64) int64 { return a + 1 }

// ^ flips the bits of its own width: for a uint8 5 it is 250, for a
// uint16 5 it is 65530, so the two are not equal.
// @ ensures res
func notWidth(a uint8) (res bool) { return uint16(^a) == ^uint16(a) }

// Unsigned and signed complements differ: ^uint8(5) is 250, ^int8(5) is -6.
// @ requires a < 100
// @ ensures res
func notSigned(a uint8) (res bool) { return int(^a) == int(^int8(a)) }

// A literal that assigns its parameter works on a copy; a ghost statement
// after the write reads the copy, so the stale value must not be provable.
func litStale() int {
	g := func(d int) int {
		if d != 5 {
			return 0
		}
		d = 0
		// @ assert d == 5
		return d
	}
	return g(5)
}

// A short constant's bytes are stated, so a wrong one must not be provable.
// @ ensures res0 == "ac"
func shortLit() string { return "ab" }

// A literal held in a local writes the captured n; the call goes to a stub
// that knows nothing of it, so the captures come back unknown. Gno returns
// 2: claiming n never moved must not be provable.
// @ ensures res0 == 0
func staleCapture() (res0 int) {
	n := 0
	f := func() { n++ }
	f()
	f()
	return n
}

// The literal writes the box its address was taken for, so Gno returns 1:
// the stale value a copy of the struct in the environment would keep must
// not be provable.
type captureBox struct{ n int }

// @ ensures res0 == 0
func captureBoxedWrong() (res0 int) {
	var c captureBox
	pc := &c
	f := func() { c.n = 1 }
	f()
	return pc.n
}

// A whole-struct assignment in the enclosing function must write the box
// the literal already captured, not rebind it. Gno returns 5, so the old
// box's 1 must not be provable.
// @ ensures res0 == 1
func splitBoxNewWrong() (res0 int) {
	var c captureBox
	pc := &c
	_ = pc
	f := func() { c.n = 5 }
	c = captureBox{n: 1}
	f()
	res0 = c.n
	return
}

// The same rebind shape in a deferred literal, which is translated in
// place. Gno returns 5, so claiming 0 must fail.
// @ ensures res0 == 0
func deferWholeAssign() (res0 int) {
	var c captureBox
	pc := &c
	defer func() {
		c = captureBox{n: 5}
		res0 = pc.n
	}()
	return
}

// A celled parameter read by a ghost statement after the literal wrote it:
// Gno has d == x + 1 here, so claiming d == x must fail.
func litParamStale(k int) int {
	g := func(d int) int {
		x := d
		h := func() { d++ }
		h()
		// @ assert d == x
		return d
	}
	return g(k)
}

// The call goes through an alias of the literal; Gno returns 1.
// @ ensures res0 == 0
func aliasCall() (res0 int) {
	n := 0
	f := func() { n++ }
	g := f
	g()
	return n
}

// The call goes through another literal that calls the first; Gno returns 1.
// @ ensures res0 == 0
func viaInner() (res0 int) {
	n := 0
	f := func() { n++ }
	g := func() { f() }
	g()
	return n
}

// The literal declares its own n in an inner block, but n++ after the block
// is the outer n; Gno returns 1.
// @ ensures res0 == 0
func shadowCapture() (res0 int) {
	n := 0
	f := func() {
		if true {
			n := 5
			_ = n
		}
		n++
	}
	f()
	return n
}

// A literal's array value goes into the sliced field's buffer; Go has
// v[0] there, so claiming a zero must fail.
// @ requires len(v) == 4 && v[0] == 5
// @ ensures  accAll(res0.arr) && len(res0.arr) == 4
// @ ensures  res0.arr[0] == 0
func litArrZero(v [4]uint64) (res0 *Shared) {
	return &Shared{arr: v}
}

// Copying a heap-held struct copies its sliced array's elements; Go has
// 5 in the copy, so claiming a zero must fail.
type Cbuf struct{ arr [4]uint64 }

// @ requires accAll(b.arr) && len(b.arr) == 4
// @ ensures  accAll(b.arr) && len(b.arr) == 4
func (b *Cbuf) Touch() {
	s := b.arr[:]
	s[0] = 1
}

type Cpair struct {
	a Cbuf
	b Cbuf
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 4
// @ requires accAll(p.b.arr) && len(p.b.arr) == 4
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.a.arr) && accAll(p.b.arr)
func touchBoth(p *Cpair) {
	p.a.Touch()
	p.b.Touch()
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 4 && p.a.arr[0] == 5
// @ requires accAll(p.b.arr) && len(p.b.arr) == 4
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.b.arr) && len(p.b.arr) == 4
// @ ensures  p.b.arr[0] == 0
func fromRefZero(p *Cpair) {
	p.b = p.a
}

// The copy writes into p.b's buffer: the slice taken before it reads 5.
// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 4 && p.a.arr[0] == 5
// @ requires accAll(p.b.arr) && len(p.b.arr) == 4 && p.b.arr[0] == 7
// @ ensures  res0 == 7
func staleSliceWrong(p *Cpair) (res0 uint64) {
	s := p.b.arr[:]
	p.b = p.a
	return s[0]
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 4 && p.a.arr[0] == 5
// @ requires accAll(p.b.arr) && len(p.b.arr) == 4 && p.b.arr[0] == 7
// @ ensures  res0 == 7
func addrThenCopyWrong(p *Cpair) (res0 uint64) {
	r := &p.b
	p.b = p.a
	return r.arr[0]
}

type Sc struct{ n int }

// @ requires acc(c.n) && c.n < 1000
// @ ensures  acc(c.n)
func (c *Sc) Bump() { c.n = c.n + 1 }

type ScPair struct {
	a Sc
	b Sc
}

// @ requires acc(p.a) && acc(p.b) && acc(p.a.n) && acc(p.b.n) && p.a.n < 1000 && p.b.n < 1000
// @ ensures  acc(p.a) && acc(p.b) && acc(p.a.n) && acc(p.b.n)
func bumpBoth(p *ScPair) {
	p.a.Bump()
	p.b.Bump()
}

// The pointer taken before the copy sees a's n, 5, not 7.
// @ requires acc(p.a) && acc(p.b) && acc(p.a.n) && acc(p.b.n) && p.a.n == 5 && p.b.n == 7
// @ ensures  res0 == 7
func addrThenCopyScalar(p *ScPair) (res0 int) {
	r := &p.b
	p.b = p.a
	return r.n
}

// The same copy over strings: the copy holds "x" at 0, not "y".
type Sbuf struct{ arr [2]string }

// @ requires accAll(b.arr) && len(b.arr) == 2
// @ ensures  accAll(b.arr) && len(b.arr) == 2
func (b *Sbuf) Touch() {
	s := b.arr[:]
	s[1] = "t"
}

type Spair struct {
	a Sbuf
	b Sbuf
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 2
// @ requires accAll(p.b.arr) && len(p.b.arr) == 2
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.a.arr) && accAll(p.b.arr)
func touchStrs(p *Spair) {
	p.a.Touch()
	p.b.Touch()
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 2
// @ requires p.a.arr[0] == "x" && p.a.arr[1] == "y" && accAll(p.b.arr) && len(p.b.arr) == 2
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.b.arr) && len(p.b.arr) == 2
// @ ensures  p.b.arr[0] == "y"
func elemTypeWrong(p *Spair) {
	p.b = p.a
}

type Tick struct{ n int }

// @ requires acc(m.n) && m.n < 1000
// @ ensures  acc(m.n) && m.n == old(m.n) + 1
func (m *Tick) Done() {
	m.n = m.n + 1
}

// The deferred receiver is a, read at the defer; claiming b ran it must fail.
// @ requires acc(a.n) && acc(b.n) && a.n < 1000 && b.n < 1000
// @ ensures  acc(a.n) && acc(b.n)
// @ ensures  b.n == old(b.n) + 1
func deferLate(a *Tick, b *Tick) {
	r := a
	defer r.Done()
	r = b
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

// The literal run through a contract shares n with g; Gno returns 1.
// @ ensures res0 == 0
func sharedViaContract() (res0 int) {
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
	res0 = n
	return res0
}

// The deferred r++ runs after the bare return; Gno returns 2.
// @ ensures r == 1
func bareReturnDefer() (r int) {
	defer func() {
		r++
	}()
	r = 1
	return
}

// The inner n is renamed apart from the user's own n_s; Gno has n_s == 5.
func renameCollides() int {
	n := 0
	f := func() int {
		if n_s := 1; n_s > 0 {
			n := 4
			n_s += n
			// @ assert n_s == 8
			return n_s
		}
		n++
		return n
	}
	return f()
}

// The ghost names the inner n, which is 6 there.
func specNotRenamed() int {
	n := 0
	f := func() {
		if n < 10 {
			n := 5
			n++
			// @ assert n == 0
		}
	}
	f()
	return n
}

// Inner-block n is its own variable in a plain function too: Go gives 1.
// @ ensures res0 == 6
func shadowPlain(c bool) int {
	n := 0
	if true {
		n := 5
		_ = n
	}
	n++
	return n
}

// A two-result call through a function value runs the literal: Go gives 1.
// @ ensures res0 == 0
func multiStale() int {
	n := 0
	f := func() (int, int) {
		n++
		return 1, 2
	}
	a, b := f()
	_, _ = a, b
	return n
}

// After a non-empty range i is the last index, len(xs)-1.
// @ requires acc(xs, 1/2) && len(xs) > 0
// @ ensures acc(xs, 1/2) && res0 == len(xs)
func rangeEnd(xs []int) int {
	i := 0
	// @ invariant acc(xs, 1/2) && len(xs) > 0 && i_range <= len(xs)
	// @ invariant i_range > 0 ==> i == i_range - 1
	for i = range xs {
	}
	return i
}

/*@
contract Above(a int) int
  requires a >= 0 && a < 100
  ensures  result > a

contract Bracket(s string) string
  requires true
  ensures  len(result) == len(s) + 2
@*/

// @ requires cb is Above
// @ requires a >= 0 && a < 100
func runAbove(cb func(int) int, a int) int {
	return cb(a)
}

// @ requires cb is Bracket
func runBracket(cb func(string) string, s string) string {
	return cb(s)
}

// Its ensures does not give Above's: res0 may equal a.
// @ requires a >= 0
// @ ensures  res0 >= a
func fitWrongFn(a int) int { return a }

func useWrongFn() int { return runAbove(fitWrongFn, 5) }

// It needs a > 0 where Above grants a >= 0.
// @ requires a > 0 && a < 1000
// @ ensures  res0 == a + 1
func fitWrongPre(a int) int { return a + 1 }

func useWrongPre() int { return runAbove(fitWrongPre, 5) }

// No contract, and one byte short of Bracket's ensures.
func fitPlainWrong(s string) string { return s + ">" }

func usePlainWrong() string { return runBracket(fitPlainWrong, "x") }

// Through a local: h is aliasWrong, and the slot it reaches is fitted.
// @ ensures res0 == a
func aliasWrong(a int) int { return a }

func useAliasWrong() int {
	h := aliasWrong
	return runAbove(h, 5)
}

type Half struct{ n int }

/*@
contract ReadHalf(d int) int
  requires acc(self.n, 1/2)
  ensures  acc(self.n, 1/2)
@*/

// @ requires cb is ReadHalf
func runHalf(cb func(int) int) int {
	return cb(1)
}

// It writes n, and ReadHalf grants only half of it: its fit fails.
// @ requires acc(h.n)
// @ ensures  acc(h.n)
func (h *Half) fitMethodPerm(d int) int {
	h.n = d
	return d
}

// @ requires acc(h.n)
// @ ensures  acc(h.n)
func useMethodPerm(h *Half) int { return runHalf(h.fitMethodPerm) }

/*@
contract SelfAndArg(d int) int
  requires acc(self.n, 1/2)
  requires d > 0
  ensures  acc(self.n, 1/2)
  ensures  result > 0
@*/

// SelfAndArg's d > 0 reaches its call, beside the clause on self: cb(-1) fails.
// @ requires cb is SelfAndArg
// @ ensures  res0 > 0
func applyNeg(cb func(int) int) int {
	return cb(-1)
}

// Slots: each store shape owes its own fit, and each of these fails it --
// res0 may equal a, where Above promises more.
type aboveBox struct {
	// @ slot Above
	cb func(int) int
}

// @ slot Above
var aboveHook func(int) int

// @ ensures res0 >= a
func slotWrongAssign(a int) int { return a }

// @ ensures res0 >= a
func slotWrongLit(a int) int { return a }

// @ ensures res0 >= a
func slotWrongVar(a int) int { return a }

// @ requires acc(b.cb)
// @ ensures  acc(b.cb)
func storeAssign(b *aboveBox) { b.cb = slotWrongAssign }

func storeLit() *aboveBox { return &aboveBox{cb: slotWrongLit} }

func storeVar() { aboveHook = slotWrongVar }

var ghostLatest [3]int

// The ghost language reads the global's element: it is v, not v + 1.
// @ requires 0 <= i && i < 3
// @ ensures  ghostLatest[i] == v + 1
func ghostIndexWrong(i int, v int) {
	ghostLatest[i] = v
}

/*@
contract Nudge(d int)
  requires d >= 0
  ensures  d > 0
@*/

// @ requires cb is Nudge
func runNudge(cb func(int)) {
	cb(0)
}

// A contract with no result still has its clauses checked: d may be 0.
func noResultContractWrong(d int) {}

func useNudge() { runNudge(noResultContractWrong) }

var shadowCnt int
var shadowLatest [3]int

func writeShadowed() {
	shadowCnt = 2
	shadowLatest[1] = 2
}

// The := declares a local; the global keeps 1.
// @ requires shadowCnt == 1
// @ ensures  shadowCnt == 9
func shadowIntWrong() {
	shadowCnt := 9
	_ = shadowCnt
}

// @ requires shadowLatest[0] == 1
// @ ensures  shadowLatest[0] == 9
func shadowArrWrong() {
	shadowLatest := [3]int{9, 9, 9}
	_ = shadowLatest
}

// @ requires shadowCnt == 1
// @ ensures  shadowCnt == 9
func shadowIfWrong(x int) {
	if x > 0 {
		shadowCnt := 9
		_ = shadowCnt
	}
}

type Zarr struct{ a [4]int }

// An array field's zero has the array's length: four zeroes, never empty.
// @ ensures acc(res.a) && len(res.a) == 0
func arrayZeroWrong() (res *Zarr) { return &Zarr{} }

// A call in a loop reaches the cell through the loop's invariant: Gno
// returns k for k >= 0, so claiming n never moved must not be provable.
// @ ensures res0 == 0
func inLoopStale(k int) int {
	n := 0
	f := func() { n++ }
	for i := 0; i < k; i++ {
		f()
	}
	return n
}

// The read before the call opens the closure; the call still moves n,
// and Gno returns 1.
// @ ensures res0 == 0
func readBetweenStale() int {
	n := 0
	f := func() { n++ }
	x := n
	f()
	return n - x
}

// The deferred call runs after the bare return set r: Gno returns 2.
// @ ensures r == 1
func deferredStale() (r int) {
	f := func() { r++ }
	defer f()
	r = 1
	return
}

type ArrPair struct {
	arr [2]int
	k   int
}

// The array's length lets the read through; its value is the literal's,
// and Gno returns 3.
// @ ensures res0 == 0
func structArrLen() int {
	var p ArrPair
	f := func() { p.arr[1] = 3 }
	f()
	return p.arr[1]
}

// A slot-to-slot copy moves the env: one closure has one env, so the two
// slots cannot each hold it.
// @ requires acc(s.cb) && acc(t.cb)
// @ ensures  acc(s.cb) && acc(t.cb)
func slotMoveBoth(s, t *aboveBox) {
	s.cb = t.cb
}

// Locals named res0 and res1 are not the results: Gno returns (2, 1).
// @ ensures res1 == 2
func resZeroWrong() (int, int) {
	res0 := 1
	res1 := 2
	return res1, res0
}

// The parameter hides the global: writing it leaves the global at 1.
// @raw requires acc(globals().glob_shadowCnt) && globals().glob_shadowCnt == 1
// @raw ensures  acc(globals().glob_shadowCnt) && globals().glob_shadowCnt == 2
func shadowGlobalWrite(shadowCnt int) {
	shadowCnt++
}

// A type invariant every exported method on the receiver owes: Mint raises
// the total and adds to no balance, so its exit must fail on the sum, with
// the permission to state it granted by the tool, not missing.
// @ invariant treeInvWrong(l): l.total == sum(l.bals)
type treeInvWrong struct {
	total int64
	bals  avl.Tree
}

func (l *treeInvWrong) Has(k string) bool { return l.bals.Has(k) }

// @ requires n > 0 && l.total+n <= 9223372036854775807
func (l *treeInvWrong) Mint(n int64) { l.total += n }

// The binder is r, and ibLimit is the package's own: renaming the global
// along with the binder made this `r.max >= r.max`, which nothing breaks.
// Bump raises r.max past the limit, so it must FAIL.
type ibCfg struct{ max, min int }

var ibLimit = ibCfg{max: 10}

// @ invariant invGlobalBinder(r): ibLimit.max >= r.max
type invGlobalBinder struct{ max int }

// @ requires r.max < 1000
func (r *invGlobalBinder) Bump() { r.max = r.max + 100 }

// Every exported entry that returns or receives an invU owes its invariant,
// not only its methods: NewU returns one breaking it, Break leaves one broken.
// @ invariant invU(u): u.k >= 0
type invU struct{ k int }

// @ ensures acc(res0.k)
func NewU() *invU { return &invU{k: -5} }

// @ requires acc(u.k)
// @ ensures  acc(u.k)
func Break(u *invU) { u.k = -1 }

// @ ensures res0 >= 0
func (u *invU) Get() int { return u.k }

// A call that may re-enter owes the receiver's invariant, since the entry
// it re-enters through assumes it, and gets it back after: Run breaks it
// across the call and must FAIL at the call, not at its exit.
// @ invariant invRun(r): r.left >= 0
type invRun struct{ left int }

// @ requires r.left < 1000
func (r *invRun) Inc() { r.left = r.left + 1 }

func (r *invRun) Run(cb func()) bool {
	r.left = -1
	cb()
	r.left = 0
	return true
}

// A pointer receiver may be nil: IsNil is provable neither way.
type nilRecvWrong struct{ n int }

// @ ensures !res0
func (r *nilRecvWrong) IsNil() bool { return r == nil }

type nilRecvWrong2 struct{ n int }

// @ ensures res0
func (r *nilRecvWrong2) IsNil() bool { return r == nil }

// A function whose value escapes is proved as an entry. escapeWrong breaks
// the package invariant and is handed to a router: it must FAIL on the
// invariant at its exit (on the base it was refused).
// @ invariant escN >= 0
var escN int

func escapeWrong(res *mux.ResponseWriter, req *mux.Request) { escN = -1 }

func EscapeRoute(path string) string {
	router := mux.NewRouter()
	router.HandleFunc("", escapeWrong)
	return router.Render(path)
}

// escapeBetweenWrong escapes too, so it assumes the invariant. It breaks it
// across a call through a stored handler, which may re-enter an entry that
// assumes it: it must FAIL at that call, though it restores it after.
var escHandlers = map[string]func(string){}

func escapeBetweenWrong(name string) {
	h, ok := escHandlers[name]
	if !ok {
		return
	}
	escN = -1
	h(name)
	escN = 0
}

func EscapeRegister(name string) { escHandlers[name] = escapeBetweenWrong }

// A function of this package escaped into mux (EscapeRoute), so any call
// into mux may run it: escapeStaticWrong breaks the invariant across one
// and must FAIL at that call, though it restores it after.
func escapeStaticWrong(r *mux.Router) string {
	escN = -1
	out := r.Render("x")
	escN = 0
	return out
}

// A closure with a re-entering call assumes the invariant, so the call of
// the closure owes it: escapeClosureWrong breaks it across that call and
// must FAIL there.
func escapeClosureWrong(name string) {
	h, ok := escHandlers[name]
	if !ok {
		return
	}
	run := func() { h(name) }
	escN = -1
	run()
	escN = 0
}

// fix-like values reach mux through a slice: mux is escaped into, so a
// call into it may re-enter; escapeRouteWrong breaks the invariant across
// router.Render and must FAIL there.
func escapeRouteWrong(path string) string {
	router := mux.NewRouter()
	hs := []mux.HandlerFunc{}
	hs = append(hs, escapeWrong)
	router.HandleFunc("", hs[0])
	escN = -1
	out := router.Render(path)
	escN = 0
	return out
}

/*@
contract EscThunk()
@*/

// @ requires cb is EscThunk
func runEscThunk(cb func()) { cb() }

// A literal fitted to EscThunk re-enters, so every call through EscThunk
// does: runEscThunk owes the invariant, and escapeContractWrong, which
// breaks it across that call, must FAIL at it.
func escapeContractWrong(name string) {
	h, ok := escHandlers[name]
	if !ok {
		return
	}
	escN = -1
	runEscThunk(func() { h(name) })
	escN = 0
}

type escS struct{ n int }

func (s escS) String() string { return "" }

// ufmt may call String through an interface it declares, so the Sprintf
// call re-enters: escapeStringerWrong breaks the invariant across it and
// must FAIL there.
func escapeStringerWrong() string {
	escN = -1
	out := ufmt.Sprintf("%s", escS{n: 1})
	escN = 0
	return out
}

/*@
contract EscOuter()
contract EscInner()
@*/

// @ requires cb is EscInner
func runEscInner(cb func()) { cb() }

// @ requires cb is EscOuter
func runEscOuter(cb func()) { cb() }

func escInnerHandler() {
	h, ok := escHandlers["x"]
	if ok {
		h("x")
	}
}

// A literal fitted to EscOuter reaches a handler only through EscInner:
// re-entering is transitive, so escapeNestedWrong must FAIL at runEscOuter.
func escapeNestedWrong() {
	escN = -1
	runEscOuter(func() { runEscInner(escInnerHandler) })
	escN = 0
}

// Elided &T{} elements are distinct objects, so the write to the first is
// not seen through the second.
type skPoint struct{ x int }

type skAlias = skPoint

// @ ensures res0 == 5
func structKindWrong() int {
	s := []*skPoint{{x: 1}, {x: 1}}
	s[0].x = 5
	return s[1].x
}

// A value of an alias type is copied, as the struct it names is.
// @ ensures res0 == 7
func structKindAliasWrong(p skAlias) int {
	q := p
	q.x = 7
	return p.x
}

// A tree of *grc20.Token objects: another package declares Token, so the
// model holds it opaque. A claim about a field of it is an uninterpreted
// read, which nothing describes, so the proof must fail naming the field.
var tokenReg avl.Tree

// @ requires has(tokenReg, "x")
// @ ensures tok.name == ""
func opaqueFieldWrong(tok *grc20.Token) { _ = tok }

// A field read through an opaque pointer is a fresh unknown at every site,
// so no fact about it survives the call: the owner may change it between
// transactions. The same claim the method-call negative makes, for a field.
// @ requires has(tokenReg, "x")
// @ ensures tok.name == old(tok.name)
func opaqueFieldStateWrong(tok *grc20.Token) { _ = tok }

// A method call through an opaque pointer returns a fresh unknown every
// time, so no fact about the token's state survives the call.
// @ requires has(tokenReg, "x")
// @ ensures tok.GetName() == old(tok.GetName())
func opaqueStateWrong(tok *grc20.Token) {
	_ = tok.GetName()
}

// Set of a nil pointer fails the model's value != nil: the tree would hold
// a nil object, so claiming it never does fails at the exit.
// @ requires has(tokenReg, "x")
// @ ensures obj(tokenReg, key) != nil
func opaqueNilWrong(key string) {
	var tok *grc20.Token
	tokenReg.Set(key, tok)
}

// One token under two keys fails keyOf at the method's exit.
// @ requires has(tokenReg, "x")
func opaqueTwoKeys(key string, tok *grc20.Token) {
	if tok == nil {
		panic("nil token")
	}
	tokenReg.Set(key, tok)
	tokenReg.Set(key+"x", tok)
}

// A sliced local array and its slice are one memory: the write is seen.
// @ ensures res == 0
func badStale() (res uint64) {
	var a [2]uint64
	s := a[:]
	s[0] = 1
	res = a[0]
	return
}

// A copy taken before the write keeps the old elements.
// @ ensures res == 1
func badCopy() (res uint64) {
	var a [2]uint64
	b := a
	s := a[:]
	s[0] = 1
	res = b[0]
	return
}

// Two arrays are two buffers.
// @ ensures res == 1
func badAlias() (res uint64) {
	var a [2]uint64
	var b [2]uint64
	s := a[:]
	s[0] = 1
	res = b[0]
	return
}

var badG uint64

// @ requires acc(p)
// @ ensures  acc(p) && *p == v
func setBad(p *uint64, v uint64) {
	*p = v
}

// The store through &badG lands in its cell.
// @ ensures badG == 0
func badGlobal() {
	setBad(&badG, 7)
}

// @ ensures len(res0) == 4 && res0[0] == 9
func badFour() ([4]int, int) { return [4]int{9, 9, 9, 9}, 3 }

// `a, x := badFour()` with a held by s: the VM makes a new a. Refused.
// @ ensures res == 1
func redefineAliasWrong() (res int) {
	var a [4]int
	s := a[:]
	s[0] = 1
	a, x := badFour()
	_ = x
	res = s[0]
	return
}

type badP struct{ n int }

// @ ensures res0.n == 9
func badPP() (badP, int) { return badP{n: 9}, 9 }

// `st, y := badPP()` with st held by q: the VM makes a new st. Refused.
// @ ensures res == 1
func redefineBoxWrong() (res int) {
	st := badP{n: 1}
	q := &st
	st, y := badPP()
	_ = y
	res = q.n
	return
}

// A call through a function value may run the literal: the buffer it holds
// comes back unknown, so the slice cannot be promised its old 0.
// @ ensures res == 0
func capturedWrong() (res int) {
	var a [2]int
	f := func() { a[0] = 5 }
	s := a[:]
	f()
	res = s[0]
	return
}

// The same for an addressed struct's box: q.n may be 3.
// @ ensures res == 1
func capturedBoxWrong() (res int) {
	st := badP{n: 1}
	q := &st
	f := func() { st.n = 3 }
	f()
	res = q.n
	return
}

// The readable forms fail where the clause they stand for fails. An
// objects-tree for each, false of the object held under "x".
// @ requires held(tokenReg, "x")
// @ ensures  for each o in tokenReg: o == nil
func sugarTreeWrong(key string) { _ = key }

// A ledger for each: nothing says every balance is zero.
// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t))
// @ ensures  for each b in t: b == 0
func sugarLedgerWrong(t *avl.Tree) { _ = t }

// A slice for each, false at the element the body wrote.
// @ requires ownsAll(s) && len(s) > 0
// @ ensures  ownsAll(s)
// @ raw ensures s.slice_len <= s.slice_cap
// @ ensures  for each x in s: x == 0
func sugarSliceWrong(s []int) { s[0] = 1 }

// An array for each over a copy of an unconstrained array.
// @ ensures for each j, x in res: x == 0
func sugarArrayWrong(a [4]int) (res [4]int) {
	res = a
	return
}

// The frame without its `where`: the key just written did change.
// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t))
// @ ensures  for each b in t: b == old(b)
func sugarWhereWrong(t *avl.Tree, a string) { t.Set(a, int64(5)) }

// result2 is the second result, which is one more than the first.
// @ ensures result2 == result
func sugarResult2Wrong(a int) (int, int) { return a, a + 1 }

// total is sum: a call that writes nothing leaves it where it was.
// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && total(t) == old(total(t)) + 1
func sugarWordWrong(t *avl.Tree) { _ = t }

type inferBox struct {
	a, b int
}

// Inference grants what the body touches, x.a, and nothing else: a claim
// about x.b has no permission to read it.
// @ ensures x.b == old(x.b)
func inferWrong(x *inferBox) { x.a = 1 }

// An author's two full shares on one type: Viper assumes a != b.
// @ requires owns(a.a) && owns(b.a)
// @ ensures  owns(a.a) && owns(b.a)
func InferSwapA(a, b *inferBox) { a.a, b.a = b.a, a.a }

// Inferred: owns(x.a), from InferSwapA's contract. The separation the
// author wrote is checked here: x cannot be passed as both a and b.
// @ ensures x.a == old(x.a)
func inferCallAlias(x *inferBox) { InferSwapA(x, x) }

// grc20 (testdata/real/grc20), one per property: the excerpt's code with
// the one step that makes it true dropped. grc20Bal is balanceOf.
// @ requires reads(Tree(t))
// @ ensures  reads(Tree(t)) && result == balance(t, k)
func grc20Bal(t *avl.Tree, k string) int64 {
	v := t.Get(k)
	if v == nil {
		return 0
	}
	return v.(int64)
}

// Mint without its Set: the supply moves and the balances do not.
// @ requires owns(Tree(t)) && supply == total(t) && amount > 0
// @ ensures  owns(Tree(t)) && result == total(t)
func grc20SupplyWrong(t *avl.Tree, supply int64, amount int64) int64 {
	supply += amount
	return supply
}

// Burn without its `currentBalance < amount` check: what it would store.
// @ requires reads(Tree(t)) && amount >= 0
// @ ensures  reads(Tree(t)) && result >= 0
func grc20NegativeWrong(t *avl.Tree, addr string, amount int64) int64 {
	currentBalance := grc20Bal(t, addr)
	return currentBalance - amount
}

// Transfer without its `from == to` check: a self-transfer burns amount.
// @ requires owns(Tree(t)) && amount >= 0 && balance(t, from) >= amount
// @ requires balance(t, to) <= MaxInt64 - amount && balance(t, from) <= MaxInt64
// @ ensures  owns(Tree(t)) && total(t) == old(total(t))
func grc20TransferWrong(t *avl.Tree, from, to string, amount int64) {
	toBalance := grc20Bal(t, to)
	fromBalance := grc20Bal(t, from)
	t.Set(to, toBalance+amount)
	t.Set(from, fromBalance-amount)
}

// SpendAllowance clamping instead of refusing: nil, having spent less.
// @ requires owns(Tree(t)) && amount >= 0
// @ ensures  owns(Tree(t))
// @ ensures  result == nil ==> old(balance(t, key)) >= amount && balance(t, key) == old(balance(t, key)) - amount
func grc20AllowanceWrong(t *avl.Tree, key string, amount int64) error {
	currentAllowance := grc20Bal(t, key)
	spent := amount
	if currentAllowance < spent {
		spent = currentAllowance
	}
	t.Set(key, currentAllowance-spent)
	return nil
}

// Approve with owner and spender swapped in the key.
// @ requires owns(Tree(t)) && amount >= 0
// @ ensures  owns(Tree(t)) && balance(t, owner + ":" + spender) == amount
func grc20ApproveWrong(t *avl.Tree, owner, spender string, amount int64) {
	t.Set(spender+":"+owner, amount)
}

// grc20reg (testdata/real/grc20reg.gno), one per property, on tokenReg.
// Register without its Has check: a second token replaces the first.
// @ requires token != nil && !(held(tokenReg, keyOf(tokenReg, token)) && object(tokenReg, keyOf(tokenReg, token)) == token)
// @ ensures  !old(held(tokenReg, key)) && held(tokenReg, key) && object(tokenReg, key) == token
func regTwoKeysWrong(key string, token *grc20.Token) {
	tokenReg.Set(key, token)
}

// Get by the token's ID (key.<id>) rather than its key: not what Register stored.
// @ ensures result == object(tokenReg, key)
func regLookupWrong(key string) *grc20.Token {
	token := tokenReg.Get(key + ".0")
	if token == nil {
		return nil
	}
	return token.(*grc20.Token)
}

// A Remove, which grc20reg does not have: a key held on entry is gone.
// @ ensures forall k string :: {object(tokenReg, k)} old(held(tokenReg, k)) ==> object(tokenReg, k) == old(object(tokenReg, k)) && held(tokenReg, k)
func regRemoveWrong(key string) {
	tokenReg.Remove(key)
}

// wugnot (replay/wugnot), over chain/banker. Withdraw without its burn: the
// ugnot leaves the realm and the supply it backs stays.
// @ requires owns(Bank()) && supply <= ugnot(from) && from != to && amount >= 1
// @ ensures  owns(Bank()) && result <= ugnot(from)
func wugnotBackingWrong(b banker.Banker, from, to address, supply, amount int64) int64 {
	send := chain.Coins{{"ugnot", int64(amount)}}
	b.SendCoins(from, to, send)
	return supply
}

// Deposit reading the wrong denom: what it mints is not the ugnot sent.
// @ ensures result == supply + sentUgnot()
func wugnotDepositWrong(supply int64) int64 {
	sent := unsafe.OriginSend()
	amount := sent.AmountOf("gnot")
	return supply + amount
}

// grc20factory (testdata/real/grc20factory.gno), on tokenReg. NewWithAdmin
// without its Has check: a symbol listed twice, the first token lost.
// @ requires token != nil && tokSymbol(token) == symbol && !(held(tokenReg, keyOf(tokenReg, token)) && object(tokenReg, keyOf(tokenReg, token)) == token)
// @ ensures  !old(held(tokenReg, symbol)) && held(tokenReg, symbol) && tokSymbol(object(tokenReg, symbol)) == symbol
func factoryTwiceWrong(symbol string, token *grc20.Token) {
	tokenReg.Set(symbol, token)
}

// NewToken given name and symbol swapped.
// @ ensures tokName(result) == name && tokSymbol(result) == symbol
func factoryNameWrong(cur realm, name, symbol string) *grc20.Token {
	token, _ := grc20.NewToken(symbol, name, 0, 0, cur)
	return token
}

// grc721 (testdata/real/grc721), one per property, on nftLedger: the
// excerpt's code with the one step that makes it true dropped.
// @ use "avl/map" nftLedger
type nftLedger struct {
	owners            avl.Tree // TokenID -> owner address
	balances          avl.Tree // owner address -> int64
	tokenApprovals    avl.Tree // TokenID -> approved address
	operatorApprovals avl.Tree // "owner:operator" -> bool
}

// transfer's owners.Set read as adding an owner: from keeps the token too.
// @ requires reads(l.owners) && owns(MapTree(l.owners)) && from != to
// @ requires stored(l.owners, tid) == any(from)
// @ ensures  reads(l.owners) && owns(MapTree(l.owners))
// @ ensures  stored(l.owners, tid) == any(to) && countOf(l.owners, any(from)) == old(countOf(l.owners, any(from)))
func nftTwoOwnersWrong(l *nftLedger, from, to address, tid string) {
	l.owners.Set(tid, to)
}

// TransferFrom without its isApprovedOrOwner check: anyone moves the token.
// @ requires reads(l.owners) && owns(MapTree(l.owners)) && reads(l.tokenApprovals) && reads(MapTree(l.tokenApprovals))
// @ requires reads(l.operatorApprovals) && reads(MapTree(l.operatorApprovals))
// @ ensures  reads(l.owners) && owns(MapTree(l.owners)) && reads(l.tokenApprovals) && reads(MapTree(l.tokenApprovals))
// @ ensures  reads(l.operatorApprovals) && reads(MapTree(l.operatorApprovals))
// @ ensures  result ==> old(stored(l.owners, tid)) == any(from) &&
// @ (spender == from || old(stored(l.tokenApprovals, tid)) == any(spender) ||
// @ old(stored(l.operatorApprovals, string(from) + ":" + string(spender))) == any(true))
func nftTransferByStrangerWrong(l *nftLedger, spender, from, to address, tid string) bool {
	owner := l.owners.Get(tid)
	if owner == nil || owner != any(from) {
		return false
	}
	l.owners.Set(tid, to)
	return true
}

// transfer without its tokenApprovals.Remove: the approval survives the move.
// @ requires reads(l.owners) && owns(MapTree(l.owners)) && reads(l.tokenApprovals) && owns(MapTree(l.tokenApprovals))
// @ ensures  reads(l.owners) && owns(MapTree(l.owners)) && reads(l.tokenApprovals) && owns(MapTree(l.tokenApprovals))
// @ ensures  stored(l.owners, tid) == any(to) && stored(l.tokenApprovals, tid) == nil
func nftApprovalStaysWrong(l *nftLedger, to address, tid string) {
	l.owners.Set(tid, to)
}

// transfer without the debit of from: from's balance no longer counts its ids.
// @ requires reads(l.owners) && owns(MapTree(l.owners)) && reads(l.balances) && owns(MapTree(l.balances))
// @ requires from != to && stored(l.owners, tid) == any(from) && countOf(l.owners, any(to)) < MaxInt64
// @ requires for each k, b in l.balances: countOf(l.owners, any(address(k))) == 0 ==> b == nil
// @ requires for each k, b in l.balances: countOf(l.owners, any(address(k))) > 0 ==> b == any(int64(countOf(l.owners, any(address(k)))))
// @ ensures  reads(l.owners) && owns(MapTree(l.owners)) && reads(l.balances) && owns(MapTree(l.balances))
// @ ensures  for each k, b in l.balances: countOf(l.owners, any(address(k))) > 0 ==> b == any(int64(countOf(l.owners, any(address(k)))))
func nftBalanceWrong(l *nftLedger, from, to address, tid string) {
	var n int64
	if b := l.balances.Get(to.String()); b != nil {
		n = b.(int64)
	}
	l.balances.Set(to.String(), n+1)
	l.owners.Set(tid, to)
}

// Mint without its exists check: an id that already exists is minted again.
// @ requires reads(l.owners) && owns(MapTree(l.owners)) && to.IsValid()
// @ ensures  reads(l.owners) && owns(MapTree(l.owners))
// @ ensures  result ==> old(stored(l.owners, tid)) == nil && stored(l.owners, tid) == any(to)
func nftMintExistsWrong(l *nftLedger, to address, tid string) bool {
	if tid == "" {
		return false
	}
	l.owners.Set(tid, to)
	return true
}

// isApprovedOrOwner's reads, which the stranger above skips (proved).
// @ requires reads(l.owners) && reads(MapTree(l.owners)) && reads(l.tokenApprovals) && reads(MapTree(l.tokenApprovals))
// @ requires reads(l.operatorApprovals) && reads(MapTree(l.operatorApprovals))
// @ ensures  reads(l.owners) && reads(MapTree(l.owners)) && reads(l.tokenApprovals) && reads(MapTree(l.tokenApprovals))
// @ ensures  reads(l.operatorApprovals) && reads(MapTree(l.operatorApprovals))
// @ ensures  result ==> stored(l.owners, tid) != nil
func nftApproved(l *nftLedger, addr address, tid, key string) bool {
	owner := l.owners.Get(tid)
	if owner == nil {
		return false
	}
	return owner == any(addr) || l.operatorApprovals.Get(key) == any(true) || l.tokenApprovals.Get(tid) == any(addr)
}

// Identity (testdata/real/ownable, access, names), one per property: the
// excerpt's step that makes it true dropped.
// @ use "ownable/owner"
type ownedT struct{ owner address }

type twoStepT struct {
	owner        address
	pendingOwner address
}

// TransferOwnership without its OwnedBy check: a stranger moves the owner.
// @ requires owns(o.owner)
// @ ensures  owns(o.owner) && callerOf(rlm) == old(o.owner)
func ownableStrangerWrong(o *ownedT, rlm realm, newOwner address) {
	o.owner = newOwner
}

// AcceptOwnership without its pending-owner check: anyone completes it.
// @ requires owns(o.owner) && owns(o.pendingOwner) && o.pendingOwner != ""
// @ ensures  owns(o.owner) && owns(o.pendingOwner) && callerOf(rlm) == old(o.pendingOwner)
func ownable2stepWrong(o *twoStepT, rlm realm) {
	o.owner = o.pendingOwner
	o.pendingOwner = ""
}

// AcceptOwnership without clearing the slot: the pending owner stays.
// @ requires owns(o.owner) && owns(o.pendingOwner)
// @ ensures  owns(o.owner) && owns(o.pendingOwner)
// @ ensures  result ==> o.owner == old(o.pendingOwner) && o.pendingOwner == ""
func ownable2stepPendingStaysWrong(o *twoStepT, rlm realm) bool {
	if rlm.Previous().Address() != o.pendingOwner {
		return false
	}
	o.owner = o.pendingOwner
	return true
}

type roleT struct {
	holders avl.Tree // address -> int64(1)
	admin   *ownable.Ownable
}

// A role write without the admin's check (CreateRole, SetRoleAdmin): anyone acts.
// @ requires reads(r.holders) && owns(Tree(r.holders)) && reads(r.admin) && reads(Owned(r.admin), 1/4)
// @ ensures  reads(r.holders) && owns(Tree(r.holders)) && reads(r.admin) && reads(Owned(r.admin), 1/4)
// @ ensures  result ==> r.admin != nil && callerOf(rlm) == ownerOf(r.admin)
func roleNonAdminWrong(r *roleT, rlm realm, account address) bool {
	r.holders.Set(account.String(), int64(1))
	return true
}

// A genesis seed that registers one namespace twice.
// @ ensures ownsAll(result) && len(result) <= cap(result)
// @ ensures for each i, u in result: for each j, w in result where i < j: u.Name != w.Name
func namesTwiceWrong() []struct {
	Name    string
	Address address
} {
	return []struct {
		Name    string
		Address address
	}{
		{"gno", "g19602kd9tfxrfd60sgreadt9zvdyyuudcyxsz8a"},
		{"gno", "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"},
	}
}

// The verifier without its PA match: a stranger is handed an address namespace.
// @ ensures result ==> address_XXX.String() == namespace
func namesStrangerTransferWrong(address_XXX address, namespace string) bool {
	return namespace != "" && address_XXX.IsValid()
}

// r/gov/dao (testdata/real/dao): each property without the step it rests on.
type daoStatusT struct {
	Accepted bool
	Denied   bool
}

// PreExecuteProposal without its Denied/Accepted check: a proposal runs twice.
// @ requires owns(st.Accepted) && owns(st.Denied)
// @ ensures  owns(st.Accepted) && owns(st.Denied)
// @ ensures  result ==> !old(st.Accepted) && !old(st.Denied) && st.Accepted
func daoExecuteTwiceWrong(st *daoStatusT, passed bool) bool {
	if passed {
		st.Accepted = true
		return true
	}
	return false
}

/*@
// pkg is one of r/gov/dao's allowedDAOs (gov/dao's allowedDAO).
pure func daoListedT(pkg string) bool
@*/

// treasury's Send without its InAllowedDAOs check: any realm pays out.
// @ ensures daoListedT(rlm.Previous().PkgPath())
func daoTreasuryStrangerWrong(rlm realm, amount int64) int64 {
	return amount
}

// memberstore's Get without its InAllowedDAOs check: any realm gets the set.
// @ ensures daoListedT(rlm.PkgPath())
func daoMemberStrangerWrong(rlm realm, members int) int {
	return members
}

// r/sys/users (testdata/real/users): each property without the step it rests on.
// updateName dropping the old name: a rename that removes an alias.
// @ requires owns(BTree(t)) && u != nil
// @ ensures  owns(BTree(t))
// @ ensures  forall n string :: {bstored(t, n)} old(bstored(t, n)) != nil ==> bstored(t, n) == old(bstored(t, n))
func usersAliasDroppedWrong(t *bptree.BPTree, oldName, newName string, u any) {
	t.Remove(oldName)
	t.Set(newName, u)
}

// One record stored under two addresses: a name would map to two of them.
// @ requires owns(BTree(a)) && rec != nil
// @ requires forall k string :: {bstored(a, k)} bstored(a, k) != nil ==> bkeyOf(a, bstored(a, k)) == k
// @ ensures  owns(BTree(a))
// @ ensures  forall k string :: {bstored(a, k)} bstored(a, k) != nil ==> bkeyOf(a, bstored(a, k)) == k
func usersTwoAddressesWrong(a *bptree.BPTree, k1, k2 string, rec any) {
	a.Set(k1, rec)
	a.Set(k2, rec)
}

// RegisterUser without its controllers.Has check: a stranger writes a name.
// @ requires owns(BTree(t)) && reads(ASet(ctl)) && rec != nil
// @ ensures  owns(BTree(t)) && reads(ASet(ctl))
// @ ensures  bstored(t, name) != old(bstored(t, name)) ==> amember(ctl, caller)
func usersStrangerWritesWrong(t *bptree.BPTree, ctl *addrset.Set, caller address, name string, rec any) {
	t.Set(name, rec)
}

// r/nt/commondao (testdata/real/commondao): assertCallerIsCouncilMember
// without its Council().Has check passes a caller off the council.
// @ requires reads(ASet(council), wildcard)
// @ ensures  reads(ASet(council), wildcard) && amember(council, caller)
func commondaoMemberWrong(council *addrset.Set, caller address) bool {
	return caller != ""
}

// p/nt/groups (testdata/real/groups.gno): an Add that counts every call,
// so a member already there would be in the group twice.
// @ requires owns(ASet(s))
// @ ensures  owns(ASet(s)) && asize(s) == old(asize(s)) + 1
func groupsTwiceWrong(s *addrset.Set, addr address) {
	s.Add(addr)
}
