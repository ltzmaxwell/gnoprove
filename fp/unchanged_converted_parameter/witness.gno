package ucp

type ID int

func F(n int) int {
	n = 7
	// @ assert unchanged(ID(n))
	return n
}
