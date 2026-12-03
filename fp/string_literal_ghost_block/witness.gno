package aa

var X int

// @ ensures res0 == glob_X()
func F() (res0 int) { return X }

var s = `
/*@raw
function glob_X(): Int { 42 }
*/`
