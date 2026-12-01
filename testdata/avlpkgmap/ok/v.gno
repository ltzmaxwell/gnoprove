package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/pkgmap"

// A package-level tree holding values of more than one type.
var t = avl.NewTree()

// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && result == old(t.Has("s"))
// @ ensures  t.Get("s") == any(s)
func PutString(s string) bool { return t.Set("s", s) }

// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && result == old(t.Has("b"))
// @ ensures  t.Get("b") == any(b)
func PutBool(b bool) bool { return t.Set("b", b) }

// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && result == old(t.Has("i"))
// @ ensures  t.Get("i") == any(n)
func PutInt(n int) bool { return t.Set("i", n) }

// @ requires reads(Tree(t))
// @ ensures  reads(Tree(t))
// @ ensures  t.Get("s") == nil ==> result == def
// @ ensures  t.Get("s") != nil ==> result == t.Get("s").(string)
func GetString(def string) string {
	if v := t.Get("s"); v != nil {
		return v.(string)
	}
	return def
}

// @ requires reads(Tree(t))
// @ ensures  reads(Tree(t))
// @ ensures  t.Get("b") == nil ==> result == def
// @ ensures  t.Get("b") != nil ==> result == t.Get("b").(bool)
func GetBool(def bool) bool {
	if v := t.Get("b"); v != nil {
		return v.(bool)
	}
	return def
}

// @ requires reads(Tree(t))
// @ ensures  reads(Tree(t))
// @ ensures  t.Get("i") == nil ==> result == def
// @ ensures  t.Get("i") != nil ==> result == t.Get("i").(int)
func GetInt(def int) int {
	if v := t.Get("i"); v != nil {
		return v.(int)
	}
	return def
}
