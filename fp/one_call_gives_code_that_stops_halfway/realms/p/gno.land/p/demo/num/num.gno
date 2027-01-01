package num

type Box struct{ N int }

func Try(f func(), n int) {
	defer func() { recover() }()
	f()
}
