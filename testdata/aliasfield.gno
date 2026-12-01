package aliasfield

// `var p, ok = f()` declares each name with f's result type: the first is
// the pointer an alias names, the second the bool, both assigned.

type post struct {
	ID     int
	Parent int
}

type Post = post

// @ ensures acc(res0.ID) && acc(res0.Parent) && res0.ID == id && res0.Parent == parent && res1
func get(id, parent int) (*Post, bool) {
	return &Post{ID: id, Parent: parent}, true
}

// @ ensures res0 == parent
func parentOf(id, parent int) int {
	var (
		s    string
		p, _ = get(id, parent)
	)
	_ = s
	return p.Parent
}

// @ ensures res0 == id
func idIfFound(id int) int {
	var p, ok = get(id, 0)
	if !ok {
		return -1
	}
	q := p
	return q.ID
}
