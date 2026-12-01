package splitboxwrong

type Counter struct{ n int }

// The whole-struct assignment must write the box the literal already
// captured, not rebind it. Gno returns 5, so claiming the old box's 1
// must fail.
// @ ensures res0 == 1
func splitBoxNewWrong() (res0 int) {
	var c Counter
	pc := &c
	_ = pc
	f := func() { c.n = 5 }
	c = Counter{n: 1}
	f()
	res0 = c.n
	return
}
