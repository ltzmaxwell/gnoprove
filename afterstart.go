package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// A /p/ package is fixed once it has started: the VM stops every run that then
// writes one of its variables or what they refer to. Proved only "if it
// returns", a function that always does so would pass with any promise.

// refuseWritesAfterStart refuses fd when it may make such a write, itself or
// through what it calls, and is not run by the package's start alone.
func (t *translator) refuseWritesAfterStart(fd *gnolang.FuncDecl) {
	if !isLibPath(t.ownPath()) {
		return
	}
	recv := ""
	if fd.IsMethod {
		recv = gnoTypeString(fd.Recv.Type)
	}
	ix := t.ti.codeIndexOf()
	for fn, u := range ix.decls {
		x, ok := u.node.(*ast.FuncDecl)
		if !ok || fn.Pkg() != t.ti.pkg || fn.Name() != string(fd.Name) || (fn.Type().(*types.Signature).Recv() != nil) != fd.IsMethod ||
			fd.IsMethod && types.ExprString(x.Recv.List[0].Type) != recv || ix.startOnly(t.ti, fn) {
			continue
		}
		if wrote, at := t.writesOwnState(u); wrote {
			t.errorf(fd.GetSpan(), "unsupported: %s may write a variable of this package, or what one refers to%s: a /p/ package cannot change after it has started, and the VM stops such a run", string(fd.Name), t.lineOf(at))
			return
		}
	}
}

// writesOwnState: running u may write this package's variables or what they
// refer to; at is the first write this package's own code makes.
func (t *translator) writesOwnState(u *codeUnit) (wrote bool, at token.Pos) {
	s := newWriteScan(t.ti, t.ti.codeIndexOf(), false, false)
	s.mine = true
	s.reach(u, false)
	s.run(true)
	return s.wrote, s.wroteAt
}

// changesUnderNoPath says where a package that may be a library, its path
// telling neither that nor a realm, writes its own state after the start.
func (t *translator) changesUnderNoPath() string {
	if t.ti == nil || !t.ti.ok || isLibPath(t.ownPath()) || isRealmPath(t.ownPath()) {
		return ""
	}
	ix := t.ti.codeIndexOf()
	for _, u := range ix.own {
		fd, ok := u.node.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fn, _ := t.ti.objectOf(fd.Name).(*types.Func)
		if fd.Name.Name == "init" && fd.Recv == nil || ix.startOnly(t.ti, fn) {
			continue
		}
		if wrote, at := t.writesOwnState(u); wrote {
			if !at.IsValid() {
				at = fd.Pos()
			}
			return outNoPath + t.lineOf(at)
		}
	}
	return ""
}

// lineOf is " (FILE:N)" for a place in this package's code.
func (t *translator) lineOf(at token.Pos) string {
	if !at.IsValid() || t.ti.goFset == nil {
		return ""
	}
	p := t.ti.goFset.Position(at)
	return fmt.Sprintf(" (%s:%d)", filepath.Base(p.Filename), p.Line)
}

// startOnly: only init functions and the variables' first values lead to fn.
func (ix *codeIndex) startOnly(ti *typeIndex, fn *types.Func) bool {
	if ix.users == nil {
		ix.users = map[string][]*types.Func{}
		for _, u := range ix.own {
			var by *types.Func // nil: a variable's first value
			if fd, ok := u.node.(*ast.FuncDecl); ok {
				by, _ = ti.objectOf(fd.Name).(*types.Func)
			}
			ast.Inspect(u.body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					if f, ok := ti.objectOf(id).(*types.Func); ok && !slices.Contains(ix.users[f.Name()], by) {
						ix.users[f.Name()] = append(ix.users[f.Name()], by)
					}
				}
				return true
			})
		}
	}
	seen := map[string]bool{}
	var only func(fn *types.Func) bool
	only = func(fn *types.Func) bool {
		if fn == nil || fn.Name() == "init" || seen[fn.Name()] {
			return true
		}
		seen[fn.Name()] = true
		by := ix.users[fn.Name()]
		return !fn.Exported() && len(by) > 0 && !slices.ContainsFunc(by, func(f *types.Func) bool { return !only(f) })
	}
	return only(fn)
}
