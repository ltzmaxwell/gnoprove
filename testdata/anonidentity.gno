package chalanon

// @ ensures result
func Tagged() bool {
	var v any = struct {
		A int `json:"a"`
	}{1}
	_, ok := v.(struct{ A int })
	return !ok
}

// @ ensures result == 1
func Same() int {
	var v any = struct{ A int }{1}
	w, ok := v.(struct{ A int })
	if !ok {
		return 0
	}
	return w.A
}

var xs = []struct {
	N string
	V int
}{{"a", 1}, {"b", 2}}

// @ requires ownsAll(xs) && len(xs) <= cap(xs)
// @ ensures ownsAll(xs) && len(xs) <= cap(xs)
// @ ensures result == cap(xs)
func Cap() int {
	ys := xs[:1]
	ys = append(ys, struct {
		N string
		V int
	}{"z", 9})
	return cap(xs)
}

// @ requires ownsAll(xs) && len(xs) == 2 && len(xs) <= cap(xs)
// @ ensures ownsAll(xs)
// @ ensures view(xs)[1].N == "b"
func Alias() {
	ys := xs[:1]
	ys = append(ys, struct {
		N string
		V int
	}{"z", 9})
}

type E struct{ X int }

// @ ensures result
func Embedded() bool {
	var v any = struct{ E }{E{1}}
	_, ok := v.(struct{ E E })
	return !ok
}
