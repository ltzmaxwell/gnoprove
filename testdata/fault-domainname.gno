// On the base: INTERNAL: ... declared twice ...: Runes (declared 2 times).
// The prelude declares a domain Runes; stdlibs/bytes declares func Runes.
package demo

func Runes(s string) int { return len(s) }
