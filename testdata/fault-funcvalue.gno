// On the base: INTERNAL: ... calls with the wrong number of arguments:
// unicode_IsSpace. Passed as a value it was declared with no argument, so
// the direct call below disagreed with it (stdlibs/bytes, stdlibs/strings).
package demo

import "unicode"

func apply(f func(rune) bool, r rune) bool { return f(r) }

func ViaValue(r rune) bool { return apply(unicode.IsSpace, r) }

func Direct(r rune) bool { return unicode.IsSpace(r) }
