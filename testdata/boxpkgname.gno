package chal3pkgname

import (
	apager "gno.land/p/nt/avl/pager/v0"
	bpager "gno.land/p/nt/bptree/pager/v0"
)

// @ ensures result
func Collide() bool {
	var x any = apager.Item{Key: "a"}
	_, ok := x.(bpager.Item)
	return ok
}

// @ ensures result
func CollideEq() bool {
	return any(apager.Item{Key: "a"}) == any(bpager.Item{Key: "a"})
}
