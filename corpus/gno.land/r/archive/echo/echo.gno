// Verbatim from gno.land/r/archive/echo: the whole realm, but for `// @`
// lines. Render reads nothing but its argument and gives it back.
package echo

/*
 * This realm echoes the `path` argument it received.
 * Can be used by developers as a simple endpoint to test
 * forbidden characters, for pentesting or simply to
 * test it works.
 *
 * See also r/demo/print (to print various thing like user address)
 */
// Render returns exactly the path it was called with.
// @ ensures result == path
func Render(path string) string {
	return path
}
