package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"hash/fnv"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/tm2/pkg/std"
)

// The builtins GnoVM injects into every package before type-checking, copied
// from gnovm/pkg/gnolang/gotypecheck.go (gnoBuiltinsGno0p9 and
// makeGnoBuiltins). They define Gno's own vocabulary -- `realm`, `address`,
// `cross` -- which is not Go. If gnovm's copy changes, this one must follow.
const gnoBuiltinsPkg = "gnobuiltins/gno0p9"

const gnoBuiltinsSource = `package gno0p9
type realm interface {
    Address() address
    PkgPath() string
    Previous() realm
    IsCode() bool
    IsUser() bool
    IsUserCall() bool
    IsUserRun() bool
    IsEphemeral() bool
    IsCurrent() bool
    Sub(subpath string) realm
    Subpath() string
    String() string
}
type Realm = realm

type address string
func (a address) String() string { return string(a) }
func (a address) IsValid() bool { return false } // shim
type Address = address
`

// shimFuncs are the functions builtinsFile adds to every package.
var shimFuncs = map[string]bool{"istypednil": true, "cross": true, "revive": true}

func builtinsFile(pkgName string) *std.MemFile {
	return &std.MemFile{
		Name: ".gnobuiltins.gno",
		Body: "package " + pkgName + `
import "` + gnoBuiltinsPkg + `"

func istypednil(x any) bool { return false } // shim
func cross(rlm realm) realm { return rlm } // shim
func revive[F any](fn F) any { return nil } // shim
type realm = gno0p9.Realm
type address = gno0p9.Address
`,
	}
}

// typeIndex holds go/types results, keyed by source position, so the
// translator can ask for the type of a gnolang node (which carries a span)
// without the two ASTs having to share node identity.
// Nested expressions share a start position -- in `z.arr[0]` the ident, the
// selector and the index expression all begin at the same column -- so the
// index is keyed by the whole span, with a narrowest-match fallback.
type typeIndex struct {
	// realm is the file's package path (realmPathOf), "" when unknown.
	realm     string
	bySpan    map[[4]int]types.Type
	narrowest map[[2]int]types.Type
	// Constants by their whole span: which expression a value belongs to
	// has to be exact, because inlining one for a neighbour is silent.
	constBySpan map[[4]int]constant.Value
	// Constant expressions whose go/types value may differ from the VM's.
	inexact map[[4]int]bool
	// badConst is every constant built from a rounded value, in any package;
	// pointed is every pointer and slice type this package or an import has a
	// value of, by name.
	pointed map[string]bool
	// takes are the types outside code hands to this package: see setOutside.
	takes []types.Type
	// badLen holds lines whose array length is built from one.
	badConst map[*types.Const]bool
	badLen   []int
	// runeInts holds lines where a constant has another type on the VM.
	runeInts []int
	// vmTypes holds the places otherOnVM finds.
	vmTypes     []lineMsg
	swallowed   *swallowed      // see findSwallowed
	modelWrites []modelWrite    // see findModelWrites
	libs        *swallows       // what the libraries may do
	modelHeld   map[string]bool // library types whose stored values the package reads and others may hold
	heldRuns    map[string]bool // see noteHeldRuns
	once        []onceField     // of this package and those it imports
	// Package names by their whole span, for the same reason.
	pkgSpan map[[4]int]bool

	// Starts that more than one expression begins at. Several indexes are
	// keyed by start alone, which is safe exactly when nothing else starts
	// there; where something does, the answer may belong to a different
	// expression and is withheld rather than guessed.
	shared  map[[2]int]bool
	seenEnd map[[2]int][2]int
	// The end each start-keyed entry was recorded with, so a lookup can
	// tell "the thing I asked about" from "something else starting here".
	entryEnd map[string][2]int
	// Every expression starting at a position, with its end, so a span the
	// exact index misses can be answered with the widest one that fits
	// rather than the smallest one that happens to start there.
	fromStart map[[2]int][]spanned
	// Functions and constants whose declaration is in another file: a call to
	// one needs a stub, because we emit a single file, not the whole package.
	externFunc  map[[2]int]map[string]*types.Func
	externConst map[[2]int]*types.Const
	pkgName     map[[2]int]bool
	// The declaration text of the package, before any body: what an opaque
	// call may name (T235, sealedType).
	declText string
	// Import paths the importer resolved under gnovm/stdlibs, so a premise
	// binds to the shipped package by origin, not merely by path (T250).
	stdlibPkg map[string]bool
	// Package names whose import no root holds, by whole span, to the path.
	missingPkg map[[4]int]string
	// What this file's import names stand for: the alias, or the package's own.
	fileImports map[string]*types.Package
	// The signature of whatever is called at a position, so an argument can
	// be coerced to the parameter type the callee declares.
	sigAt map[[2]int]map[string]*types.Signature
	// Every method selection, so a promoted method is named after the type
	// that declares it rather than the receiver's static type.
	methodAt map[[2]int]map[string]*types.Func
	// The embedded fields a promoted method is reached through, outermost
	// first. The receiver of the call is that field, not the outer struct.
	embedAt map[[2]int]map[string][]*types.Var
	// Named struct types whose field is selected somewhere in the file: the
	// package can name the cell, so such a type is not sealed (T235r2 A).
	fieldReceiver map[string]bool
	// Constant-valued expressions, so a constant from another package can be
	// inlined instead of named.
	constAt map[[2]int]constant.Value
	// Positions where the expression denotes a type, so T(x) is read as a
	// conversion rather than a call.
	isTypeAt map[[2]int]bool
	// Uses of a package-level variable: Viper has no globals, so each one is
	// declared as a function standing for any value of its type.
	globalVar map[[2]int]bool
	localVar  map[[2]int]bool // an identifier bound by a local (parameter, :=, var, range...), not the package
	// Names resolving to types.Universe: the only sound test for a builtin,
	// since a package variable can carry the same name (challenge6 N1).
	universeAt map[[2]int]bool
	// Identifiers that declare a variable (a Def), so `a, x := f()` can tell
	// a new a from an assignment to the a already in scope.
	defVar map[[2]int]bool
	// Alpha-renames for sibling-scope local variables in the same function
	// that share a Gno name with different types (Viper has one flat scope per
	// method). Keyed by (line, col) of the identifier in this file.
	localRename map[[2]int]string
	// The go/types object an identifier names, by its whole span, so a call
	// is resolved by object rather than by the name the translation generates.
	objectBySpan map[[4]int]types.Object
	// Package-level variables declared in THIS file, by name: a declaration
	// node may carry no span, so its object is reached by name instead.
	pkgVars map[string]*types.Var
	// The checked package, so a specification can resolve names the same way
	// the program does rather than by guessing from the text.
	pkg *types.Package
	// Every type the checker recorded for the package (values of info.Types),
	// for the interface reach union (T223): imported and unnamed types too.
	candidates []types.Type
	// Package-scope type names the injected builtins file declares (realm,
	// address): a fixture's synthetic names, not candidate dynamic types.
	builtinTypes map[string]bool
	// Memoized answers for the interface reach union (T223): the candidates
	// of an interface, and whether a type contains an Invalid one.
	ifaceCands map[string][]types.Type
	invalid    map[types.Type]bool
	// The interface reach union's work budget for the current forget; a reach
	// that would exceed it refuses rather than run without a bound (T223).
	ifaceSteps int
	// Imported packages' parsed files, by package path: the frozen-state
	// scan (frozen.go) reads a /p/ callee's body from here.
	impAST map[string][]*ast.File
	// retypes is where imported code converts a pointer to one of another type.
	retypes map[*ast.CallExpr]string
	// What each identifier in those files refers to (objectOf), and the files
	// builtinsFile added to them.
	impObjects map[*ast.Ident]types.Object
	shimFiles  map[*ast.File]bool
	// Types and type-switch variables of those files, and the index of every body (whowrites.go).
	impTypes     map[ast.Expr]types.TypeAndValue
	impImplicits map[ast.Node]types.Object
	putAs        map[ast.Node][]retype // the imports' (noteRetypes)
	ownPutAs     map[ast.Node][]retype // see retypesOf
	fromOutside    []types.Type          // see madeElsewhere
	fromOutsideSet bool
	shares       *packageCheck // with its sibling files
	written      *packageCheck // the same of the source, before inPlainGno
	// Uses of locals holding a /p/ package variable's pointer, and names of
	// /p/ packages: a method call that writes through one writes frozen
	// state (frozen.go).
	stateAt      map[[2]int]bool
	pPkgAt       map[[2]int]bool
	ok           bool
	hits, misses int
	// This package's functions and methods used as values in its OTHER
	// files: each escapes, and is proved as an entry where it is declared.
	escapesElsewhere map[*types.Func]map[string]bool // and the files that use each
	siblings         []string                        // the package's other files, by base name (T110)
	// Imported packages one of this package's function values escapes into
	// (handed to, or stored in one of their types), by path, to the site.
	escapedInto map[string]string
	// Spans (any file) where a function-holding value becomes an interface.
	funcIface map[[4]int]bool
	self      string // the file's base name
	dir       string // and its directory
	// This package's parsed go/ast and type info, kept so the nopanic walk
	// can inspect a body's forms before translation (it only refuses more).
	goFiles []*ast.File
	goFset  *token.FileSet
	goInfo  *types.Info
	stands  map[string]string // names the plain layer made: the text each stands for
	// Lines the plain layer has no form for, and why.
	notPlain map[int]string
	// crowded's and detachedSpecs' refusals of the source as it was written: the
	// plain layer may give a line inside a statement one to stand above.
	misplaced []string
	asPure    map[int]bool // functions the layer left alone as pure
	goErrs    int          // what the checker complained of, and went on
	// The package file carrying a line directive (or one that could not be
	// read): every position keyed from this package is then untrustworthy.
	lineDirective string
}

// recordedFor reports whether a start-keyed entry was written for exactly
// the span being asked about, which is what tells it apart from a longer
// expression that merely begins in the same place.
func (ti *typeIndex) recordedFor(index string, start [2]int, span gnolang.Span) bool {
	end, ok := ti.entryEnd[index+key2(start)]
	return ok && end == [2]int{span.End.Line, span.End.Column}
}

// note remembers the span a start-keyed entry belongs to.
func (idx *typeIndex) note(index string, start, end [2]int) {
	idx.entryEnd[index+key2(start)] = end
}

func key2(p [2]int) string { return fmt.Sprintf("@%d:%d", p[0], p[1]) }

// externFuncAt names the function called at span when it is declared outside
// the file under translation.
func (ti *typeIndex) externFuncAt(span gnolang.Span, want string) *types.Func {
	if ti == nil || !ti.ok {
		return nil
	}
	// By start, because the caller asks "what is called here" with the
	// whole call's span while the entry was recorded at the name's -- but
	// a chain starts once and selects twice. `rlm.Previous().Address()`
	// recorded both at `rlm`, and whichever the map handed back decided
	// what Previous() was declared to return. The selected name settles it.
	return pickFunc(ti.externFunc[[2]int{span.Pos.Line, span.Pos.Column}], want)
}

// pickFunc chooses the entry the caller named. One entry and no name is
// the unambiguous case; a name that is not there is a question about
// something this index did not record.
func pickFunc(at map[string]*types.Func, want string) *types.Func {
	if fn, ok := at[want]; ok {
		return fn
	}
	if len(at) == 1 && want == "" {
		for _, fn := range at {
			return fn
		}
	}
	return nil
}

func (ti *typeIndex) externConstAt(span gnolang.Span) *types.Const {
	if ti == nil || !ti.ok {
		return nil
	}
	// Deliberately by start: the caller asks "what is called here" with
	// the whole call's span, and the entry was recorded at the name's. The
	// guard below belongs to questions about one expression, not to this.
	return ti.externConst[[2]int{span.Pos.Line, span.Pos.Column}]
}

