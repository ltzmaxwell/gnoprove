package mcam190

type B struct{ m, o map[int]int }

// @ requires owns(b.m) && owns(b.o)
// @ ensures owns(b.m) && owns(b.o) && b.m == old(b.o) && b.o == old(b.m) && b.m[1] == old(b.o[1]) && b.o[1] == old(b.m[1]) && result == 1
func (b *B) sw() int { m := b.m; b.m = b.o; b.o = m; return 1 }

// @ ensures result == 21
func F1() int {
	b := &B{m: map[int]int{1: 1}, o: map[int]int{1: 5}}
	b.m[b.sw()]++
	return b.m[1]*10 + b.o[1]
}
