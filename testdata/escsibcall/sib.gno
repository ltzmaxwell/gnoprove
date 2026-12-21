package escsibcall

func bump() {
	h, ok := hs["x"]
	if ok {
		h()
	}
}