// signatureAt gives the signature of the function called at span.
func (ti *typeIndex) signatureAt(span gnolang.Span, want string) *types.Signature {
	if ti == nil || !ti.ok {
		return nil
	}
	// By start, and by the name selected: see externFuncAt.
	at := ti.sigAt[[2]int{span.Pos.Line, span.Pos.Column}]
	if sig, ok := at[want]; ok {
		return sig
	}
	if len(at) == 1 && want == "" {
		for _, sig := range at {
			return sig
		}
	}
	return nil
}

// isGlobal reports whether the identifier at span names a package-level
// variable rather than a local.
func (ti *typeIndex) isGlobal(span gnolang.Span) bool {
	if ti == nil || !ti.ok {
		return false
	}
	start := [2]int{span.Pos.Line, span.Pos.Column}
	// Where more than one expression begins here, the answer is only this
	// expression's if it was recorded for this exact span.
	if ti.shared[start] && !ti.recordedFor("globalVar", start, span) {
		return false
	}
	return ti.globalVar[start]
}

// isLocalVar: the identifier at span is bound by a local of this file
// (go/types' own resolution), whatever the package scope declares by that name.
func (ti *typeIndex) isLocalVar(span gnolang.Span) bool {
	return ti != nil && ti.ok && ti.localVar[[2]int{span.Pos.Line, span.Pos.Column}]
}

// notLocal: the name at exactly this span is a package's constant, variable or
// function, so no variable of the body, whatever that one is called.
func (ti *typeIndex) notLocal(span gnolang.Span) bool {
	switch o := ti.objectAt(span).(type) {
	case *types.Const, *types.Func:
		return o.Pkg() != nil && o.Parent() == o.Pkg().Scope()
	case *types.Var:
		return !o.IsField() && o.Pkg() != nil && o.Parent() == o.Pkg().Scope()
	}
	return false
}

// declaredIn: v's declaration lies within span.
func (ti *typeIndex) declaredIn(v *types.Var, span gnolang.Span) bool {
	p := ti.goFset.Position(v.Pos())
	after := p.Line > span.Pos.Line || p.Line == span.Pos.Line && p.Column >= span.Pos.Column
	before := p.Line < span.End.Line || p.Line == span.End.Line && p.Column < span.End.Column
	return after && before
}

// isBuiltin reports whether the name at span resolves to an object in
// types.Universe; a package variable or local with the same name does not.
func (ti *typeIndex) isBuiltin(span gnolang.Span) bool {
	if ti == nil || !ti.ok {
		return false
	}
	start := [2]int{span.Pos.Line, span.Pos.Column}
	if ti.shared[start] && !ti.recordedFor("universe", start, span) {
		return false
	}
	return ti.universeAt[start]
}

// isUniverse reports whether name e resolves to the predeclared universe object
// want (nil, true, false, make, new, ...). Synthetic nodes (Line == 0)
// constructed by the translator itself always denote the universe object.
func (ti *typeIndex) isUniverse(e *gnolang.NameExpr, want string) bool {
	if e == nil || string(e.Name) != want {
		return false
	}
	if e.GetSpan().Pos.Line == 0 {
		return true
	}
	return ti.isBuiltin(e.GetSpan())
}

// redefines reports whether the name at span, on the left of a :=, names a
// variable already in scope rather than declaring one (unknown: false).
func (ti *typeIndex) redefines(span gnolang.Span) bool {
	if ti == nil || !ti.ok {
		return false
	}
	return !ti.defVar[[2]int{span.Pos.Line, span.Pos.Column}]
}

// denotesType reports whether the expression at span is a type name.
func (ti *typeIndex) denotesType(span gnolang.Span) bool {
	if ti == nil || !ti.ok {
		return false
	}
	start := [2]int{span.Pos.Line, span.Pos.Column}
	// "Is THIS expression a type" is about one expression, so where more
	// than one begins here the answer is only this one's if it was
	// recorded for this exact span. Asking wider is how `binary.BigEndian`
	// came to look like a package.
	if ti.shared[start] && !ti.recordedFor("isTypeAt", start, span) {
		return false
	}
	return ti.isTypeAt[start]
}

// constantAt gives the value of a constant expression at span.
func (ti *typeIndex) constantAt(span gnolang.Span) constant.Value {
	if ti.inexactAt(span) {
		return nil // the translator's constantAt refuses it instead
	}
	return ti.constantRaw(span)
}

// constantRaw is constantAt without the exactness check.
func (ti *typeIndex) constantRaw(span gnolang.Span) constant.Value {
	if ti == nil || !ti.ok {
		return nil
	}
	// Exact span only. Keying by the start alone conflates expressions that
	// begin together, and `x++` desugars to a synthetic 1 that inherits the
	// statement's position -- so `l.size++` had the field read replaced by
	// the increment's own literal.
	if v, ok := ti.constBySpan[[4]int{span.Pos.Line, span.Pos.Column, span.End.Line, span.End.Column}]; ok {
		return v
	}
	return nil
}

// badLenLines is nil-safe access to badLen.
func (ti *typeIndex) badLenLines() []int {
	if ti == nil {
		return nil
	}
	return ti.badLen
}

// inexactAt reports whether the constant at span was computed, somewhere
// along the way, from a value go/constant had to round.
func (ti *typeIndex) inexactAt(span gnolang.Span) bool {
	return ti != nil && ti.inexact[[4]int{span.Pos.Line, span.Pos.Column, span.End.Line, span.End.Column}]
}

// methodOf names the method selected at span.
func (ti *typeIndex) methodOf(span gnolang.Span, want string) *types.Func {
	if ti == nil || !ti.ok {
		return nil
	}
	return pickFunc(ti.methodAt[[2]int{span.Pos.Line, span.Pos.Column}], want)
}

// embedPath names the embedded fields the method at span is reached
// through, outermost first. Empty when the method is declared on the
// receiver's own type.
func (ti *typeIndex) embedPath(span gnolang.Span, want string) []*types.Var {
	if ti == nil || !ti.ok {
		return nil
	}
	start := [2]int{span.Pos.Line, span.Pos.Column}
	m := ti.embedAt[start]
	if m == nil {
		return nil
	}
	// Start-keyed, so the entry has to be for exactly this span: a longer
	// expression beginning in the same place is a different selection, and
	// applying its path would project a receiver that was never embedded.
	if !ti.recordedFor("embedAt:"+want, start, span) {
		return nil
	}
	return m[want]
}

// embedPathOf turns a selection's index path into the fields it walks,
// dropping the last step, which is the method itself. It returns nil when
// any step is not a plain struct field, so the caller refuses rather than
// guessing at a shape it cannot name.
func embedPathOf(sel *types.Selection) []*types.Var {
	return embedFields(sel.Recv(), sel.Index())
}

// embedFields is embedPathOf over a LookupFieldOrMethod index path, which
// the specification translator gets instead of a Selection.
func embedFields(recv types.Type, idx []int) []*types.Var {
	if len(idx) < 2 {
		return nil
	}
	cur := recv
	var path []*types.Var
	for _, i := range idx[:len(idx)-1] {
		if ptr, ok := cur.Underlying().(*types.Pointer); ok {
			cur = ptr.Elem()
		}
		st, ok := cur.Underlying().(*types.Struct)
		if !ok || i >= st.NumFields() {
			return nil
		}
		f := st.Field(i)
		path = append(path, f)
		cur = f.Type()
	}
	return path
}

// isPackage reports whether the identifier at span is an imported package
// qualifier rather than a value.
func (ti *typeIndex) isPackage(span gnolang.Span) bool {
	if ti == nil || !ti.ok {
		return false
	}
	// Exact span. A package name is one identifier, so asking about
	// `binary.BigEndian` -- which starts where `binary` does -- must not
	// answer yes: that made `binary.BigEndian.PutUint64` look like a
	// package-qualified call and lose its receiver.
	return ti.pkgSpan[[4]int{span.Pos.Line, span.Pos.Column, span.End.Line, span.End.Column}]
}

// missingImport is the import path of a package name no root holds, or "".
func (ti *typeIndex) missingImport(span gnolang.Span) string {
	if ti == nil || !ti.ok {
		return ""
	}
	return ti.missingPkg[[4]int{span.Pos.Line, span.Pos.Column, span.End.Line, span.End.Column}]
}

// objectAt is the go/types object the identifier at span names, when known.
func (ti *typeIndex) objectAt(span gnolang.Span) types.Object {
	if ti == nil || !ti.ok {
		return nil
	}
	return ti.objectBySpan[[4]int{span.Pos.Line, span.Pos.Column, span.End.Line, span.End.Column}]
}

// fieldKey: x is the field name of a struct literal, not a value; the key of a
// map or slice literal is an expression like any other.
func (ti *typeIndex) fieldKey(x *gnolang.NameExpr, ftype gnolang.TransField) bool {
	if ftype != gnolang.TRANS_COMPOSITE_KEY {
		return false
	}
	switch o := ti.objectAt(x.GetSpan()).(type) {
	case nil:
		return true
	case *types.Var:
		return o.IsField()
	}
	return false
}

func (ti *typeIndex) at(span gnolang.Span) types.Type {
	if ti == nil || !ti.ok {
		return nil
	}
	if t, ok := ti.bySpan[[4]int{span.Pos.Line, span.Pos.Column, span.End.Line, span.End.Column}]; ok {
		ti.hits++
		return t
	}
	// Nested expressions share a start: `c.ctx`, `c.ctx.T` and `c.ctx.T()`
	// all begin at `c`. Answering with the smallest one gives an inner
	// expression's type for an outer expression's span, which is how a
	// method on a chained call got attributed to the wrong receiver. The
	// widest one that still fits inside the span asked about is the one
	// meant; the smallest stays as a last resort.
	start := [2]int{span.Pos.Line, span.Pos.Column}
	want := [2]int{span.End.Line, span.End.Column}
	var best types.Type
	var bestEnd [2]int
	for _, c := range ti.fromStart[start] {
		if after(c.end, want) {
			continue // reaches past what was asked about
		}
		if best == nil || after(c.end, bestEnd) {
			best, bestEnd = c.typ, c.end
		}
	}
	if best != nil {
		ti.hits++
		return best
	}
	if t, ok := ti.narrowest[start]; ok {
		ti.hits++
		return t
	}
	ti.misses++
	return nil
}

// spanned is one expression's end and type, for the per-start index.
type spanned struct {
	end [2]int
	typ types.Type
}

// after reports whether one (line, column) is past another.
func after(a, b [2]int) bool {
	return a[0] > b[0] || (a[0] == b[0] && a[1] > b[1])
}

// packageCheck is one type-check of a whole package. Its files share it, so a
// type, a function or a mark on one is the same thing in each of them.
type packageCheck struct {
	given     []*std.MemFile
	files     []*std.MemFile // and their siblings
	directive string         // see packageFilesInfo
	path      string
	home      string // its real path, "" when unknown
	dir       string // where it is read from
	gofset    *token.FileSet
	gofs      []*ast.File
	info      *types.Info
	imp       *gnoImporter
	pkg       *types.Package
	errs      int
	inits     int // of errs, those that say init(cur realm) is not Go
	code      *codeIndex // see codeIndexOf
	modelled  map[string]bool // library types whose hidden fields a shipped model is about
}

// checkTypes is checkFiles for a file translated alone.
func checkTypes(path string, src []byte) *typeIndex {
	return checkFiles([]string{path}, [][]byte{src})[0]
}

