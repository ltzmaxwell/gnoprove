package afwez

type P struct{ X int }

var b [2]P

// @ ensures result == 0
func Look() int { x := b[1].X; Wr(); return b[1].X - x }
