package num

type Box struct{ N int }

func Set(m map[*Box]int) {
	for k := range m {
		k.N = 5
	}
}