// checkFiles type-checks the package the files at paths belong to -- every
// .gno in their directory, since a type is usually declared in a sibling file
// -- the way GnoVM does: as a mem package through gnolang.GoParseMemPackage,
// then go/types. Type errors are tolerated: a partially typed package still
// gives the translator far more than it can infer on its own.
func checkFiles(paths []string, srcs [][]byte) []*typeIndex {
	out := make([]*typeIndex, len(paths))
	for i, path := range paths {
		if out[i] != nil {
			continue
		}
		abs, _ := filepath.Abs(path)
		var with []int // the files of one package: a -realms file is one alone
		for j := i; j < len(paths); j++ {
			other, _ := filepath.Abs(paths[j])
			if j == i || filepath.Dir(other) == filepath.Dir(abs) && packageName(srcs[j]) == packageName(srcs[i]) &&
				!realmFileSet[abs] && !realmFileSet[other] {
				with = append(with, j)
			}
		}
		given := make([]*std.MemFile, len(with))
		for k, j := range with {
			given[k] = &std.MemFile{Name: filepath.Base(paths[j]), Body: string(srcs[j])}
		}
		pc := checkPackage(path, given)
		for _, j := range with {
			out[j] = pc.index(paths[j], srcs[j])
		}
	}
	return out
}

func checkPackage(path string, given []*std.MemFile) *packageCheck {
	files, directive := packageFilesInfo(path, given)
	return checkWith(path, given, files, directive)
}

// checkWith is checkPackage where files are all the package has.
func checkWith(path string, given, files []*std.MemFile, directive string) *packageCheck {
	name := packageName([]byte(given[0].Body))
	c := &packageCheck{path: "gno.land/p/translated/" + name, dir: path, given: given, files: files, directive: directive}
	paths, srcs := make([]string, len(given)), make([]string, len(given))
	for i, f := range given {
		paths[i], srcs[i] = filepath.Join(filepath.Dir(path), f.Name), f.Body
	}
	c.home, _ = packagePath(paths, srcs)
	mpkg := &std.MemPackage{Name: name, Path: c.path, Files: c.files, Type: gnolang.MPUserProd}
	gofset, _, gofs, _, _, err := gnolang.GoParseMemPackage(mpkg, nil)
	if err != nil || len(gofs) == 0 {
		return c
	}
	c.gofset, c.gofs = gofset, gofs
	c.info = &types.Info{
		Types:     map[ast.Expr]types.TypeAndValue{},
		Defs:      map[*ast.Ident]types.Object{},
		Implicits: map[ast.Node]types.Object{},
		Uses:      map[*ast.Ident]types.Object{},
		// x.M(): a method selection is recorded here rather than in Uses.
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	c.imp = newGnoImporter(path)
	conf := types.Config{
		Error: func(err error) { // keep going on what cannot be resolved
			c.errs++
			if strings.Contains(err.Error(), "func init must have no arguments") {
				c.inits++
			}
		},
		Importer:                 c.imp,
		DisableUnusedImportCheck: true,
	}
	c.pkg, _ = conf.Check(c.path, gofset, gofs, c.info)
	spreadArgs(slices.DeleteFunc(slices.Clone(gofs), func(f *ast.File) bool { // inPlainGno splits those given
		name := filepath.Base(gofset.Position(f.Pos()).Filename)
		return slices.ContainsFunc(given, func(g *std.MemFile) bool { return g.Name == name })
	}), c.info, c.pkg)
	return c
}

// index is what the translator asks by position in the file at path.
func (c *packageCheck) index(path string, src []byte) *typeIndex {
	if c.info == nil {
		return &typeIndex{lineDirective: c.directive}
	}
	files, directive, gofset, gofs, info, imp, checked, errs := c.files, c.directive, c.gofset, c.gofs, c.info, c.imp, c.pkg, c.errs

	// Index only this file's positions: the fset spans the whole package, and
	// line/column repeat across its files.
	self := filepath.Base(path)
	idx := &typeIndex{
		shares:        c,
		self:          self,
		bySpan:        map[[4]int]types.Type{},
		narrowest:     map[[2]int]types.Type{},
		constBySpan:   map[[4]int]constant.Value{},
		pkgSpan:       map[[4]int]bool{},
		missingPkg:    map[[4]int]string{},
		fileImports:   map[string]*types.Package{},
		shared:        map[[2]int]bool{},
		seenEnd:       map[[2]int][2]int{},
		entryEnd:      map[string][2]int{},
		fromStart:     map[[2]int][]spanned{},
		externFunc:    map[[2]int]map[string]*types.Func{},
		externConst:   map[[2]int]*types.Const{},
		pkgName:       map[[2]int]bool{},
		sigAt:         map[[2]int]map[string]*types.Signature{},
		methodAt:      map[[2]int]map[string]*types.Func{},
		embedAt:       map[[2]int]map[string][]*types.Var{},
		constAt:       map[[2]int]constant.Value{},
		isTypeAt:      map[[2]int]bool{},
		globalVar:     map[[2]int]bool{},
		localVar:      map[[2]int]bool{},
		universeAt:    map[[2]int]bool{},
		defVar:        map[[2]int]bool{},
		objectBySpan:  map[[4]int]types.Object{},
		pkgVars:       map[string]*types.Var{},
		pkg:           checked,
		stdlibPkg:     imp.stdlib,
		impAST:        imp.astFiles,
		retypes:       imp.retypes,
		impObjects:    imp.objects,
		shimFiles:     imp.shimFiles,
		impTypes:      imp.types,
		impImplicits:  imp.implicits,
		putAs:         imp.putAs,
		goFiles:       gofs,
		goFset:        gofset,
		goInfo:        info,
		goErrs:        errs,
		ok:            true,
		realm:         c.home,
		dir:           filepath.Dir(path),
		lineDirective: directive,
	}
	// The synthetic names the builtins file adds are not dynamic types.
	if checked != nil {
		for _, name := range checked.Scope().Names() {
			if obj := checked.Scope().Lookup(name); obj != nil && obj.Pos().IsValid() &&
				filepath.Base(gofset.Position(obj.Pos()).Filename) == ".gnobuiltins.gno" {
				if idx.builtinTypes == nil {
					idx.builtinTypes = map[string]bool{}
				}
				idx.builtinTypes[name] = true
			}
		}
	}
	ends := map[[2]int][2]int{}
	// The whole package's recorded types, sorted by identity so the interface
	// reach union is deterministic (T223).
	seenCand := map[string]bool{}
	for expr, tv := range info.Types {
		if tv.Type == nil || tv.IsBuiltin() || filepath.Base(gofset.Position(expr.Pos()).Filename) == ".gnobuiltins.gno" {
			continue // nil, a built-in name, and the injected shims' realm or type parameter are not candidates
		}
		if k := identityTypeString(tv.Type); !seenCand[k] {
			seenCand[k] = true
			idx.candidates = append(idx.candidates, tv.Type)
		}
	}
	sort.Slice(idx.candidates, func(i, j int) bool {
		return identityTypeString(idx.candidates[i]) < identityTypeString(idx.candidates[j])
	})
	noteImport := func(n ast.Node, obj types.Object) {
		if pn, ok := obj.(*types.PkgName); ok && filepath.Base(gofset.Position(n.Pos()).Filename) == self {
			idx.fileImports[pn.Name()] = pn.Imported()
		}
	}
	for id, obj := range info.Defs {
		noteImport(id, obj)
	}
	for n, obj := range info.Implicits {
		noteImport(n, obj)
	}
	for expr, tv := range info.Types {
		p := gofset.Position(expr.Pos())
		e := gofset.Position(expr.End())
		if filepath.Base(p.Filename) != self {
			continue
		}
		start := [2]int{p.Line, p.Column}
		end := [2]int{e.Line, e.Column}
		// Two expressions can hold the same exact span: desugaring `x++`
		// gives its synthetic 1 the operand's position, so a literal sits
		// on top of the identifier. The identifier is the program's own
		// text and the literal is an artefact, so the literal never wins.
		if prev, seen := idx.seenEnd[start]; seen && prev != end {
			idx.shared[start] = true
		}
		idx.seenEnd[start] = end

		key := [4]int{p.Line, p.Column, e.Line, e.Column}
		_, isLit := expr.(*ast.BasicLit)
		_, taken := idx.bySpan[key]
		if isLit && taken {
			continue
		}
		idx.bySpan[key] = tv.Type
		if tv.Value != nil && !(isLit && taken) {
			idx.constAt[start] = tv.Value
			idx.constBySpan[key] = tv.Value
		}
		// `n++` desugars to a synthetic 1 carrying n's own span, so the
		// span holds both a literal and a variable. Which one info.Types
		// yields first is map order, and when the literal came first the
		// variable read as the constant -- `1 := 1 + 1`. An expression
		// with no constant value of its own clears the span either way.
		if !isLit && tv.Value == nil {
			delete(idx.constBySpan, key)
		}
		if tv.IsType() {
			idx.isTypeAt[start] = true
			idx.note("isTypeAt", start, end)
		}

		idx.fromStart[start] = append(idx.fromStart[start], spanned{end, tv.Type})

		// keep the smallest expression starting here
		if prev, seen := ends[start]; !seen || end[0] < prev[0] ||
			(end[0] == prev[0] && end[1] < prev[1]) {
			ends[start] = end
			idx.narrowest[start] = tv.Type
		}
	}

	// Defining and referring identifiers are not expressions in info.Types,
	// so the left of `a, b := f()` would otherwise have no type at all.
	// Declared outside the file under translation -- in another package, or
	// in a sibling file. Base names are not enough: two packages may both
	// have a whitelist.gno.
	elsewhere := func(obj types.Object) bool {
		if !obj.Pos().IsValid() {
			return true // a builtin or an imported binary: certainly not here
		}
		if checked == nil || obj.Pkg() != checked {
			return true
		}
		return filepath.Base(gofset.Position(obj.Pos()).Filename) != self
	}
	record := func(id *ast.Ident, obj types.Object) {
		p := gofset.Position(id.Pos())
		if filepath.Base(p.Filename) == self {
			start := [2]int{p.Line, p.Column}
			ie := gofset.Position(id.End())
			idEnd := [2]int{ie.Line, ie.Column}
			if _, seen := idx.objectBySpan[[4]int{p.Line, p.Column, ie.Line, ie.Column}]; !seen {
				idx.objectBySpan[[4]int{p.Line, p.Column, ie.Line, ie.Column}] = obj
			}
			if obj.Parent() == types.Universe {
				idx.universeAt[start] = true
				idx.note("universe", start, idEnd)
			}
			switch o := obj.(type) {
			case *types.Func:
				if elsewhere(o) {
					idx.putFunc(idx.externFunc, start, id.Name, o)
					idx.note("externFunc", start, idEnd)
				}
			case *types.PkgName:
				idx.pkgName[start] = true
				pe := gofset.Position(id.End())
				idx.pkgSpan[[4]int{p.Line, p.Column, pe.Line, pe.Column}] = true
				if path := o.Imported().Path(); imp.missing[path] {
					idx.missingPkg[[4]int{p.Line, p.Column, pe.Line, pe.Column}] = path
				}
			case *types.Var:
				if checked != nil && o.Parent() == checked.Scope() {
					idx.globalVar[start] = true
					if _, taken := idx.pkgVars[o.Name()]; !taken {
						idx.pkgVars[o.Name()] = o
					}
					idx.note("globalVar", start, idEnd)
				} else if !o.IsField() && o.Parent() != nil && o.Pkg() == checked {
					idx.localVar[start] = true
				}
			case *types.Const:
				idx.constAt[start] = o.Val()
				// A named constant's identifier spans exactly its name.
				ie := gofset.Position(id.End())
				idx.constBySpan[[4]int{p.Line, p.Column, ie.Line, ie.Column}] = o.Val()
				if elsewhere(o) {
					idx.externConst[start] = o
					idx.note("externConst", start, idEnd)
				}
			}
		}
		switch obj.(type) {
		case *types.Var, *types.Const:
		default:
			return
		}
		e := gofset.Position(id.End())
		if filepath.Base(p.Filename) != self {
			return
		}
		key := [4]int{p.Line, p.Column, e.Line, e.Column}
		if _, seen := idx.bySpan[key]; !seen {
			idx.bySpan[key] = obj.Type()
		}
		start := [2]int{p.Line, p.Column}
		if _, seen := idx.narrowest[start]; !seen {
			idx.narrowest[start] = obj.Type()
		}
	}
	// x.M() and pkg.F(): go/types records the object under the selected name,
	// but a gnolang SelectorExpr spans from x, so index it there as well.
	for expr := range info.Types {
		sel, ok := expr.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		fn, ok := info.Uses[sel.Sel].(*types.Func)
		if !ok || !elsewhere(fn) {
			continue
		}
		p := gofset.Position(sel.Pos())
		if filepath.Base(p.Filename) == self {
			idx.putFunc(idx.externFunc, [2]int{p.Line, p.Column}, sel.Sel.Name, fn)
		}
	}
	for expr, tv := range info.Types {
		sig, ok := tv.Type.(*types.Signature)
		if !ok {
			continue
		}
		p, pe := gofset.Position(expr.Pos()), gofset.Position(expr.End())
		if filepath.Base(p.Filename) == self {
			idx.putSig([2]int{p.Line, p.Column}, selectedName(expr), sig)
			idx.note("sigAt", [2]int{p.Line, p.Column}, [2]int{pe.Line, pe.Column})
		}
	}
	for sel, selection := range info.Selections {
		if sig, ok := selection.Type().(*types.Signature); ok {
			p, pe := gofset.Position(sel.Pos()), gofset.Position(sel.End())
			if filepath.Base(p.Filename) == self {
				idx.putSig([2]int{p.Line, p.Column}, sel.Sel.Name, sig)
				idx.note("sigAt", [2]int{p.Line, p.Column}, [2]int{pe.Line, pe.Column})
			}
		}
	}
	for sel, selection := range info.Selections {
		p := gofset.Position(sel.Pos())
		if filepath.Base(p.Filename) != self {
			continue
		}
		// Fields are promoted through embedding just as methods are, and
		// reading one off the struct that embeds it names a field nobody
		// declared.
		if path := embedPathOf(selection); len(path) > 0 {
			at := [2]int{p.Line, p.Column}
			if idx.embedAt[at] == nil {
				idx.embedAt[at] = map[string][]*types.Var{}
			}
			if _, taken := idx.embedAt[at][sel.Sel.Name]; !taken {
				idx.embedAt[at][sel.Sel.Name] = path
				pe := gofset.Position(sel.End())
				idx.note("embedAt:"+sel.Sel.Name, at, [2]int{pe.Line, pe.Column})
			}
		}
		if selection.Kind() == types.FieldVal {
			if named, ok := types.Unalias(deref(selection.Recv())).(*types.Named); ok {
				if idx.fieldReceiver == nil {
					idx.fieldReceiver = map[string]bool{}
				}
				idx.fieldReceiver[identityTypeString(named)] = true
			}
		}
		fn, ok := selection.Obj().(*types.Func)
		if !ok {
			continue
		}
		idx.putFunc(idx.methodAt, [2]int{p.Line, p.Column}, sel.Sel.Name, fn)
		if elsewhere(fn) {
			idx.putFunc(idx.externFunc, [2]int{p.Line, p.Column}, sel.Sel.Name, fn)
		}
	}
	for id, obj := range info.Defs {
		if obj != nil {
			record(id, obj)
		}
		if _, ok := obj.(*types.Var); ok {
			if p := gofset.Position(id.Pos()); filepath.Base(p.Filename) == self {
				idx.defVar[[2]int{p.Line, p.Column}] = true
			}
		}
	}
	for id, obj := range info.Uses {
		if obj != nil {
			record(id, obj)
		}
	}
	idx.escapesElsewhere = funcValuesIn(gofs, gofset, info, checked, self)
	for _, f := range gofs {
		if b := filepath.Base(gofset.Position(f.Pos()).Filename); b != self && b != ".gnobuiltins.gno" {
			idx.siblings = append(idx.siblings, b)
		}
	}
	idx.escapedInto, idx.funcIface = escapesInto(gofs, gofset, info, checked, self, imp.callable)
	idx.stateAt, idx.pPkgAt = idx.pStateMarks(gofs, gofset, info, self)
	markInexactConsts(gofs, info, imp.badConst)
	idx.inexact = inexactConstSpans(gofs, gofset, info, self, imp.badConst)
	idx.badConst = imp.badConst
	idx.badLen = badLenLines(gofs, gofset, info, self, imp)
	mr := &mixedRune{info: info, mixed: imp.mixedRunes, badPkg: imp.runeIntPkg}
	mr.mark(gofs)
	idx.runeInts = mr.lines(gofs, gofset, c.path, self, imp)
	idx.vmTypes = otherOnVM(gofs, gofset, info, checked, self)
	notePointed(info, imp.pointed)
	idx.pointed, idx.heldRuns = imp.pointed, imp.heldRuns
	noteSet(gofs, info, imp.set)
	held := map[*types.Package]map[string]bool{}
	for _, f := range append(hiddenFields(ownFiles(gofs, gofset), info), imp.hidden...) {
		if held[f.typ.Pkg()] == nil {
			held[f.typ.Pkg()] = reachableTypes(f.typ.Pkg())
		}
		path := f.typ.Pkg().Path()
		if f.typ.Pkg() == checked {
			path = idx.realm
		}
		if !imp.set[f.fld] && isRealmPath(path) && !held[f.typ.Pkg()][f.typ.Name()] {
			idx.once = append(idx.once, f)
		}
	}
	texts := sidecarTexts()
	for _, f := range files {
		texts = append(texts, f.Body)
	}
	idx.swallowed = findSwallowed(gofs, gofset, info, checked, self, idx.realm, imp.swallows, imp.heldRuns, boundNames(texts))
	idx.modelWrites, idx.modelHeld = findModelWrites(gofs, gofset, info, checked, self, imp.swallows, imp.heldRuns)
	idx.libs = imp.swallows
	idx.localRename = buildLocalRenames(gofs, gofset, info, self)
	return idx
}

// buildLocalRenames alpha-renames distinct local *types.Var objects within a
// function body that share a Gno name with different Go types, so Viper's flat
// per-method local scope never sees one variable declared with two types.
func buildLocalRenames(gofs []*ast.File, fset *token.FileSet, info *types.Info, self string) map[[2]int]string {
	var selfFile *ast.File
	for _, f := range gofs {
		if filepath.Base(fset.Position(f.Pos()).Filename) == self {
			selfFile = f
			break
		}
	}
	if selfFile == nil {
		return nil
	}
	var renameObj map[types.Object]string
	processFunc := func(fn ast.Node) {
		byName := map[string][]*types.Var{}
		seen := map[*types.Var]bool{}
		allNames := map[string]bool{}
		skipNames := map[string]bool{}
		// Parameters, receivers, and named results are already shadowed by
		// decls.go's `_s` pass (which also rewrites loop invariants); leave them
		// alone. Addressed locals (`&x`) live in name-keyed heap cells, so leave
		// them alone as well.
		var addFields func(*ast.FieldList)
		addFields = func(fl *ast.FieldList) {
			if fl == nil {
				return
			}
			for _, f := range fl.List {
				for _, id := range f.Names {
					skipNames[id.Name] = true
					allNames[id.Name] = true
				}
			}
		}
		switch f := fn.(type) {
		case *ast.FuncDecl:
			addFields(f.Recv)
			if f.Type != nil {
				addFields(f.Type.Params)
				addFields(f.Type.Results)
			}
		case *ast.FuncLit:
			if f.Type != nil {
				addFields(f.Type.Params)
				addFields(f.Type.Results)
			}
		default:
			unlisted(f, kAny) // called with these two only
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if n != fn {
				if _, isLit := n.(*ast.FuncLit); isLit {
					return false // handled on its own visit
				}
			}
			if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
				if id, ok := u.X.(*ast.Ident); ok {
					skipNames[id.Name] = true
				}
			}
			id, ok := n.(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			if obj, ok := info.Defs[id].(*types.Var); ok && obj != nil && !obj.IsField() {
				allNames[obj.Name()] = true
				if !seen[obj] {
					seen[obj] = true
					byName[obj.Name()] = append(byName[obj.Name()], obj)
				}
			}
			return true
		})
		for name, vars := range byName {
			if len(vars) < 2 || skipNames[name] {
				continue
			}
			hasConflict := false
			for i := 1; i < len(vars); i++ {
				if vars[0].Type() != nil && vars[i].Type() != nil && !types.Identical(vars[0].Type(), vars[i].Type()) {
					hasConflict = true
					break
				}
			}
			if !hasConflict {
				continue
			}
			sort.Slice(vars, func(i, j int) bool { return vars[i].Pos() < vars[j].Pos() })
			if renameObj == nil {
				renameObj = map[types.Object]string{}
			}
			suffix := 2
			for _, v := range vars[1:] {
				cand := fmt.Sprintf("%s_s%d", name, suffix)
				for allNames[cand] {
					suffix++
					cand = fmt.Sprintf("%s_s%d", name, suffix)
				}
				allNames[cand] = true
				renameObj[v] = cand
				suffix++
			}
		}
	}
	ast.Inspect(selfFile, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			processFunc(n)
		default:
			unlisted(n, 0) // no function
		}
		return true
	})
	if len(renameObj) == 0 {
		return nil
	}
	out := map[[2]int]string{}
	record := func(id *ast.Ident, obj types.Object) {
		if newName, ok := renameObj[obj]; ok {
			p := fset.Position(id.Pos())
			if filepath.Base(p.Filename) == self {
				out[[2]int{p.Line, p.Column}] = newName
			}
		}
	}
	for id, obj := range info.Defs {
		record(id, obj)
	}
	for id, obj := range info.Uses {
		record(id, obj)
	}
	return out
}

