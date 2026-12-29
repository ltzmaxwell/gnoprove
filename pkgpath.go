package main

import (
	"go/types"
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

// importNamed is the import a contract of this file means by name: contracts
// use package names. When two share it, the one this file calls so, or nil.
// other is set when this file gives the name to another package than p.
func (ti *typeIndex) importNamed(name string) (p, other *types.Package) {
	here := ti.fileImports[name]
	for _, imp := range ti.pkg.Imports() {
		if imp.Name() != name {
			continue
		}
		if p != nil && p != imp {
			if here != nil && here.Name() != name {
				return nil, nil
			}
			return here, nil
		}
		p = imp
	}
	if p != nil && here != nil && here != p {
		return p, here
	}
	return p, nil
}

// typeNamed is the type that pkg.bare names in a contract: of a direct import,
// or of the only package one import further that has it.
func (ti *typeIndex) typeNamed(pkg, bare string) types.Type {
	if p, other := ti.importNamed(pkg); other != nil {
		return nil
	} else if p != nil {
		if obj, ok := p.Scope().Lookup(bare).(*types.TypeName); ok {
			return obj.Type()
		}
	}
	var found *types.TypeName
	for _, imp := range ti.pkg.Imports() {
		if imp.Name() == pkg {
			return nil
		}
	}
	for _, imp := range ti.pkg.Imports() {
		for _, q := range imp.Imports() {
			obj, ok := q.Scope().Lookup(bare).(*types.TypeName)
			if q.Name() != pkg || !ok || obj == found {
				continue
			}
			if found != nil {
				return nil
			}
			found = obj
		}
	}
	if found == nil {
		return nil
	}
	return found.Type()
}
