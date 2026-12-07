package fqname

// @ use "std/strings"

// @ requires len(fqname) < 1000000000
// @ ensures  len(pkgpath) >= 0 && len(name) >= 0
func Parse(fqname string) (pkgpath, name string)

// @ ensures name == "" ==> result == pkgpath
// @ ensures name != "" ==> len(result) == len(pkgpath) + 1 + len(name)
func Construct(pkgpath, name string) string

// @ ensures len(result) >= len(pkgPath)
func RenderLink(pkgPath, slug string) string

// @ ensures len(result) >= 0
func escapeMarkdown(s string) string
