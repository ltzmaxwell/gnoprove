package foreign

// @ use "std/slicesplit"
// @ use "std/strings"

// @ ensures len(result) >= 33
func Foreign(body string) string

// @ ensures len(result) >= 33
func ForeignWithLabel(label, body string) string

// @ ensures true
func MaxBlocksPerRender() int

// @ ensures len(result) >= 33
func wrapForeign(rawLabel, body string) string

// @ ensures len(result) >= 0
func sanitizeLabel(s string) string

// @ ensures true
func isForeignSentinelLine(s string) bool

// @ ensures len(s) < len(prefix) ==> !result
func hasASCIIFoldPrefix(s, prefix string) bool {
	// @ invariant 0 <= i && i <= len(prefix)
	// @ decreases len(prefix) - i
	for {}
}

// @ ensures len(result) >= 0
func trimSentinel(s string) string {
	// @ invariant 0 <= i && i <= len(s) && i <= 3
	// @ decreases 3 - i
	for {}
	// @ invariant len(s) >= 0
	// @ decreases len(s)
	for {}
}
