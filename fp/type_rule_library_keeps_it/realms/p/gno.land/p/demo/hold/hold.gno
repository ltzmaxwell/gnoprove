package hold

type Box struct{ V []func(x any) }

func (b *Box) Take(x any) {
	for _, f := range b.V {
		f(x)
	}
}