// pStateMarks finds the identifiers whose value is /p/ package state: names
// of /p/ packages, and locals assigned a pointer/ref/value-with-ref from one
// (including through /p/ getters), plus their uses.
func (ti *typeIndex) pStateMarks(gofs []*ast.File, fset *token.FileSet, info *types.Info, self string) (map[[2]int]bool, map[[2]int]bool) {
	pPkgAt := map[[2]int]bool{}
	for id, obj := range info.Uses {
		pn, ok := obj.(*types.PkgName)
		if !ok || !isLibPath(pn.Imported().Path()) {
			continue
		}
		if p := fset.Position(id.Pos()); filepath.Base(p.Filename) == self {
			pPkgAt[[2]int{p.Line, p.Column}] = true
		}
	}
	stateObjs := map[types.Object]bool{}
	var fromPSlot func(e ast.Expr, slot int) bool
	fromP := func(e ast.Expr) bool { return fromPSlot(e, 0) }
	fromPSlot = func(e ast.Expr, slot int) bool {
		for {
			p, ok := e.(*ast.ParenExpr)
			if !ok {
				break
			}
			e = p.X
		}
		switch x := e.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if _, isPkg := info.Uses[id].(*types.PkgName); isPkg {
					p := fset.Position(id.Pos())
					return pPkgAt[[2]int{p.Line, p.Column}]
				}
			}
			return fromP(x.X)
		case *ast.IndexExpr:
			return fromP(x.X)
		case *ast.StarExpr:
			return fromP(x.X)
		case *ast.SliceExpr:
			return fromP(x.X)
		case *ast.TypeAssertExpr:
			return fromP(x.X)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				return fromP(x.X)
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if fn, ok := info.Uses[sel.Sel].(*types.Func); ok && fn.Pkg() != nil {
					p := fn.Pkg().Path()
					if isLibPath(p) && ti.funcReturnsPStateSlotAST(fn, slot, map[string]bool{}) {
						return true
					}
				}
				if id, ok := sel.X.(*ast.Ident); ok {
					if _, isPkg := info.Uses[id].(*types.PkgName); !isPkg && fromP(sel.X) {
						return true
					}
				} else if fromP(sel.X) {
					return true
				}
			}
			for _, a := range x.Args {
				if fromP(a) {
					return true
				}
			}
		case *ast.Ident:
			return stateObjs[info.Uses[x]]
		case *ast.CompositeLit, *ast.FuncLit: // new: keptByOwn (whowrites.go) follows what is put in it
		default:
			unlisted(x, kValue) // leads to no object
		}
		return false
	}
	for pass := 0; pass < 3; pass++ {
		changed := false
		for _, f := range gofs {
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					if len(x.Lhs) == len(x.Rhs) {
						for i, l := range x.Lhs {
							if markPState(info, stateObjs, l, x.Rhs[i], fromP) {
								changed = true
							}
						}
					} else if len(x.Rhs) == 1 && len(x.Lhs) > 0 {
						for i, l := range x.Lhs {
							idx := i
							if markPState(info, stateObjs, l, x.Rhs[0], func(e ast.Expr) bool { return fromPSlot(e, idx) }) {
								changed = true
							}
						}
					}
				case *ast.ValueSpec:
					if len(x.Names) == len(x.Values) {
						for i, id := range x.Names {
							if markPState(info, stateObjs, id, x.Values[i], fromP) {
								changed = true
							}
						}
					} else if len(x.Values) == 1 && len(x.Names) > 1 {
						for i, id := range x.Names {
							idx := i
							if markPState(info, stateObjs, id, x.Values[0], func(e ast.Expr) bool { return fromPSlot(e, idx) }) {
								changed = true
							}
						}
					}
				case *ast.RangeStmt, *ast.IncDecStmt, *ast.TypeSwitchStmt, *ast.FuncLit, *ast.FuncDecl, *ast.CallExpr:
					// keptByOwn (whowrites.go) follows what goes round through them
				default:
					unlisted(x, kBinds|kWrites) // gives no name a value
				}
				return true
			})
		}
		if !changed {
			break
		}
	}
	stateAt := map[[2]int]bool{}
	for id, obj := range info.Uses {
		if obj != nil && stateObjs[obj] {
			if p := fset.Position(id.Pos()); filepath.Base(p.Filename) == self {
				stateAt[[2]int{p.Line, p.Column}] = true
			}
		}
	}
	return stateAt, pPkgAt
}

