package num

type Box struct{ N int }

func Set(pp **Box) { (*pp).N = 5 }
