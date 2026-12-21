// Package vmcore defines helper types and functions exercised by vmcore_test.gno
// to check the written GnoVM core subset rules (docs/vm-core.md) and the
// OutsideCall.lean keep rules directly on the real GnoVM.
package vmcore

type Box struct {
	N int
}

var (
	hidden  = 100
	written = 100
	Public  = 100
)

func Zero(p *int) { *p = 7 }

func RunKeeps(cb func(b *Box, f func(int))) (int, int) {
	b := &Box{N: 100}
	cb(nil, nil)
	return b.N, hidden
}

func RunClosure(cb func(b *Box, f func(int))) int {
	written = 100
	cb(nil, func(n int) { written = n })
	return written
}

func RunHanded(cb func(b *Box, f func(int))) int {
	b := &Box{N: 100}
	cb(b, nil)
	return b.N
}

func RunExported(cb func(b *Box, f func(int))) int {
	Public = 100
	cb(nil, nil)
	return Public
}
