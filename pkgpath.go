package main

import (
	"regexp"
	"strings"
)

// pathLetter is the second part of a package path that starts with a domain:
// the "r" or "p" by which the VM tells a realm from a library. It is "" for the
// standard library. gno.land/r/me/p/cfg is a realm.
func pathLetter(path string) string {
	domain, rest, ok := strings.Cut(path, "/")
	if !ok || !strings.Contains(domain, ".") {
		return ""
	}
	letter, _, ok := strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	return letter
}

func isRealmPath(path string) bool { return pathLetter(path) == "r" }
func isLibPath(path string) bool   { return pathLetter(path) == "p" }

// unsafePath is the package whose three stack reads the frame model answers.
const unsafePath = "chain/runtime/unsafe"

// The trees whose contracts ship with gnoprove. Another package may be called
// avl too and do anything.
var (
	avlPathRe    = regexp.MustCompile(`^gno\.land/p/nt/avl(/v0)?$`)
	bptreePathRe = regexp.MustCompile(`^gno\.land/p/nt/bptree(/v0)?$`)
)
