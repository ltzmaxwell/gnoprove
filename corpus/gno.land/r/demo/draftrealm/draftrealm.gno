// Verbatim from gno.land/r/demo/draftrealm: the whole realm, but for `// @`
// lines. Render never looks at the path, so its result is always "draft".
package draftrealm

// this realm is an example of a draft realm
// it can only be deployed and imported by packages added at genesis time

// Render returns the one string a draft realm renders, whatever the path.
// @ ensures result == "draft"
func Render(path string) string {
	return "draft"
}
