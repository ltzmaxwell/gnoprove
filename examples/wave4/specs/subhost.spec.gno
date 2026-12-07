package subhost

// @ use "chain/subpath"
// @ use "std/realm"

// @ ensures true
func Observe(cur realm)

// @ ensures len(result) <= len(p)
func pkgPathOf(p string) string

// @ ensures true
func ActAsSub(cur realm, subpath string)
