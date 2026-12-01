package foreignhavoc9

import "x/w"

// Value receiver holding a slice-of-maps field: WriteDeep writes v.S[0]["k"],
// so the false "still zero" claim must fail, but the model keeps m["k"].
// @ ensures res0 == 0
func valueRecvDeep() int {
	m := map[string]int{"k": 0}
	v := w.Deep{S: []map[string]int{m}}
	v.WriteDeep()
	return m["k"]
}