// markPState records lhs as holding /p/ package state when rhs comes from it
// and lhs is a pointer or holds a mutable reference (slice, map, pointer field).
func markPState(info *types.Info, stateObjs map[types.Object]bool, lhs, rhs ast.Expr, fromP func(ast.Expr) bool) bool {
	id, ok := lhs.(*ast.Ident)
	if !ok {
		return false
	}
	obj := info.Defs[id]
	if obj == nil {
		obj = info.Uses[id]
	}
	if obj == nil || stateObjs[obj] {
		return false
	}
	if !typeHasMutableRef(obj.Type(), map[types.Type]bool{}) {
		return false
	}
	if !fromP(rhs) {
		return false
	}
	stateObjs[obj] = true
	return true
}

// packageFiles is the file under translation plus its siblings, which is what
// makes a type declared in another file of the same package visible.
func packageFiles(path string, src []byte) []*std.MemFile {
	files, _ := packageFilesInfo(path, []*std.MemFile{{Name: filepath.Base(path), Body: string(src)}})
	return files
}

// packageGhostNames is every ghost callable the package declares, including
// siblings the translator is not handed and the modules any file pulls in.
// checkTypes already loads those files for go/types, but ghost text is not a
// go/types object, so it has to be read from the source (T179).
func packageGhostNames(path string, src []byte) []string {
	bodies := [][]byte{src}
	if abs, _ := filepath.Abs(path); !realmFileSet[abs] {
		self := filepath.Base(path)
		paths, _ := filesOf(filepath.Dir(path), func(name string) bool { return name != self && loadedWith(self, name) })
		for _, p := range paths {
			if body, err := os.ReadFile(p); err == nil {
				bodies = append(bodies, body)
			}
		}
	}
	// avl/pkgmap picks the tree model for the whole package, not one file.
	valueMap := false
	for _, body := range bodies {
		for _, u := range ghostUseNames(body) {
			if mod, _ := splitUse(u); mod == "avl/pkgmap" {
				valueMap = true
			}
		}
	}
	var out []string
	for _, body := range bodies {
		out = append(out, ghostBlockNames(body)...)
		out = append(out, specModuleGhostNames(body, valueMap)...)
	}
	return out
}

// ghostUseNames is every module a source file's `// @ use` clauses name.
func ghostUseNames(src []byte) []string {
	var out []string
	for _, line := range strings.Split(string(src), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
		if !ok {
			continue
		}
		if name, ok := parseUse(strings.TrimSpace(rest)); ok {
			out = append(out, name)
		}
	}
	return out
}

// specModuleGhostNames is every ghost callable the modules src uses declare,
// expanded name-only. Resolution errors are the using file's to report.
func specModuleGhostNames(src []byte, valueMap bool) []string {
	decls, _ := expandSpec(nil, ghostUseNames(src), map[string]bool{}, valueMap)
	var out []string
	for _, d := range decls {
		if n := ghostCallName(d); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// packageFilesInfo is packageFiles and the first package file it found with a
// line directive, or a file it could not read. A directive anywhere in the
// package moves positions every type index in it is keyed on.
func packageFilesInfo(path string, given []*std.MemFile) ([]*std.MemFile, string) {
	name := packageName([]byte(given[0].Body))
	files := slices.Clone(given)
	directive := ""
	for _, f := range given {
		if directive == "" && hasLineDirectiveText(f.Body) {
			directive = f.Name
		}
	}
	if abs, _ := filepath.Abs(path); realmFileSet[abs] {
		return append(files, builtinsFile(name)), directive
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		if directive == "" {
			directive = filepath.Dir(path)
		}
		return files, directive
	}
	for _, e := range entries {
		file := e.Name()
		if e.IsDir() || slices.ContainsFunc(given, func(f *std.MemFile) bool { return f.Name == file }) || !loadedWith(given[0].Name, file) || isRulesFile(filepath.Join(filepath.Dir(path), file)) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(filepath.Dir(path), file))
		if err != nil {
			if directive == "" {
				directive = file
			}
			continue
		}
		if directive == "" && packageName(body) == name && hasLineDirectiveText(string(body)) {
			directive = file
		}
		files = append(files, &std.MemFile{Name: file, Body: string(body)})
	}
	return append(files, builtinsFile(name)), directive
}

// hasLineDirectiveText: the raw source has a //line or /*line comment, which
// moves the spans Go2Gno and the type index record away from the raw offsets.
func hasLineDirectiveText(src string) bool {
	for _, l := range strings.Split(src, "\n") {
		if strings.HasPrefix(l, "//line ") || strings.Contains(l, "/*line ") {
			return true
		}
	}
	return false
}

// packageName is the name in src's package clause, "main" when it has none.
func packageName(src []byte) string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly|parser.SkipObjectResolution)
	if err != nil || f.Name == nil {
		return "main"
	}
	return f.Name.Name
}

type domainRoot struct {
	prefix string // e.g. "gno.land/"
	dir    string // e.g. "/path/to/repo/contract"
}

// gnoImporter type-checks a dependency the same way: find its directory under
// the gno tree, parse it as a mem package, check it. Packages it cannot find
// become empty packages, so one missing dependency does not untype the file.
type gnoImporter struct {
	// Per package path: the method names its interface types declare, and
	// those it or its imports can call (callable).
	ifaceNames  map[string]map[string]bool
	calls       map[string]map[string]bool
	roots       []string
	domainRoots []domainRoot
	// The directory that IS the shipped stdlib root: a package is stdlib only
	// when its own directory equals stdlibRoot joined with its import path.
	stdlibRoot string
	// Which paths find resolved under that exact root: a user package may
	// share a stdlib path's name, but only the shipped one is the premise's.
	stdlib map[string]bool
	// Searched after roots, for gno.land/ paths only: code that lives only there.
	quarantined string
	cache       map[string]*types.Package
	missing     map[string]bool // paths no root holds
	// astFiles holds each parsed import's files by package path.
	astFiles  map[string][]*ast.File
	objects   map[*ast.Ident]types.Object
	shimFiles map[*ast.File]bool
	types     map[ast.Expr]types.TypeAndValue
	implicits map[ast.Node]types.Object
	putAs     map[ast.Node][]retype // see noteRetypes
	// Constants, of any package checked so far, built from a rounded value.
	badConst map[*types.Const]bool
	// Constants, of any package, and packages with a variable whose type
	// mixedRune does not trust.
	mixedRunes map[*types.Const]bool
	runeIntPkg map[string]bool
	heldRuns   map[string]bool // see noteHeldRuns
	hidden     []onceField
	set        map[types.Object]bool // see noteSet
	swallows   *swallows
	// Packages declaring an array whose length is built from a rounded value.
	badLenPkg map[string]bool
	// Every pointer and slice type an import's code has a value of.
	pointed map[string]bool
	retypes map[*ast.CallExpr]string // see typeIndex.retypes
}

// detectDomainRoots infers local repository roots from a directory's gnomod.toml
// so third-party Gno repos (e.g. contract/r/gnoswap/rbac/v1 with module
// "gno.land/r/gnoswap/rbac/v1") resolve sibling gno.land/p/... and gno.land/r/...
// imports without living inside gnolang/gno/examples.
func detectDomainRoots(from string) []domainRoot {
	if from == "" {
		return nil
	}
	dir := from
	if info, err := os.Stat(from); err != nil || !info.IsDir() {
		dir = filepath.Dir(from)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	mod, err := modulePath(absDir)
	if mod == "" || err != nil {
		return nil
	}
	slashDir := filepath.ToSlash(absDir)
	// Case 1: full module path appears on disk (e.g. .../examples/gno.land/r/foo/bar).
	if strings.HasSuffix(slashDir, "/"+mod) {
		base := filepath.FromSlash(strings.TrimSuffix(slashDir, "/"+mod))
		return []domainRoot{{prefix: "", dir: base}}
	}
	// Case 2: domain prefix omitted on disk (e.g. .../contract/r/gnoswap/rbac/v1
	// for module "gno.land/r/gnoswap/rbac/v1").
	if domain, rel, ok := strings.Cut(mod, "/"); ok && rel != "" && strings.HasSuffix(slashDir, "/"+rel) {
		base := filepath.FromSlash(strings.TrimSuffix(slashDir, "/"+rel))
		return []domainRoot{{prefix: domain + "/", dir: base}}
	}
	return nil
}

func newGnoImporter(from string) *gnoImporter {
	root := gnoRoot(from)
	imp := &gnoImporter{cache: map[string]*types.Package{}, missing: map[string]bool{},
		astFiles: map[string][]*ast.File{}, objects: map[*ast.Ident]types.Object{},
		types: map[ast.Expr]types.TypeAndValue{}, implicits: map[ast.Node]types.Object{}, putAs: map[ast.Node][]retype{},
		shimFiles: map[*ast.File]bool{}, stdlib: map[string]bool{},
		badConst: map[*types.Const]bool{}, mixedRunes: map[*types.Const]bool{}, runeIntPkg: map[string]bool{}, heldRuns: map[string]bool{}, set: map[types.Object]bool{}, swallows: newSwallows(), badLenPkg: map[string]bool{}, pointed: map[string]bool{},
		retypes: map[*ast.CallExpr]string{}}
	if root != "" {
		imp.stdlibRoot = filepath.Join(root, "gnovm", "stdlibs")
		// The stdlib root comes first: find("chain") must reach
		// gnovm/stdlibs/chain before a user's examples/chain.
		imp.roots = []string{
			imp.stdlibRoot,
			filepath.Join(root, "examples"),
		}
		imp.quarantined = filepath.Join(root, "examples", "quarantined")
	}
	// Auto-detect third-party repo roots from gnomod.toml (e.g. GnoSwap's contract/).
	imp.domainRoots = append(imp.domainRoots, detectDomainRoots(from)...)
	// Optional GNOPATH colon-separated extra package roots (may contain gno.land/...
	// or p/+r/ directly).
	if gp := os.Getenv("GNOPATH"); gp != "" {
		for _, entry := range filepath.SplitList(gp) {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			imp.domainRoots = append(imp.domainRoots,
				domainRoot{prefix: "", dir: entry},
				domainRoot{prefix: "gno.land/", dir: entry},
			)
		}
	}
	// A fixture may carry its own /p/ packages in a `p` directory beside it.
	if dir := filepath.Dir(from); dir != "" {
		if info, err := os.Stat(filepath.Join(dir, "p")); err == nil && info.IsDir() {
			imp.roots = append(imp.roots, filepath.Join(dir, "p"))
		}
	}
	return imp
}

func (imp *gnoImporter) Import(path string) (*types.Package, error) {
	if pkg, ok := imp.cache[path]; ok {
		return pkg, nil
	}
	imp.cache[path] = empty(path) // break import cycles

	if path == gnoBuiltinsPkg {
		return imp.checkSource(path, "gno0p9", []*std.MemFile{
			{Name: "gno0p9.gno", Body: gnoBuiltinsSource},
		})
	}

	if f, ok := realmFiles[path]; ok {
		body, err := os.ReadFile(f)
		if err != nil {
			return imp.cache[path], nil
		}
		name := packageName(body)
		return imp.checkSource(path, name, []*std.MemFile{{Name: filepath.Base(f), Body: string(body)}, builtinsFile(name)})
	}
	dir := imp.find(path)
	if dir == "" {
		imp.missing[path] = len(imp.roots) > 0 // no gno tree: nothing is known missing
		return imp.cache[path], nil
	}
	imp.stdlib[path] = isStdlibDir(imp.stdlibRoot, path, dir)
	imp.swallows.std[path] = imp.stdlib[path]

	mpkg := &std.MemPackage{Name: filepath.Base(path), Path: path, Type: gnolang.MPUserProd}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return imp.cache[path], nil
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !packageFile(name) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		mpkg.Files = append(mpkg.Files, &std.MemFile{Name: name, Body: string(body)})
	}
	if len(mpkg.Files) == 0 {
		imp.missing[path] = len(imp.roots) > 0 // no gno tree: nothing is known missing
		return imp.cache[path], nil
	}
	name := packageName([]byte(mpkg.Files[0].Body))
	return imp.checkSource(path, name, append(mpkg.Files, builtinsFile(name)))
}

