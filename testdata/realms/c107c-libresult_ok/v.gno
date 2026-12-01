// PKGPATH: gno.land/r/gnoprove/realms/c107clibresult

package c107clibresult

import (
	"strings"

	libwriter "gno.land/p/gnoprove/fixtures/libwriter"
)

// parts is a library result: a fresh, unreal object with no stamp fact.
var parts = strings.Split("a,b", ",")

// List hands the package's list to the caller, so the object is exposed.
func List(cur realm) []string {
	return parts
}

// Attack hands the library result and an own make'd slice to a writer.
func Attack(cur realm) {
	libwriter.TamperSlice(parts)
	own := make([]string, 1)
	libwriter.TamperSlice(own)
}
