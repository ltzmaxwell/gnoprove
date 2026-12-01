// On the base: INTERNAL: ... declared twice ...: init (declared 2 times).
// Go allows several init functions (r/tests/vm/launderrvictim has four).
package demo

var a, b int

func init() { a = 1 }

func init() { b = 2 }
