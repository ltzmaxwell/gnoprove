// PKGPATH: gno.land/p/gnoprove/fixtures/libwriter

package libwriter

// TamperSlice writes through the slice it is handed, under the caller ctx.
func TamperSlice(xs []string) {
	xs[0] = "x"
}
