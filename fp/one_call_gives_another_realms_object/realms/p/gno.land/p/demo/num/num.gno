package num

type Box struct{ N int }

type W interface{ Write(b *Box, n int) }

type I struct{}

func (I) Write(b *Box, n int) { b.N = n }

func Get() W { return I{} }