func (imp *gnoImporter) checkSource(path, name string, files []*std.MemFile) (*types.Package, error) {
	mpkg := &std.MemPackage{Name: name, Path: path, Files: files, Type: gnolang.MPUserProd}

	gofset, _, gofs, _, _, err := gnolang.GoParseMemPackage(mpkg, nil)
	if err != nil || len(gofs) == 0 {
		return imp.cache[path], nil
	}
	imp.astFiles[path] = gofs
	conf := types.Config{
		Error:                    func(error) {},
		Importer:                 imp,
		DisableUnusedImportCheck: true,
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{},
		Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}}
	pkg, _ := conf.Check(path, gofset, gofs, info)
	spreadArgs(gofs, info, pkg)
	writePrints(gofs, info, pkg)
	maps.Copy(imp.types, info.Types)
	maps.Copy(imp.implicits, info.Implicits)
	maps.Copy(imp.objects, info.Uses)
	maps.Copy(imp.objects, info.Defs)
	for _, f := range gofs {
		if filepath.Base(gofset.Position(f.Pos()).Filename) == ".gnobuiltins.gno" {
			imp.shimFiles[f] = true
		}
		noteRetypes(f, info, imp.putAs)
		eachRetype(f, info, func(call *ast.CallExpr, _, _ types.Type) {
			at := gofset.Position(call.Pos())
			imp.retypes[call] = fmt.Sprintf("the conversion to %s at %s/%s:%d", types.ExprString(call.Fun), path, filepath.Base(at.Filename), at.Line)
		})
	}
	markInexactConsts(gofs, info, imp.badConst)
	mr := &mixedRune{info: info, mixed: imp.mixedRunes, badPkg: imp.runeIntPkg}
	mr.mark(gofs)
	imp.runeIntPkg[path] = len(mr.lines(gofs, gofset, path, "", imp)) > 0
	noteHeldRuns(gofs, info, imp.heldRuns)
	imp.swallows.note(gofs, info, pkg)
	if at := pointerLoop(gofset, gofs, info); at != "" {
		imp.swallows.loop = append(imp.swallows.loop, path+"/"+at)
	}
	noteSet(gofs, info, imp.set)
	imp.hidden = append(imp.hidden, hiddenFields(ownFiles(gofs, gofset), info)...)
	notePointed(info, imp.pointed)
	if len(badLenLines(gofs, gofset, info, "", imp)) > 0 {
		imp.badLenPkg[path] = true
	}
	if imp.ifaceNames == nil {
		imp.ifaceNames = map[string]map[string]bool{}
	}
	names := map[string]bool{}
	for _, f := range gofs {
		ast.Inspect(f, func(n ast.Node) bool {
			if it, ok := n.(*ast.InterfaceType); ok && it.Methods != nil {
				for _, m := range it.Methods.List {
					for _, id := range m.Names {
						names[id.Name] = true
					}
				}
			}
			return true
		})
	}
	imp.ifaceNames[path] = names
	if pkg != nil {
		pkg.MarkComplete()
		imp.cache[path] = pkg
	}
	return imp.cache[path], nil
}

// isStdlibDir reports whether dir IS path under stdlibRoot. A directory that
// merely contains gnovm/stdlibs in its path is not the shipped package.
func isStdlibDir(stdlibRoot, path, dir string) bool {
	return stdlibRoot != "" && dir == filepath.Join(stdlibRoot, filepath.FromSlash(path))
}

