// PKGPATH: gno.land/p/gnoprove/fixtures/readonly

package readonly

// First reads the head of the list and writes nothing through it, so a
// caller need not assert (row 7).
func First(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}
