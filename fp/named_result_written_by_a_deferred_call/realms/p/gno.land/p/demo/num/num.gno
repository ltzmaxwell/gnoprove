package num

type Box struct{ N int }

func Id(b *Box) (r *Box) {
	defer fin(&r)
	return b
}

func fin(p **Box) { (*p).N = 5 }