func (imp *gnoImporter) find(path string) string {
	// Stdlib root always wins first so a local repo can never shadow shipped stdlibs.
	if imp.stdlibRoot != "" {
		dir := filepath.Join(imp.stdlibRoot, filepath.FromSlash(path))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	// Third-party repo roots (auto-detected from gnomod.toml or GNOPATH) resolve
	// local gno.land/... packages before upstream examples.
	for _, dr := range imp.domainRoots {
		rel := path
		if dr.prefix != "" {
			var ok bool
			rel, ok = strings.CutPrefix(path, dr.prefix)
			if !ok {
				continue
			}
		}
		dir := filepath.Join(dr.dir, filepath.FromSlash(rel))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	for _, root := range imp.roots {
		if root == imp.stdlibRoot {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(path))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	if imp.quarantined != "" && strings.HasPrefix(path, "gno.land/") {
		dir := filepath.Join(imp.quarantined, filepath.FromSlash(path))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

func empty(path string) *types.Package {
	name := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		name = path[i+1:]
	}
	pkg := types.NewPackage(path, name)
	pkg.MarkComplete()
	return pkg
}

// gnoRoot walks up from a file to the gno repository root, recognised by
// gnovm/stdlibs. $GNOROOT wins if set.
func gnoRoot(from string) string {
	if env := os.Getenv("GNOROOT"); env != "" {
		return env
	}
	dir, err := filepath.Abs(from)
	if err != nil {
		return ""
	}
	for {
		// the gno tree itself, or a checkout sitting beside this one
		for _, candidate := range []string{dir, filepath.Join(dir, "gno")} {
			if info, err := os.Stat(filepath.Join(candidate, "gnovm", "stdlibs")); err == nil && info.IsDir() {
				return candidate
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

var _ = importer.Default
var _ = token.NoPos

// viperTypeOfGo maps a Go type onto the Viper type the translator uses.
func viperTypeOfGo(t types.Type) string {
	if t == nil {
		return ""
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsInteger != 0:
			return "Int"
		case u.Info()&types.IsBoolean != 0:
			return "Bool"
		case u.Info()&types.IsString != 0:
			return "Seq[Int]"
		case u.Info()&types.IsFloat != 0:
			// Uninterpreted: a float that only has to be carried around --
			// stored, passed, compared for equality -- need not stop the
			// functions around it, and nothing is claimed about arithmetic.
			return "Flt"
		}
	case *types.Array:
		if elem := viperTypeOfGo(u.Elem()); elem != "" {
			return "Seq[" + elem + "]"
		}
		return "Seq[Ref]"
	case *types.Pointer, *types.Slice, *types.Named, *types.Interface,
		*types.Struct, *types.Map, *types.Signature:
		return "Ref"
	}
	return ""
}

// sliceElemField names the element field for a slice type, and nothing for
// anything else -- which is how map, array and string indexing get rejected
// instead of silently mistranslated.
func sliceElemField(t types.Type) string {
	if t == nil {
		return ""
	}
	elem := elemTypeOf(t.Underlying())
	if elem == nil {
		return ""
	}
	switch viperTypeOfGo(elem) {
	case "Int":
		return "elem_Int"
	case "Bool":
		return "elem_Bool"
	case "Seq[Int]":
		return "elem_Str"
	default:
		return "elem_Ref"
	}
}

// structNameOfGo names the struct a selector reads from, through pointers.
func structNameOfGo(t types.Type) string {
	if t == nil {
		return ""
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if st, ok := t.(*types.Struct); ok {
		return anonStructName(st)
	}
	named, ok := t.(*types.Named)
	if !ok {
		return ""
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return ""
	}
	return named.Obj().Name()
}

// anonStructName keys an anonymous struct type by its fields as Gno's type
// identity does (FieldTypeList.TypeIDForPackage): each field's name,
// package-qualified when unexported, and its type; tags and embedding do not count.
func anonStructName(st *types.Struct) string {
	if st.NumFields() == 0 {
		return ""
	}
	h := fnv.New64a()
	h.Write([]byte(identityTypeString(st)))
	return fmt.Sprintf("anon%016x", h.Sum64())
}

// identityTypeString is the one spelling of a type's identity, as Gno's TypeID
// has it: aliases (byte, rune, any) resolved, parameter names and Vrd dropped.
// Key every lookup by type on it; go/types prints one type several ways.
func identityTypeString(t types.Type) string {
	t = types.Unalias(t)
	switch x := t.(type) {
	case *types.Basic:
		return types.Typ[x.Kind()].Name()
	case *types.Interface:
		return identityInterfaceString(x)
	case *types.Struct:
		var b strings.Builder
		b.WriteString("struct{")
		for i := 0; i < x.NumFields(); i++ {
			f := x.Field(i)
			if !f.Exported() && f.Pkg() != nil {
				b.WriteString(f.Pkg().Path() + ".")
			}
			b.WriteString(f.Name() + " " + identityTypeString(f.Type()) + ";")
		}
		return b.String() + "}"
	case *types.Pointer:
		return "*" + identityTypeString(x.Elem())
	case *types.Slice:
		return "[]" + identityTypeString(x.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", x.Len(), identityTypeString(x.Elem()))
	case *types.Map:
		return "map[" + identityTypeString(x.Key()) + "]" + identityTypeString(x.Elem())
	case *types.Chan:
		return fmt.Sprintf("chan(%d) %s", x.Dir(), identityTypeString(x.Elem()))
	case *types.Signature:
		var b strings.Builder
		b.WriteString("func(")
		for i := 0; i < x.Params().Len(); i++ {
			b.WriteString(identityTypeString(x.Params().At(i).Type()) + ",")
		}
		b.WriteString(")(")
		for i := 0; i < x.Results().Len(); i++ {
			b.WriteString(identityTypeString(x.Results().At(i).Type()) + ",")
		}
		return b.String() + ")"
	}
	return types.TypeString(t, func(p *types.Package) string { return p.Path() })
}

// identityInterfaceString spells an interface the way Gno's InterfaceType.TypeID
// does: each method's identity name (bare when exported, pkgPath-qualified when
// not) and its full type, sorted and joined.
func identityInterfaceString(x *types.Interface) string {
	ms := make([]string, 0, x.NumMethods())
	for i := 0; i < x.NumMethods(); i++ {
		m := x.Method(i)
		name := m.Name()
		if !m.Exported() {
			if p := m.Pkg(); p != nil {
				name = p.Path() + "." + name
			}
		}
		ms = append(ms, name+" "+identityTypeString(m.Type()))
	}
	sort.Strings(ms)
	return "interface{" + strings.Join(ms, "; ") + "}"
}

// field on: the package can name a cell of it, so it is not sealed (T235r2 A).
func fieldSelectedTypes(tis []*typeIndex) map[string]bool {
	m := map[string]bool{}
	for _, ti := range tis {
		if ti == nil {
			continue
		}
		for k := range ti.fieldReceiver {
			m[k] = true
		}
	}
	return m
}

func describeIndexed(t types.Type) string {
	if t == nil {
		return "a value of unknown type"
	}
	switch t.Underlying().(type) {
	case *types.Map:
		return "a map"
	case *types.Array:
		return "an array"
	case *types.Basic:
		return "a string"
	}
	return "a non-slice"
}

func isArrayType(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Array)
	return ok
}

// arrayLen is the declared length of an array type, or -1.
func arrayLen(t types.Type) int64 {
	if t == nil {
		return -1
	}
	if arr, ok := t.Underlying().(*types.Array); ok {
		return arr.Len()
	}
	return -1
}

// isStructValue reports a struct used by value, whose copy semantics this
// translation does not model. Pointers to structs are fine.
// isIntegral reports whether a type is one of Gno's integers, which is
// what a rune is when it is converted to a string.
func isIntegral(typ types.Type) bool {
	if typ == nil {
		return false
	}
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
}

// isMapType reports whether a type is a Gno map.
func isMapType(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Map)
	return ok
}

// isUntypedNil reports whether t is the type of the literal nil.
func isUntypedNil(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && b.Kind() == types.UntypedNil
}

// isNilRef is a pointer, map, slice, or func: a Ref whose nil, put in an
// interface, is a typed nil the VM sees as != nil, so it boxes as a nilBox.
func (t *translator) isNilRef(ty types.Type) bool {
	u := types.Unalias(nonNil(ty)).Underlying()
	_, isMap := u.(*types.Map)
	_, isSlice := u.(*types.Slice)
	_, isFunc := u.(*types.Signature)
	return isPointer(ty) || isMap || isSlice || isFunc
}

// isPointer reports whether t is a pointer type.
func isPointer(t types.Type) bool {
	_, ok := types.Unalias(nonNil(t)).(*types.Pointer)
	return ok
}

func isStructValue(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t.(type) {
	case *types.Pointer:
		return false
	}
	_, ok := t.Underlying().(*types.Struct)
	return ok
}

// namedStructName is the name of a named struct type used by value.
func namedStructName(t types.Type) string {
	if t == nil {
		return ""
	}
	named, ok := t.(*types.Named)
	if !ok {
		return ""
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return ""
	}
	return named.Obj().Name()
}

func isSliceType(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Slice)
	return ok
}

// deref is the pointed-to type, or the type itself.
func deref(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

// putFunc records a function under the name it is selected by, so a chain
// that starts once and selects twice keeps both.
func (ti *typeIndex) putFunc(m map[[2]int]map[string]*types.Func, at [2]int, name string, fn *types.Func) {
	if m[at] == nil {
		m[at] = map[string]*types.Func{}
	}
	if _, taken := m[at][name]; !taken {
		m[at][name] = fn
	}
}

func (ti *typeIndex) putSig(at [2]int, name string, sig *types.Signature) {
	if ti.sigAt[at] == nil {
		ti.sigAt[at] = map[string]*types.Signature{}
	}
	if _, taken := ti.sigAt[at][name]; !taken {
		ti.sigAt[at][name] = sig
	}
}

// selectedName is the name a call expression selects, which is how two
// calls sharing a start are told apart.
func selectedName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.Ident:
		return x.Name
	case *ast.CallExpr:
		return selectedName(x.Fun)
	default:
		unlisted(x, 0) // "": the caller then finds no one signature there
	}
	return ""
}

// funcValuesIn lists the package's own functions and methods that files
// other than self use as values rather than call.
func funcValuesIn(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self string) map[*types.Func]map[string]bool {
	out := map[*types.Func]map[string]bool{}
	in := ""
	add := func(f *types.Func) {
		if f == nil || f.Pkg() != pkg {
			return
		}
		if out[f] == nil {
			out[f] = map[string]bool{}
		}
		out[f][in] = true
	}
	for _, f := range gofs {
		if in = filepath.Base(fset.Position(f.Pos()).Filename); in == self {
			continue
		}
		callee, sel := map[ast.Expr]bool{}, map[*ast.Ident]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				callee[ast.Unparen(x.Fun)] = true
			case *ast.SelectorExpr:
				sel[x.Sel] = true
			default:
				unlisted(x, 0) // only a call and a selector name a function without using it as a value
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				if fn, ok := info.Uses[x].(*types.Func); ok && !callee[x] && !sel[x] {
					add(fn)
				}
			case *ast.SelectorExpr:
				s := info.Selections[x]
				if s == nil || s.Kind() == types.FieldVal || callee[x] {
					return true
				}
				// Promoted or not, the method is the one its own type declares.
				if fn, ok := s.Obj().(*types.Func); ok && !types.IsInterface(fn.Type().(*types.Signature).Recv().Type()) {
					add(fn)
				}
			default:
				unlisted(x, 0) // only a name or a selector is a function or method
			}
			return true
		})
	}
	return out
}

// everyPkg is the escapedInto key standing for every imported package: a
// function value converted to an interface can reach any of them.
const everyPkg = "*"

// escapesInto maps each imported package that may hold a function value of
// pkg to the first site that gives it one, by TYPE rather than by syntax:
// a call into it or a store into a value of its type carrying a value whose
// static type is or holds a function. A function-holding value converted to
// an interface anywhere maps everyPkg. ifaceAt are those conversions' spans.
func escapesInto(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self string,
	callable func(*types.Package) map[string]bool) (map[string]string, map[[4]int]bool) {
	out, ifaceAt := map[string]string{}, map[[4]int]bool{}
	site := func(e ast.Node, what string) string {
		pos := fset.Position(e.Pos())
		return fmt.Sprintf("%s since %s:%d", what, filepath.Base(pos.Filename), pos.Line)
	}
	mark := func(p *types.Package, e ast.Expr) {
		if p == nil || p == pkg {
			return
		}
		if _, seen := out[p.Path()]; !seen {
			out[p.Path()] = site(e, "a "+types.TypeString(info.TypeOf(e), types.RelativeTo(pkg))+" value")
		}
	}
	// reaches: a value of e's type, received where want is declared, gives
	// the receiver a function it can call: want itself holds one, or want is
	// an interface and e's type holds one at a type the receiver can name.
	// Or a value of a type of ours whose exported methods p (or what it
	// imports) can call through an interface it declares.
	reaches := func(e ast.Expr, want types.Type, p *types.Package) bool {
		if want != nil && !types.IsInterface(want) {
			return holdsFunc(want, nil, map[types.Type]bool{})
		}
		if holdsFunc(info.TypeOf(e), pkg, map[types.Type]bool{}) {
			return true
		}
		return p != nil && p != pkg && holdsMethods(info.TypeOf(e), pkg, callable(p), map[types.Type]bool{})
	}
	toIfaceType := func(e ast.Expr, et, want types.Type) {
		if want == nil || !types.IsInterface(want) || et == nil {
			return
		}
		_, bare := et.Underlying().(*types.Signature)
		if !bare && !holdsFunc(et, pkg, map[types.Type]bool{}) {
			return
		}
		if _, seen := out[everyPkg]; !seen {
			out[everyPkg] = site(e, "a function value made an interface")
		}
		// Refused only for a bare function (including named local func types):
		// a struct holding one keeps its tag.
		if bare && filepath.Base(fset.Position(e.Pos()).Filename) == self {
			p, q := fset.Position(e.Pos()), fset.Position(e.End())
			ifaceAt[[4]int{p.Line, p.Column, q.Line, q.Column}] = true
		}
	}
	toIface := func(e ast.Expr, want types.Type) {
		toIfaceType(e, info.TypeOf(e), want)
	}
	// calleePkg is the package a call goes into, or nil for a conversion.
	calleePkg := func(c *ast.CallExpr) (*types.Package, *types.Signature) {
		sig, _ := types.Unalias(info.TypeOf(c.Fun)).(*types.Signature)
		switch f := ast.Unparen(c.Fun).(type) {
		case *ast.Ident:
			if fn, ok := info.Uses[f].(*types.Func); ok {
				return fn.Pkg(), sig
			}
		case *ast.SelectorExpr:
			if s := info.Selections[f]; s != nil {
				return s.Obj().Pkg(), sig
			}
			if fn, ok := info.Uses[f.Sel].(*types.Func); ok {
				return fn.Pkg(), sig
			}
		default:
			unlisted(f, 0) // a function value: a library's own is no value here (refused), ours keeps nothing
		}
		return nil, sig
	}
	paramType := func(sig *types.Signature, i int, spread bool) types.Type {
		if sig == nil || sig.Params().Len() == 0 {
			return nil
		}
		n := sig.Params().Len()
		if i < n-1 || !sig.Variadic() {
			if i >= n {
				return nil
			}
			return sig.Params().At(i).Type()
		}
		last := sig.Params().At(n - 1).Type()
		if sl, ok := last.(*types.Slice); ok && !spread {
			return sl.Elem()
		}
		return last
	}
	foreignOf := func(t types.Type) *types.Package {
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if n, ok := types.Unalias(t).(*types.Named); ok {
			return n.Obj().Pkg()
		}
		return nil
	}
	// holder is the package of the type whose value the place l is a part of.
	var holder func(l ast.Expr) *types.Package
	holder = func(l ast.Expr) *types.Package {
		var of ast.Expr
		switch lv := ast.Unparen(l).(type) {
		case *ast.SelectorExpr:
			if sel := info.Selections[lv]; sel != nil && sel.Obj().Pkg() != pkg {
				return sel.Obj().Pkg()
			}
			of = lv.X
		case *ast.IndexExpr:
			of = lv.X
		case *ast.StarExpr:
			of = lv.X
		default:
			unlisted(lv, 0) // a variable, a part of nothing
			return nil
		}
		if p := foreignOf(info.TypeOf(of)); p != nil && p != pkg {
			return p
		}
		return holder(of)
	}
	for _, f := range gofs {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			switch x := n.(type) {
			case *ast.CallExpr:
				if tv, ok := info.Types[x.Fun]; ok && tv.IsType() {
					if len(x.Args) == 1 {
						toIface(x.Args[0], tv.Type)
					}
					return true
				}
				p, sig := calleePkg(x)
				// An iteration callback is not an unchecked escape: it is
				// proved against the walk's contract, which keeps the tree
				// unchanged and refuses writes, so avl holding it is not a
				// reason for every call into avl to re-enter.
				iterCb := false
				if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "Iterate", "ReverseIterate", "IterateByOffset", "ReverseIterateByOffset":
						if s := info.Selections[sel]; s != nil && (isAvlTree(s.Recv()) || isBPTree(s.Recv())) {
							iterCb = true
						}
					}
				}
				for i, a := range x.Args {
					want := paramType(sig, i, x.Ellipsis.IsValid())
					if p != pkg && reaches(a, want, p) && !iterCb {
						mark(p, a)
					}
					toIface(a, want)
				}
			case *ast.AssignStmt:
				if len(x.Rhs) == 1 && len(x.Lhs) > 1 {
					if tup, ok := info.TypeOf(x.Rhs[0]).(*types.Tuple); ok {
						for i, l := range x.Lhs {
							if i < tup.Len() {
								toIfaceType(x.Rhs[0], tup.At(i).Type(), info.TypeOf(l))
							}
						}
					}
					return true
				}
				for i, l := range x.Lhs {
					if i >= len(x.Rhs) {
						break
					}
					r := x.Rhs[i]
					toIface(r, info.TypeOf(l))
					if owner := holder(l); owner != nil && reaches(r, info.TypeOf(l), owner) {
						mark(owner, r)
					}
				}
			case *ast.ValueSpec:
				for i, v := range x.Values {
					if i < len(x.Names) {
						if o := info.Defs[x.Names[i]]; o != nil {
							toIface(v, o.Type())
						}
					}
				}
			case *ast.ReturnStmt:
				var sig *types.Signature
				for i := len(stack) - 1; i >= 0 && sig == nil; i-- {
					switch fn := stack[i].(type) {
					case *ast.FuncLit:
						sig, _ = info.TypeOf(fn).(*types.Signature)
					case *ast.FuncDecl:
						if o, ok := info.Defs[fn.Name].(*types.Func); ok {
							sig, _ = o.Type().(*types.Signature)
						}
					default:
						unlisted(fn, 0) // not the function the return is in
					}
				}
				if sig != nil && len(x.Results) == sig.Results().Len() {
					for i, r := range x.Results {
						toIface(r, sig.Results().At(i).Type())
					}
				} else if sig != nil && len(x.Results) == 1 && sig.Results().Len() > 1 {
					if tup, ok := info.TypeOf(x.Results[0]).(*types.Tuple); ok {
						for i := 0; i < sig.Results().Len() && i < tup.Len(); i++ {
							toIfaceType(x.Results[0], tup.At(i).Type(), sig.Results().At(i).Type())
						}
					}
				}
			case *ast.CompositeLit:
				t := info.TypeOf(x)
				if t == nil {
					return true
				}
				t = litType(t)
				owner := foreignOf(t)
				for idx, el := range x.Elts {
					v := el
					var want types.Type
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						v = kv.Value
						if st, ok := t.Underlying().(*types.Struct); ok {
							if id, ok := kv.Key.(*ast.Ident); ok {
								for k := 0; k < st.NumFields(); k++ {
									if st.Field(k).Name() == id.Name {
										want = st.Field(k).Type()
									}
								}
							}
						}
					} else if st, ok := t.Underlying().(*types.Struct); ok && idx < st.NumFields() {
						want = st.Field(idx).Type()
					}
					switch u := t.Underlying().(type) {
					case *types.Slice:
						want = u.Elem()
					case *types.Array:
						want = u.Elem()
					case *types.Map:
						want = u.Elem()
					}
					toIface(v, want)
					if owner != pkg && reaches(v, want, owner) {
						mark(owner, v)
					}
				}
			case *ast.RangeStmt: // refused where it puts a function in an interface or a field
			case *ast.IncDecStmt, *ast.TypeSwitchStmt, *ast.FuncLit, *ast.FuncDecl, *ast.KeyValueExpr: // no value of another type
			default:
				unlisted(x, kWrites|kBinds|kBuilds|kHands) // gives nothing away
			}
			return true
		})
	}
	return out, ifaceAt
}

