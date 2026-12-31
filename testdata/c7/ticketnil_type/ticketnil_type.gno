package ticketniltype

type T struct{ n int }

// @ requires owns(x.(*T).n)
// @ ensures result >= 0
func G(x any) int {
	if _, ok := x.(*T); !ok { return -5 }
	return 0
}
