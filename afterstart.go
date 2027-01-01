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
// through what it calls, and is not run by the package's start alone. In any
// other package it may not keep what such a package made after its start.
func (t *translator) refuseWritesAfterStart(fd *gnolang.FuncDecl) {
	lib := isLibPath(t.ownPath())
	recv := ""
	if fd.IsMethod {
		recv = gnoTypeString(fd.Recv.Type)
	}
	ix := t.ti.codeIndexOf()
	for fn, u := range ix.decls {
		x, ok := u.node.(*ast.FuncDecl)
		if !ok || fn.Pkg() != t.ti.pkg || fn.Name() != string(fd.Name) || (fn.Type().(*types.Signature).Recv() != nil) != fd.IsMethod ||
			fd.IsMethod && types.ExprString(x.Recv.List[0].Type) != recv || lib && ix.startOnly(t.ti, fn) {
			continue
		}
		if !lib {
			if ix.keepsLibraryMade(t.ti, u) {
				t.errorf(fd.GetSpan(), "unsupported: %s may keep what a start value's method, or a function one holds, of a /p/ package made: it belongs to that package, and the VM stops the run that leaves it in a realm", string(fd.Name))
			}
			return
		}
		if s := t.writesOwnState(u); s.onLent {
			t.errorf(fd.GetSpan(), "unsupported: %s may hand something of its own to a start value's method, or a function one holds, that writes it%s: the VM runs such code as its package, which may write only what is the package's", string(fd.Name), t.lineOf(s.wroteAt))
			return
		} else if s.wrote {
			t.errorf(fd.GetSpan(), "unsupported: %s may write a variable of this package, or what one refers to%s: a /p/ package cannot change after it has started, and the VM stops such a run", string(fd.Name), t.lineOf(s.wroteAt))
			return
		}
	}
}

// writesOwnState looks for a write, by running u, to this package's variables or
// what they refer to; and for one that code run on them makes to anything else.
func (t *translator) writesOwnState(u *codeUnit) *writeScan {
	s := newWriteScan(t.ti, t.ti.codeIndexOf(), false, false)
	s.mine, s.libs = true, true
	s.reach(u, false)
	s.run(true)
	return s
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
		if s := t.writesOwnState(u); s.wrote {
			at := s.wroteAt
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

// libraryGives: f's result i may be a library's start value, or made by code
// that ran on one, so it is the library's.
func (ti *typeIndex) libraryGives(f *types.Func, i int) bool {
	ix := ti.codeIndexOf()
	u := ix.decls[f]
	return u != nil && ix.keptByOwn(ti).results[u.node][i]
}