// holdsFunc: a value of t is, or holds, a function value -- through
// pointers, fields and elements, another package's structs included. With
// pkg set, it is asked for a value seen through an interface: a type of pkg
// is opaque there (the receiver cannot name it to assert it). seen keys on
// type identity, so a recursive type is walked once and the walk ends.
func holdsFunc(t types.Type, pkg *types.Package, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	if n, ok := types.Unalias(t).(*types.Named); ok && pkg != nil && n.Obj().Pkg() == pkg {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Pointer:
		return holdsFunc(u.Elem(), pkg, seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if holdsFunc(u.Field(i).Type(), pkg, seen) {
				return true
			}
		}
	case *types.Slice:
		return holdsFunc(u.Elem(), pkg, seen)
	case *types.Array:
		return holdsFunc(u.Elem(), pkg, seen)
	case *types.Map:
		return holdsFunc(u.Key(), pkg, seen) || holdsFunc(u.Elem(), pkg, seen)
	case *types.Chan:
		return holdsFunc(u.Elem(), pkg, seen)
	}
	return false
}

// holdsMethods: a value of t is, or holds, a value of a named type of pkg
// with an exported method whose name is in names -- one an interface the
// receiver declares can call. Walked as holdsFunc, recursive types once.
func holdsMethods(t types.Type, pkg *types.Package, names map[string]bool, seen map[types.Type]bool) bool {
	if t == nil || seen[t] || len(names) == 0 {
		return false
	}
	seen[t] = true
	base := t
	if p, ok := t.(*types.Pointer); ok {
		base = p.Elem()
	}
	if n, ok := types.Unalias(base).(*types.Named); ok && n.Obj().Pkg() == pkg {
		ms := types.NewMethodSet(t)
		for i := 0; i < ms.Len(); i++ {
			if m := ms.At(i).Obj(); m.Exported() && names[m.Name()] {
				return true
			}
		}
	}
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return holdsMethods(u.Elem(), pkg, names, seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if holdsMethods(u.Field(i).Type(), pkg, names, seen) {
				return true
			}
		}
	case *types.Slice:
		return holdsMethods(u.Elem(), pkg, names, seen)
	case *types.Array:
		return holdsMethods(u.Elem(), pkg, names, seen)
	case *types.Map:
		return holdsMethods(u.Key(), pkg, names, seen) || holdsMethods(u.Elem(), pkg, names, seen)
	case *types.Chan:
		return holdsMethods(u.Elem(), pkg, names, seen)
	}
	return false
}

// callable names the methods p, or anything it imports, can call through an
// interface: those its interface types declare, and Error, which error does.
func (imp *gnoImporter) callable(p *types.Package) map[string]bool {
	if imp.calls == nil {
		imp.calls = map[string]map[string]bool{}
	}
	if out, ok := imp.calls[p.Path()]; ok {
		return out
	}
	out := map[string]bool{"Error": true}
	imp.calls[p.Path()] = out // an import cycle stops here
	for n := range imp.ifaceNames[p.Path()] {
		out[n] = true
	}
	for _, q := range p.Imports() {
		if q.Path() == gnoBuiltinsPkg {
			continue // the VM's realm and address: no user code behind them
		}
		for n := range imp.callable(q) {
			out[n] = true
		}
	}
	return out
}

// vmExactBits is the size past which the VM gives up exact constants; go/constant
// already rounds to a 512-bit float there, so the two can disagree.
const vmExactBits = 4096

func inexactVal(v constant.Value) bool {
	switch v.Kind() {
	case constant.Complex:
		return inexactVal(constant.Real(v)) || inexactVal(constant.Imag(v))
	case constant.Int, constant.Float:
	default:
		return false
	}
	switch x := constant.Val(v).(type) {
	case *big.Float:
		return true
	case *big.Int:
		return x.BitLen() >= vmExactBits
	case *big.Rat:
		return x.Num().BitLen() >= vmExactBits || x.Denom().BitLen() >= vmExactBits
	}
	return false
}

// taintedBy reports whether constant expression e holds, or is built from, a
// rounded value, a rune past 32 bits or a constant in bad.
func taintedBy(e ast.Expr, info *types.Info, bad map[*types.Const]bool) bool {
	hit := false
	runes := &mixedRune{info: info}
	ast.Inspect(e, func(n ast.Node) bool {
		if hit {
			return false
		}
		if x, ok := n.(ast.Expr); ok {
			if tv, ok := info.Types[x]; ok && tv.Value != nil && (inexactVal(tv.Value) || runes.wraps(x, tv.Value)) {
				hit = true
			}
		}
		if id, ok := n.(*ast.Ident); ok {
			if o, ok := info.Uses[id].(*types.Const); ok && (bad[o] || inexactVal(o.Val())) {
				hit = true
			}
		}
		return !hit
	})
	return hit
}

// markInexactConsts adds to bad every constant gofs declares from a rounded
// value: a typed constant stores the rounded result as an exact-looking one.
func markInexactConsts(gofs []*ast.File, info *types.Info, bad map[*types.Const]bool) {
	for changed := true; changed; {
		changed = false
		for _, f := range gofs {
			ast.Inspect(f, func(n ast.Node) bool {
				gd, ok := n.(*ast.GenDecl)
				if !ok || gd.Tok != token.CONST {
					return true
				}
				var last []ast.Expr
				for _, sp := range gd.Specs {
					vs := sp.(*ast.ValueSpec)
					if len(vs.Values) > 0 {
						last = vs.Values
					}
					for i, nm := range vs.Names {
						o, ok := info.Defs[nm].(*types.Const)
						if !ok || bad[o] || i >= len(last) {
							continue
						}
						if inexactVal(o.Val()) || taintedBy(last[i], info, bad) {
							bad[o], changed = true, true
						}
					}
				}
				return false
			})
		}
	}
}

// inexactConstSpans marks every constant expression of file self that holds,
// or is built from, a rounded value.
func inexactConstSpans(gofs []*ast.File, fset *token.FileSet, info *types.Info, self string, bad map[*types.Const]bool) map[[4]int]bool {
	out := map[[4]int]bool{}
	for expr, tv := range info.Types {
		if tv.Value == nil {
			continue
		}
		p, e := fset.Position(expr.Pos()), fset.Position(expr.End())
		if filepath.Base(p.Filename) == self && taintedBy(expr, info, bad) {
			out[[4]int{p.Line, p.Column, e.Line, e.Column}] = true
		}
	}
	return out
}

// refuseBadLen refuses fd for an array length go/types rounds: one in fd, or
// one no function holds, since that type can be used anywhere in the package.
func (t *translator) refuseBadLen(fd *gnolang.FuncDecl, tis []*typeIndex) {
	for i, ti := range tis {
		if ti == nil {
			continue
		}
		for _, ln := range ti.runeInts {
			if d := declAtLine(t.pkgFiles[i], ln); d == fd || d == nil {
				t.errorf(fd.GetSpan(), "an untyped rune with an untyped int is unsupported: the VM makes it an int and go/types a rune, so write int(...) or rune(...) around one of them (%s:%d)", filepath.Base(ti.self), ln)
			}
		}
	}
	for i, ti := range tis {
		if ti == nil {
			continue
		}
		for _, at := range ti.vmTypes {
			if d := declAtLine(t.pkgFiles[i], at.line); d == fd || d == nil {
				t.errs = append(t.errs, fmt.Sprintf("%d: %s", at.line, at.msg))
			}
		}
	}
	for i, ti := range tis {
		for _, ln := range ti.badLenLines() {
			switch declAtLine(t.pkgFiles[i], ln) {
			case fd:
				t.errs = append(t.errs, fmt.Sprintf("%d: array length: %s", ln, inexactConstMsg))
			case nil:
				t.errorf(fd.GetSpan(), "%s: the array length at %s:%d, which it may use, is not exact", fd.Name, filepath.Base(ti.self), ln)
				return
			}
		}
	}
}

// declAtLine is the function of file whose lines include ln, or nil.
func declAtLine(file *gnolang.FileNode, ln int) *gnolang.FuncDecl {
	for _, d := range file.Decls {
		if fd, ok := d.(*gnolang.FuncDecl); ok {
			if sp := fd.GetSpan(); sp.Pos.Line <= ln && ln <= sp.End.Line {
				return fd
			}
		}
	}
	return nil
}

// badLenLines lists the lines of file self (every file when self is "") with
// an array length built from a rounded value, or an import of a package that
// declares one: go/types' length is not the VM's.
func badLenLines(gofs []*ast.File, fset *token.FileSet, info *types.Info, self string, imp *gnoImporter) []int {
	var out []int
	for _, f := range gofs {
		if self != "" && filepath.Base(fset.Position(f.Pos()).Filename) != self {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ArrayType:
				if x.Len != nil && taintedBy(x.Len, info, imp.badConst) {
					out = append(out, fset.Position(x.Pos()).Line)
				}
			case *ast.ImportSpec:
				if p, err := strconv.Unquote(x.Path.Value); err == nil && imp.badLenPkg[p] {
					out = append(out, fset.Position(x.Pos()).Line)
				}
			default:
				unlisted(x, 0) // only an array type has a length, only an import brings one
			}
			return true
		})
	}
	return out
}
