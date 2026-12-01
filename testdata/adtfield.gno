// A field of a struct value, an array element and a map entry have no
// location: a write rebuilds or updates what holds them, and x++ and
// x op= y read the old value first. A package-level struct value is an
// object, written field by field. A blank takes the call's result type.
// A local constant in an iota group is its own value, not the group's last.
// A function literal that assigns its own parameter works on a copy.
package adtfield

type Pos struct {
	X  int
	K  uint16
	A  [2]int
	Fl float64
}

// @ requires len(p.A) == 2 && p.X < 1000 && p.K < 1000 && 0 <= p.A[1] && p.A[1] < 1000
// @ ensures len(res.A) == 2 && res.X == p.X + 3 && res.K == p.K + 1 && res.A[1] == p.A[1] + 5
func bump(p Pos) (res Pos) {
	p.X += 2
	p.X++
	p.K++
	p.A[1] += 5
	p.Fl++
	return p
}

// @ requires len(a) == 3 && 0 <= a[1] && a[1] < 1000
// @ ensures len(res) == 3 && res[1] == a[1] - 1 && res[0] == a[0]
func elem(a [3]int) (res [3]int) {
	a[1]--
	return a
}

// @ ensures res0 == 7
func entry() int {
	m := map[string]int{}
	m["x"] += 3
	m["x"]++
	m["x"] += 3
	return m["x"]
}

// @ ensures res0 == x
func find(x int) (int, bool) { return x, x > 0 }

// @ ensures res0 == x
func blank(x int) int {
	var index int
	index, _ = find(x)
	return index
}

var start, end Pos

// @ ensures res0 == n && res1.X == n && res2.X == 1
func mk(n int) (int, Pos, Pos) { return n, Pos{X: n}, Pos{X: 1} }

// The specification cannot name a struct global yet; the results read it.
// @ ensures a == n && b == 1
func level(n int) (a, b int) {
	var k int
	k, start, end = mk(n)
	_ = k
	return start.X, end.X
}

// @ ensures a == p.X && b == p.X
func place(p Pos) (a, b int) {
	start = p
	end = start
	return start.X, end.X
}

// @ ensures res0 == 7 && a == 1
func iotaGroup() (res0 byte, a byte) {
	const (
		n  byte = 1 << iota
		n2
		b
	)
	x := n
	x += n2
	x += b
	return x, n
}

// The call goes through a function value, so the check is in the literal.
func litParam() int {
	g := func(d int) int {
		if d < 0 || d > 100 {
			return 0
		}
		e := d
		d = d + 1
		d++
		// @ assert d == e + 2
		return d
	}
	return g(1)
}
