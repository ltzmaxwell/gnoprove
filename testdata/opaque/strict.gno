package strict

type T struct {
	X int
	P *T2
}

type T2 struct {
	N int
}

type V struct {
	Q *T2
	S []int
}

type Node struct {
	Next *Node
}

type Local interface {
	M()
}

type WithFn struct {
	F func()
}

func f() {}

type HA struct {
	Buf [4]int
}
