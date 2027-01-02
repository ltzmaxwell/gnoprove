package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"runtime"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// A check that asks "what kind of code is this?" lists the kinds it handles and
// ends with unlisted, naming what it cares about. A kind left out that can do
// such a thing stops the run: an answer nobody gave is a hole nobody sees.

// does is what a kind of code can do by itself, its parts aside.
type does uint

const (
	kLeads    does = 1 << iota // is, or leads to, a thing another name may hold
	kBuilds                    // makes a value that holds other values
	kWrites                    // changes what a place holds
	kBinds                     // gives a name a value
	kHands                     // gives a value to code elsewhere
	kRuns                      // runs other code
	kJumps                     // leaves the order of the lines
	kLoops                     // runs its body many times
	kBranches                  // runs one of several bodies, or none
	kSpells                    // writes a type, or a part of one

	kValue = kLeads | kBuilds
	kFlow  = kJumps | kLoops | kBranches
	kAny   = ^does(0)
)

// doing says what the kind of n can do. Kinds Gno does not have (channels, go,
// select, type parameters) are not here, so every check refuses them.
func doing(n any) (does, bool) {
	switch n.(type) {
	case nil, *ast.BasicLit, *ast.BinaryExpr, *ast.ExprStmt, *ast.EmptyStmt, *ast.DeclStmt, *ast.BlockStmt,
		*ast.ImportSpec, *ast.File, *ast.Comment, *ast.CommentGroup, *ast.GenDecl,
		*gnolang.BasicLitExpr, *gnolang.BinaryExpr, *gnolang.UnaryExpr, *gnolang.ConstExpr, *gnolang.ExprStmt,
		*gnolang.EmptyStmt, *gnolang.DeclStmt, *gnolang.BlockStmt, *gnolang.ImportDecl, *gnolang.FileNode:
		return 0, true
	case *ast.ArrayType, *ast.MapType, *ast.StructType, *ast.InterfaceType, *ast.FuncType, *ast.Ellipsis,
		*ast.Field, *ast.FieldList, *ast.TypeSpec,
		*gnolang.ArrayTypeExpr, *gnolang.SliceTypeExpr, *gnolang.MapTypeExpr, *gnolang.StructTypeExpr,
		*gnolang.InterfaceTypeExpr, *gnolang.FuncTypeExpr, *gnolang.FieldTypeExpr, *gnolang.TypeDecl:
		return kSpells, true
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.StarExpr, *ast.ParenExpr,
		*ast.TypeAssertExpr, *ast.UnaryExpr, // a unary may be &x
		*gnolang.NameExpr, *gnolang.SelectorExpr, *gnolang.IndexExpr, *gnolang.SliceExpr, *gnolang.StarExpr,
		*gnolang.RefExpr, *gnolang.TypeAssertExpr:
		return kLeads, true
	case *ast.CompositeLit, *ast.KeyValueExpr, *gnolang.CompositeLitExpr, *gnolang.KeyValueExpr:
		return kBuilds, true
	case *ast.FuncLit, *gnolang.FuncLitExpr:
		return kBuilds | kBinds, true
	case *ast.CallExpr, *gnolang.CallExpr: // append, copy, delete and clear write
		return kLeads | kWrites | kHands | kRuns, true
	case *ast.AssignStmt, *gnolang.AssignStmt:
		return kWrites | kBinds, true
	case *ast.IncDecStmt, *gnolang.IncDecStmt:
		return kWrites, true
	case *ast.ValueSpec, *ast.FuncDecl, *gnolang.ValueDecl, *gnolang.FuncDecl:
		return kBinds, true
	case *ast.RangeStmt, *gnolang.RangeStmt:
		return kWrites | kBinds | kLoops, true
	case *ast.ForStmt, *gnolang.ForStmt:
		return kLoops, true
	case *ast.TypeSwitchStmt, *gnolang.SwitchStmt: // one node for both switches there
		return kBinds | kBranches, true
	case *ast.IfStmt, *ast.SwitchStmt, *ast.CaseClause,
		*gnolang.IfStmt, *gnolang.IfCaseStmt, *gnolang.SwitchClauseStmt:
		return kBranches, true
	case *ast.ReturnStmt, *gnolang.ReturnStmt:
		return kHands | kJumps, true
	case *ast.BranchStmt, *ast.LabeledStmt, *ast.DeferStmt, *gnolang.BranchStmt, *gnolang.DeferStmt:
		return kJumps, true // a defer's call is a node of its own
	default:
		return kAny, false
	}
}

// unlistedKind is what unlisted stops the run with.
type unlistedKind struct {
	check string // the function that asked
	n     any
}

func (u unlistedKind) Error() string {
	what := strings.TrimPrefix(fmt.Sprintf("%T", u.n), "*")
	if e, ok := u.n.(ast.Expr); ok {
		what += " " + types.ExprString(e)
	}
	return fmt.Sprintf("unsupported: the check %s has no answer for code of this kind (%s), so nothing is claimed", u.check, what)
}

// at says where n stands in files, which paths name; "" when it is in none.
func (u unlistedKind) at(files []*gnolang.FileNode, paths []string) (where string) {
	for i, f := range files {
		gnolang.Transcribe(f, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node,
			_ gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if any(n) == u.n && where == "" {
				where = fmt.Sprintf("%s:%d: ", paths[i], n.GetSpan().Pos.Line)
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return where
}

// goOn, deferred, is for a walk that goes on after the parser's own code gives
// up on a node. A check without an answer stops the run all the same.
func goOn() {
	if u, ok := recover().(unlistedKind); ok {
		panic(u)
	}
}

// unlisted is the last answer of a check over kinds of code: n may be left out only
// if its kind does nothing in cares.
func unlisted(n any, cares does) {
	d, known := doing(n)
	if known && d&cares == 0 {
		return
	}
	check := "?"
	if pc, _, _, ok := runtime.Caller(1); ok {
		check = runtime.FuncForPC(pc).Name()
		check = check[strings.LastIndex(check, ".")+1:]
	}
	panic(unlistedKind{check: check, n: n})
}
