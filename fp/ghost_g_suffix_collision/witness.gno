package gt320

// ghostCollision compares names after Viper ident renaming; a raw ghost block
// whose `_g` spelling collides with a renamed program name was not refused.
/*@
function g(): Int { 1 }
@*/

var g_g int

// @ ensures result == 1
func F() (result int) { return g_g }
