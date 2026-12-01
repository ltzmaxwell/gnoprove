package ptrwriteafter

type Counter struct{ n int }

// The pointer and the captured struct are one box. A write through the
// pointer reaches the same fields the folded closure holds, so the pending
// closure has to reopen even though the statement names the alias.
// @ ensures res0 == 7
func ptrWriteAfterCapture() (res0 int) {
	var c Counter
	pc := &c
	f := func() { c.n = c.n + 1 }
	pc.n = 7
	_ = f
	res0 = pc.n
	return
}
