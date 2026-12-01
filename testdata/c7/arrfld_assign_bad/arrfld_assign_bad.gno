package arrfld_assign_bad

type In struct{ a [1][2]int }
type P struct {
	in In
	k  int
}

// @ ensures res == 8
func Set() (res int) {
	var p P
	p.in.a[0][1] = 7
	return p.in.a[0][1]
}
