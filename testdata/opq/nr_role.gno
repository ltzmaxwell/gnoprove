package nr_role

type Role struct{ X int }

// @ ensures res0 == 1
func F(cb func(ps []*[]*Role)) int {
	rs := []*Role{{X: 1}}
	ps := []*[]*Role{&rs}
	cb(ps)
	return rs[0].X
}
