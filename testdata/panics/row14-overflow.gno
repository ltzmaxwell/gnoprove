// PKGPATH: gno.land/r/t287a/ovf
package ovf

import "math/overflow"

func F(a, b int64) int64 { return overflow.Add64p(a, b) }

func main() { println(F(9223372036854775807, 1)) }
