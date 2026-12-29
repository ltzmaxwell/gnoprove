package promotedslic

type B struct{ S []int }
type A struct{ B }

// @ ensures result.S != nil
func G() A {
	var s []int
	return A{B{s}}
}
