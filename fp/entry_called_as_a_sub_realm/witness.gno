package ecaasr166

// @ ensures result == cur.Previous().Address()
func G(cur realm) address { return cur.Previous().Address() }

// @ ensures result == "gno.land/r/ecaasr166"
func P(cur realm) string { return cur.PkgPath() }

func F(cur realm) string {
	sub := cur.Sub("x")
	cur = sub
	return P(cur)
}
