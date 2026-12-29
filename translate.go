package main

import (
	"fmt"
	"go/constant"
	"go/types"
	"hash/fnv"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// translator turns a gnolang AST -- the same AST GnoVM executes -- into Viper
// intermediate verification language.
//
// Specifications are not translated: `// @` lines and /*@ ... @*/ blocks are
// passed through, attached to the declaration or statement that follows them.
// What is translated is the Gno itself: types, fields, signatures, statements
// and expressions.
type translator struct {
	lines           []string             // source, for the annotations
	inferredAt      map[*string][]string // a function's line -> the permissions inferred for it
	sidecarAt       map[*string][]string // a function's line -> contracts attached via -spec
	sidecarUses     []string             // // @ use "..." directives attached via -spec
	userSpecFiles   []string             // exact -speclib .spec file paths resolved by the loader
	userSpecModules map[string]bool      // module names loaded from user -speclib (not shipped embedded speclib/)
	shippedPremises map[string]bool      // premises originating from shipped embedded speclib/ modules
	shippedPreds    map[string]bool      // predicates declared by shipped embedded speclib/ modules
	userRawViper    []string             // non-shipped raw Viper blocks/clauses/statements emitted
	userAssumedDecl []string             // non-shipped assume func / assume pure func / bodiless pure func with ensures
	ghostPure       []string             // bodied ghost `pure func` Viper names (probed by vacuity)
	vprMeasures     []string             // termination summary computed from emitted Viper
	methodDecreases bool                 // true while translating a function body that carries a decreases clause
	sidecarGhosts   []ghostBlock         // /*@ ... @*/ blocks attached via -spec
	used            map[int]bool
	structs         map[string]bool
	fields          map[string][]structField         // struct key -> its fields, in order
	adts            map[string]string                // struct key -> generated ADT declaration
	refField        map[string]bool                  // Owner_field whose address is taken: a heap object
	refStruct       map[string]string                // such a field -> the struct key it holds
	cellField       map[string]string                // Owner_field, a scalar whose address is taken -> its cell field
	valueRecv       bool                             // translating a value receiver's type; see sharedField
	readShare       map[string]bool                  // assumed method -> requires only a fractional share of its receiver
	pkgImplied      []string                         // modules implied by the imports of the file's whole package
	pkgHasValueMap  bool                             // the package names avl/pkgmap: one tree model per package
	gnoSpecPkgs     map[string]bool                  // import paths a `use` names: their API is the spec
	locUse          gnolang.Expr                     // the operand a call or selector uses as a location
	lifted          []string                         // function literals, as top-level methods
	litCount        int                              // names them apart
	contracts       map[string]bool                  // declared callback contracts
	contractClauses map[string][]string              // and their clauses, for a literal to be checked against
	contractSig     map[string]string                // the Gno signature each one was written with
	callbackOf      map[string]string                // parameter -> the contract it is bound to
	loopNames       map[string]string                // the loopShadow in force while a loop is translated
	loopVars        map[string]bool                  // the variables a loop header declares (T199)
	contractParams  map[string][]string              // contract -> its parameter names, in order
	contractTypes   map[string][]string              // contract -> the Viper type of each parameter
	contractGo      map[string]map[string]types.Type // contract -> parameter -> its Gno type
	callbackCtx     map[string][]string              // parameter -> the context the bound contract needs
	paramContract   map[string]map[int]string        // function -> which parameters are bound, package-wide
	paramCtx        map[string]map[int][]string      // function -> parameter -> its context names
	litContract     string                           // the contract the literal being lifted must meet
	litCtx          []string                         // and the context names it is lifted with
	litCtxVals      map[string]string                // constant context arguments to pin
	litOuter        map[string]bool                  // names in scope where the lifted literal was written (T199)
	litIterGlobal   string                           // the global an iteration callback may not write
	inIterCb        bool                             // translating an iteration callback's body
	resultTyped     bool                             // a `var a, b = f()`: each name takes f's result type
	ghostCtx        map[string]types.Type            // context parameters a ghost statement may name
	fits            []fitReq                         // (named function, contract) pairs owed a fit method
	fnBodies        map[string]fnBody                // a clause-less function's translated body, for its fits
	fitRecv         map[fitReq]types.Type            // a method value's fit -> its receiver's Go type
	selfMarks       int                              // clauses naming `self` deferred, to check each is a contract's
	fnAlias         map[string]string                // local -> the package function it was defined as
	aliasDef        map[gnolang.Expr]bool            // such a definition: its right side true, its left false
	litAlias        map[string]*gnolang.FuncLitExpr  // local -> the function literal it was defined as
	slotUse         bool                             // translating an alias where a contract is required
	slotFields      map[string]string                // Owner_field marked `// @ slot C` -> C
	slotGlobals     map[string]string                // package-level variable marked `// @ slot C` -> C
	slotFrom        map[string]string                // a defined type's slot field -> the one it copies
	ghostResult     map[string]types.Type            // ghost function -> its Gno result type
	refusedGhosts   map[string]bool                  // ghost predicates/functions refused during declaration
	stateFree       map[string]bool                  // ghost functions with no requires: they read no state
	resultTypes     map[string][]string              // function -> the Viper type of each result
	adtOrder        []string                         // declaration order, for a stable output
	lifting         int                              // how many function literals deep we are
	pkg             string                           // the package being translated
	loopSpec        []string                         // invariants waiting for the next loop
	types           map[string]string                // name -> Viper type, for fields and locals
	gnoType         map[string]string                // name -> Gno type, e.g. "[]int"
	sigs            map[string]string                // function -> Viper type of its first result
	ti              *typeIndex                       // go/types results, keyed by span
	ifaceBoxed      map[string]bool                  // types box lifted into an interface (A159)
	ifacePending    map[string]gnolang.Span          // unencodable float types compared, refused once boxed
	eqSet           map[string]types.Type            // file types whose == is modeled (eqModeled), built once
	eqStack         map[string]bool                  // dynamic types ifaceEq is expanding, to stop recursion
	private         map[types.Object]bool            // the current function's private locals (opaque.go)
	localGo         map[string][]types.Type          // local name -> its Go types (A9), for the opaque-call forget
	curFD           *gnolang.FuncDecl                // the function being translated, for its result types
	refTemps        map[string]types.Type            // hoisted call results and operand snapshots holding a reference
	refTempAt       map[string][2]int                // refTemps -> {statement seq, enclosing block id} (T249 r3)
	refTempAlias    map[string]string                // refTemp -> the local it was copied into (T249 r3)
	bodyNames       map[string]bool                  // names of the body's own variables -> one holds a function (localNames)
	blockSeq        int                              // block ids handed out by block()
	blockIDs        []int                            // the blocks enclosing the statement being translated
	stmtSeq         int                              // translation order, so "declared earlier" is exact
	resultTemps     map[string]types.Type            // temporaries a return assigned to a result (T249)
	localObj        map[string][]types.Object        // local name -> its declared variables (A9)
	rename          map[string]string                // parameter -> local copy, inside one function
	tags            map[string]int                   // type name -> its dynamic-type tag
	refEqTags       map[int]bool                     // positive tags for named non-float basic types (reflexive ==)
	pkgPaths        map[string]map[string]bool       // package name -> the paths reachable under it
	pkgPathsOf      *types.Package                   // the package pkgPaths was walked from
	extern          map[string]string                // name -> stub for something declared elsewhere
	externOrder     []string
	helpers         map[string]string // model of a Gno builtin, emitted where it is used
	helperOrder     []string
	rlmTags         map[string]int              // another realm's stamp tag (stamps.go)
	ownedReq        map[string][]string         // inferred owned(p), by function
	owned           *ownedPlan                  // T110: owned clauses inferred from the points-to result
	topParam        map[string]bool             // functions whose declaration takes the ghost top (T120)
	realmContext    map[string]bool             // realm-context spec-model functions declared bodyless (T199)
	frameReq        map[string][]string         // inferred frameOf(rlm) == top, by function (T120)
	fnvalueReq      map[string]map[int][]string // function-value trampoline key -> literal tag -> frame terms to forward (T120)
	strText         map[string]string           // strLit_ helper -> the string it states
	strNamed        map[string]bool             // strings a contract names: their bytes are stated
	vacFacts        map[string][]vacTypeFact    // per-method/pure-func Go-type range facts for entry vacuity probes
	vacSeq          int                         // counter for unique vp_* locals in vacuity type facts
	elemFields      map[string]string           // elem_T_v -> its declaration, emitted where used
	elemOrder       []string
	envFields       []string              // a closure's captured variables, as fields
	envOf           map[int][]string      // literal tag -> the footprint its captures need
	selfOf          map[int][]string      // method value tag -> what its contract says of the receiver
	claimEnvs       map[string]bool       // method values whose contract says what a field holds (envClaims)
	envTags         []int                 // in declaration order
	structType      map[string]types.Type // struct key -> its Go type, to declare its fields on demand
	mapFields       map[string]string     // map_K_V -> its declaration, emitted where used
	mapOrder        []string
	cellFields      map[string]string // a cell for a value no ptr_ field holds
	cellOrder       []string
	closeAfter      []string   // closures to reopen once the call they were made for returns
	defers          []deferral // deferred work, innermost last
	deferState      *deferral  // the defer a gone call is recorded into (T229)
	// T249 r2: one ghost Bool per defer statement, false at the method start
	// and true where the statement runs, so its exit body is guarded.
	deferFlagPrefix string
	deferFlagCount  int
	bodyDeferFlags  []string
	deferFlags      []string        // parallel to defers
	inDeferredBody  int             // inside a deferred function literal's body
	notNil          map[string]bool // package-level vars that cannot be nil
	notNilFlat      [][2]string     // their source names and nullary functions, for notNilPtrKind
	deferEnd        string          // where a `return` inside a deferred body goes
	conflict        string          // one Viper name asked to hold two types
	retGhosts       []string        // ghost statements held back to after a returned call
	safety          bool            // -safety: prove only what needs no annotation
	// nopanic marks the functions whose contract says `// @ nopanic`, by
	// Viper name. nopanicAt records the clause per source line in the
	// pre-pass; nopanicBad reports a `nopanic x` misuse once.
	nopanic         map[string]bool
	nopanicObjs     map[string]bool // the same set, by foreignObjKey identity (V7)
	nopanicAt       map[int]bool
	nopanicBad      map[int]bool
	nopanicIf       map[int]nopanicIfInfo // `nopanic if C` per source line
	nopanicCond     map[string]string     // Viper name -> C as written, for conditional nopanic
	npc             string                // this body's entry snapshot of C, "" when bare
	specWrap        bool                  // spec arithmetic wraps as the VM does (C of nopanic if)
	npifAtCall      bool                  // the caller of callTarget checks the nopanic callee itself
	nopanicReq      map[string][]string   // generated requires per proved function (N7)
	nopanicVacuous  map[string]bool       // its requires is false: the claim is vacuous
	nopanicLines    []nopanicLine         // ghost lines held until the file is out (N1-N6)
	nopanicCalls    map[string][]string   // every callee a listed function must rely on (N8)
	nopanicVpr      map[string]*vprDecl   // the emitted declarations, for the raw/ghost rules
	nopanicFiles    []nopanicFileInfo     // per file: whether it carries the clause
	nopanicSpec     []nopanicSpecBlock    // author spec blocks, for V5
	nopanicInline   []nopanicInlineBlock  // a /*@ block inside a nopanic body (W6)
	retagClass      map[string]bool       // struct identities two pointer types share (C7-5)
	heapArray       map[string]int64      // Owner_field -> length, for an array field the package slices
	heapArrayElem   map[string]types.Type // Owner_field -> that array's element type
	assignedVars    map[gnolang.Name]bool // package-level variables some statement assigns
	labelsUsed      map[string]bool       // Go labels a goto may reach
	frames          []*branchFrame        // loops and switches break and continue can leave
	labelCount      int                   // names their labels apart
	declared        map[string]bool       // method names already declared in this file
	assumedLib      map[string]bool       // an `assume func` declares it: the call's contract is its effect
	assumedRefRecv  map[string]bool       // an `assume func` whose receiver parameter is Ref
	needsNilSlice   bool                  // package compares a slice to nil or boxes a slice into an interface
	assumedVariadic map[string]bool       // a clause-less variadic `assume func`, by its unsuffixed name
	assumedNoop     map[string]bool       // foreignObjKey of a shipped clause-less assume that changes nothing
	results         map[string]int        // function -> how many results it returns
	boxed           map[string]string       // addressed variable -> its cell field, inside one function
	cellAllocObj    map[types.Object]bool   // Go objects whose cell was already allocated in this body
	sliceAssertTags map[string]bool         // tagKeys of slice types appearing in type assertions (lazy)
	boxedStruct     map[string]string     // addressed struct variable -> its struct name
	boxCell         map[string]string     // where a captured boxed struct lives, inside a literal
	boxedArr        map[string]boxArr     // sliced local array -> its element shape, inside one function
	arrCell         map[string]string     // where a captured boxed array's header lives, inside a literal
	arrWhy          map[string]string     // array local -> why slicing it stays refused
	boxAlias        map[string]string     // pointer local -> the addressed struct whose box it names
	refAlias        map[string]string          // p := &s of a struct global -> the variable's location
	refAliasGlobal  map[string]map[string]bool // pointer local -> globals it may alias, for write inference
	globalAlias       map[string]bool            // local variable that may alias package-level storage (ptr/slice/map/iface)
	persistRefAlias   map[string]bool            // local variable that may alias package-level or parameter/call storage
	typeInvNonNilReqs []certRequire              // synthetic `p != nil` obligations from unguarded *T type invariants
	ownSitePrefixes map[string]bool       // allocation-site prefixes of this package's files
	locals          map[string]bool       // names already declared in this function
	out             *strings.Builder
	dropped         []droppedFunc // functions we could not translate
	invVpr          map[string]string // each package invariant, and "rule "+name, as translated for an entry
	refusedInvs     map[string]string // each invariant refused in this translation, to its message
	dropInvs        map[string]bool   // those an earlier translation refused: not stated at all
	library         bool          // a /p/ package: the VM freezes its variables once it is deployed
	pkgRefused      bool          // some function of the package has a body we refused (F4)
	emitted         []string      // Viper names of the functions we kept
	assumed         []string      // dropped, but their contract is taken on trust
	premises        []string      // imports the author gave a contract with `assume func`
	oracleChecked   []string      // premises whose shipped clause an oracle runs on the VM
	leanChecked     []string          // premises matched by a -lean-manifest (claimed in Lean, not re-checked by gnoprove)
	leanCheckedLvl  map[string]string // premise -> "limb-refinement" | "bitvec-model"
	// A pure assumed function with no clauses promises only the same
	// answer for the same argument -- far weaker than a contract, and a
	// reader of a certificate has to be able to tell the two apart.
	reads        []string
	readsChecked []string // reads whose shipped declaration an oracle tests for stability
	// T107c: the /p/ or stdlib calls whose writable argument the callee may
	// write through, so the call asserts the object is this realm's.
	launderWrites []string
	launderSeen   map[string]bool // the pointer types on the way to a check inside a receiver another may own
	// A call whose callee is decided at runtime -- a method on an
	// interface a gno.land package declares. A static cross-package
	// call cannot re-enter, because import cycles are forbidden; an
	// interface value can hold anything at all.
	dynamic map[string]bool
	// The abstract methods interfaceDecl emits: a call through a local
	// interface forgets its reach like any other opaque call (T229).
	localIface map[string]bool
	// Filled on the second pass: per method, the permissions a dynamic
	// call inside it could reach by re-entering through an exported
	// function. They are havoced at the call site.
	reentrantHavoc    map[string][]string
	entryBank         map[string]bool            // crossing functions that assume originCredited
	mutatesArgs       map[string]bool            // assume func taking non-sealed interface -> havoc arg reach via foreignArgLocs
	initMethodSet     map[string]bool            // exact Viper method names generated from Go `func init()` declarations
	globalMut         map[string]map[string]bool // method -> package vars mutated via field/index/method writes
	fnRetGlobals      map[string][]string        // own func/method -> package vars its return values may alias
	pkgGhostBlocks    []string                   // all ghost declaration texts in the package (for rule dependency closure)
	realmTainted      map[string]bool            // locals assigned a realm value (including boxed in any/composite)
	litDepth          int      // > 0 while a function literal's body is translated
	pendingShapes     []string // slice-header facts to inhale once invAfter gave the header back
	inMethod          string
	specOwner         string                     // the ghost declaration being translated, "" outside one
	specDecls         map[string]bool            // ghost declarations that may hold calls of their own
	specSeeds         map[string]bool            // ghost names a verified function's contract or body calls
	specCalls         map[string]map[string]bool // ghost declaration -> ghost names its text calls
	pureAssumed       []string                   // bodiless pure functions whose ensures are assumed
	pureTested        []string                   // oracle-tested pure functions, listed only if reached
	top               string                     // the current frame id in scope: a ghost param or a fresh local
	topEntry          string                     // a crossing function's realm parameter, which mints that frame
	ghostNames        map[string]bool            // every ghost callable the package declares, registered before any ghost text
	ownGhosts         map[string]bool            // of ghostNames, what a ghost block of the package itself declares
	pkgGhostNames     map[string]bool            // what a sibling file declares, found before Package runs (T179)
	pkgCollisionNames map[string]bool            // the same over the files type-checking loads (T179 fix8)
	pkgFieldGlobal    map[string]string          // Viper field name -> owning global, package-wide (T179 fix5)
	ghostRefused      map[string]bool            // ghost names already refused as collisions (T179 fix7)
	litPathMethod     string                     // a lifted literal's Viper name, while its body is translated
	// escapes: functions whose value leaves to an uncontracted place, proved
	// as entries (from the first pass); dynCallers: methods with a dynamic
	// call; callInv: the current method's invariants asserted at one.
	escapes      map[string]bool
	dynCallers   map[string]bool
	invReq       map[string]bool            // unexported methods assuming the invariant (invRequirers)
	escInto      map[string]string          // imported package path -> the escape into it
	litDyn       []int                      // per literal lifted: -1 contracted, 1 a re-entering call inside
	litCon       []string                   // per literal lifted: the contract it is checked against
	reContract   map[string]bool            // contracts some fitted value re-enters through (first pass)
	invKeep      map[string]bool            // invariant requirers that write none of its globals (invKeepers)
	invFree      map[string]bool            // entries that cannot touch the invariant (invFreeEntries)
	litReenter   map[string]bool            // contracts a fitted literal re-enters through (this pass)
	litCallees   map[string]map[string]bool // contract -> what the literals fitted to it call
	litUse       map[string]map[string]bool // contract -> globals its fitted literals touch directly
	litWrit      map[string]map[string]bool // contract -> of those, which they write
	litTagCon    map[int]string             // lifted literal tag -> the contract it is checked against ("" if none)
	litShape     map[int]string             // lifted literal tag -> the fnvalue trampoline key for its shape
	litEmitted   map[int]bool               // lifted literal tag -> its method survived translation
	sibling      map[string]bool            // stubs of functions a sibling file declares
	assumedSib   map[string]bool            // same-package functions given an assume contract: may write any global
	sibFuncs     bool                       // untranslated code is reachable indirectly: a literal, a method, an exported function, or a function used as a value

	// Who else writes this package's state (outsiders.go).
	outside     outsideWriters
	retyped     map[string]string // a field a pointer conversion gives a second type -> where
	siblings    []string // files of the package with code, not given
	siblingRetypes string // a pointer conversion to another type in a file not checked here
	checkedHere map[string]bool // the package's files this run proves, by base name
	heldOutside map[string]bool       // the package's types an importer can hold
	litDoors    map[string]string     // lifted literal that left the package -> where it is written
	heldIn      map[*typeIndex]*holds // per file, the locals something else holds (latereads.go)

	noContract   map[string]bool            // stubs of contract-less functions another package declares
	contractRan  map[string][]string        // contract -> what a call through it takes and gives back of the package's state
	runsParam    map[string]bool            // functions with no body here: they may run a callback they are handed
	boundArg     map[string]map[int]bool    // of those, by types.Func.FullName: the arguments bound to a contract
	contractNeed map[string][]string        // contract -> globals a body fitted to it holds
	callInv      []string                   // nil until the first dynamic call asks
	callInvPkg   []string                   // its package-invariant part, before the type clauses
	callTypeInv  []string                   // the entry's type invariants on its slots
	invScope     *specScope
	invFd        *gnolang.FuncDecl
	// Package-level variables. Gno has them; Viper does not, so each
	// gets a field on one object and a function that touches one says
	// so in its contract. globalUse/globalCalls are gathered on the
	// first pass; globalNeed is the transitive answer the second pass
	// writes into the contracts.
	globals     map[string]string          // Gno name -> Viper type
	globalOrder []string                   // declaration order, so output is stable
	globalCell  map[string]string          // a scalar global a pointer method needs a location for -> its cell field
	globalMap   map[string]bool            // a map global written by key -> whether its contents are unaliased
	grantParams map[string]bool            // an entry's formals, while refuseAliasedGlobalGrants runs
	grantPreds  []string                   // predicates being expanded by predFootprint, outermost first
	grantRecHit map[string]bool            // a predicate predFootprint re-entered: it is recursive
	globalNonNil    map[string]bool        // a map or pointer global that holds a new object from the start, at every store
	globalShare     map[string]bool        // a reference global some store may alias with another (not fresh-only)
	globalAddressed map[string]bool        // a package global whose address (&g) is taken somewhere in the package
	writtenFields map[string]bool          // struct Viper field key (`S_f`) written or addressed after allocation
	writtenShapes map[string]bool          // struct shape (`identityTypeString\x00field`) written or addressed after allocation
	globalUse   map[string]map[string]bool // method -> globals it touches directly
	globalWrite map[string]map[string]bool // method -> globals it writes directly
	globalCalls map[string]map[string]bool // method -> package functions it calls
	globalNeed  map[string][]string        // method -> globals it must hold (write first)
	globalWrit  map[string]map[string]bool // method -> of those, which it may write
	// globalPathTerms is the inferred element-field permissions for a
	// literal-indexed package array/slice element path, by method and global.
	globalPathTerms map[string]map[string][]pathTerm
	// calleePathTerms is the field permissions a declared callee's contract
	// asks of a package-variable actual, by caller method and global.
	calleePathTerms map[string]map[string][]pathTerm
	// The realm invariant: what every exported entry point may assume
	// on the way in and has to re-establish on the way out, which is
	// what makes it hold between transactions.
	invariants []string
	// Package-level parametric entry rules (`// @ rule <name>: <expr>`):
	// relational postconditions automatically enforced on every exported entry
	// point (and escaping callback), inspired by Certora CVL parametric rules.
	entryRules []entryRule
	rulesRead  []ruleReads // see halfDoneRule
	// assumedFn: functions with an assumed contract; typedModel: see noteAssumedFn
	assumedFn, typedModel map[string]bool
	// Type invariants and what placing them needs; see globals.go.
	tinv treeInvState
	// The `// @ noreentry` latches: a realm's own claim that nothing
	// can re-enter while one is set. Checked, never believed.
	guards []string
	// Whether `function globals()` has already been emitted up front,
	// so the late path for a sibling file's variable does not declare
	// it a second time -- Viper reads two as one name and loses the
	// file.
	globalsDeclared bool
	bindings        []string            // parameters bound to a callback contract with `is`
	notCovered      []string            // dropped with no contract: they promise nothing
	gnoNames        map[string]string   // Viper name -> the Gno declaration it came from
	gnoLine         map[string]int      // Viper name -> line of that declaration
	preds           map[string]bool     // predicates the ghost declarations declare
	predAcc         map[string]predAccs // a bodied predicate's formals and acc terms
	// The predicates an opaque call forgets wholesale (T237), known before
	// the bodies are translated; opqPredErr names one that cannot be quantified.
	opqPreds   []predForget
	predClaims map[string]bool // predicates that say what a field holds
	heapFuncs  map[string]bool // functions that ask for a ticket
	fixed      map[string]bool // fields that stay what they are (fixedNames)
	opqPredErr string
	// opqPredBad: the declaration list could not be read completely, so every
	// opaque call refuses (T235r2 C1).
	opqPredBad bool
	// opqRefErr: a predicate used in a ghost statement that no declaration
	// names, so an opaque call could not forget it (T239 C2).
	opqRefErr string
	// wandWhy: the file uses a magic wand, which nothing can forget (T239 B).
	wandWhy string
	// T239 A: a return that leaves a loop with an opaque call skips the
	// post-loop forget, so the function's exit forgets again behind a flag.
	opqFlag     string
	opqFlagUsed bool
	opqNoInv    bool // a call in this function may have broken the invariant and does not owe it
	invHanded   bool // the call being translated is one
	opqLoopRet  bool
	errBase     int
	pure        map[string]bool // functions a specification may call
	pureDecls   map[string]bool // same-package `// @ pure` FuncDecls discovered before body pass
	tmp         int
	opqPFns     []string // snapshot functions a quantified forget declares
	// A quantified forget inside any loop crashes the prover, so the depth
	// of enclosing loops refuses it (T254).
	loopQuant int
	havocSpan gnolang.Span // the call whose forget is being emitted
	havoc     int          // counter for havocBound names
	errs      []string
	// cuts are paths the model deliberately drops, reported as CUT lines:
	// today only a conversion from a value that may be another realm's
	// readonly object (gnoprove-realms.md §6, T107b).
	cuts []string
	// a package's init functions after the first: init_2, init_3, ...
	initNames  map[*gnolang.FuncDecl]string
	multiInits []initRecord
	// structs typeDecl refused: their fields are never declared
	refusedStructs       map[string]bool
	refusedSiblingValues []string
	// package-level functions, which no parameter or local may shadow
	pkgFuncs map[string]bool
	// Reads under a guard (the right of && or ||), and the target an
	// assignment writes: neither gets a range, see readRange.
	guarded int
	// guardConds are the lazy operands a right-hand side runs under:
	// a panicking type assertion there is asserted only when they hold.
	guardConds []string
	// guardDepth is the len(t.guardConds) already wrapped by the enclosing
	// emitGuarded: nested &&/|| inside an argument adds new conditions beyond
	// guardDepth and gets its own inner `if (...)` guard.
	guardDepth int
	// pureOverflow collects -check-overflow conditions while translating a
	// // @ pure function body so a companion method verifies them.
	pureOverflow []string
	writeAt      gnolang.Expr
	ranges    map[string]bool // the range lines readRange emitted, for forStmt

	pkgVarNames map[gnolang.Name]bool // every package-level variable, assigned or not
	hidableVars map[gnolang.Name]bool // the same, with those of files not in this run

	envObjs    []envObj                       // closures this body made (or is) that hold captures
	envCaps    map[string][]envCap            // what each closure object captured
	envCall    map[*gnolang.CallExpr]int      // a stub call that lends them out, by marker
	callArgs   map[*gnolang.CallExpr][]string // the Viper arguments a call was emitted with
	argExprs   map[*gnolang.CallExpr][]string // the same arguments before interface boxing
	argLocs    map[*gnolang.CallExpr][]string // a no-contract call's forget reach, walked before its lend
	reachSpan  gnolang.Span                   // the call whose reach is being walked (refusals anchor here)
	reachValue bool                           // inside structValueReach: the current expr is a pure struct value, not a re-aimed heap field
	// reachPkgVar: the forget of a package variable, whose slices may have no
	// held header after an earlier forget.
	reachPkgVar bool
	// elemProbe: elemReach answers a nested-container refusal probe, so it
	// keeps the per-slot walk the emitted formula no longer uses (T331).
	elemProbe bool
	// widePending holds the heap fields a self-referring own type reaches:
	// the next opaque forget takes them type-wide (T246 W1-W3).
	widePending map[string]bool
	// keptCells: the package struct cells the current opaque forget leaves
	// alone, because it forgets every field behind them.
	keptCells map[string]bool
	// capturedVar: the variables captureOpaque copied a place into.
	capturedVar map[string]bool
	lends       int // numbers those markers
	// calls through a package-level slot: they may re-enter
	reenterCalls map[*gnolang.CallExpr]bool
	// a composite literal's value bound for a slot field -> that slot
	slotValues map[gnolang.Expr]slotDest
	// snapped: operands snapOperands evaluated early, read back once by expr.
	snapped map[gnolang.Expr]string
	// snapFrozen: a saved global read, which a later call in the same
	// expression may assign, so it is never the live variable (A90).
	snapFrozen map[string]bool
	// forcedSnap: a snapped call operand is its result temporary, so a
	// location use reads it back too rather than calling again (T232).
	forcedSnap map[gnolang.Expr]bool
	// holdSnap: a write target's operand stays its temporary for the whole
	// statement, so the read and the write share it (T241 round 2).
	holdSnap map[gnolang.Expr]bool
	// cells shared by several literals: how many hold each, and what this
	// body lends besides the envs (see expandLends)
	cellShare map[string]int
	// names renameParamShadows must not pick: the enclosing function's,
	// while a literal inside it is renamed
	renameAvoid map[gnolang.Name]bool
	lendSkip    map[int]map[string]bool // per lend marker: closures passed in, not lent
	lendKind    map[int]lendKind        // per lend marker: why it lends
	// the exposed set's frame half (exposed.go)
	litEsc     map[*gnolang.FuncLitExpr]string
	refEsc     map[*gnolang.RefExpr]string
	mvEsc      map[*gnolang.SelectorExpr]string
	escEnv     map[string]string // closure objects of this frame that left it
	escCells   []escCell         // slots of this frame whose address left it
	exposed    []string          // the EXPOSED entries, package-wide
	reentReach map[string]bool   // own functions reaching a re-entry point
	opaqueSet  map[string]string // own functions reaching an opaque call, with why (opaque.go)
	ownBodies  map[string]bool   // Viper names of the functions this translation walks

	// the statement each call and selector sits in, and whether the body
	// has no loop, goto, defer or literal (exposed.go, leftBefore)
	stmtOf   map[gnolang.Expr]gnolang.Span
	straight bool

	fieldShapes map[string]shapeFields // owner -> its heap fields' shape (T298)
	fieldRename map[string]string      // Owner_field -> the name unifyShapeFields emitted for it
	// T235r2: a named struct type some file selects a field on is not sealed;
	// a Viper name two foreign functions share is refused; a ghost contract
	// binds to the Go object it was written for.
	fieldSel       map[string]bool
	collide        map[string]string
	assumeObj      map[string][]*types.Func
	assumePkgPath  map[string][]string     // Viper name -> canonical import path(s) required by module binding
	composeModPath map[string]string       // module name -> COMPOSE-IMPORT path
	ghostParams    map[string][]types.Type // ghost/pure callable name -> parameter Go types
	predBodies     map[string]predText     // the predicates an author wrote out, to read a rule that names one
	pureRetWidth   map[string]string       // Viper pure function name -> Go int width ("U64", "I8", ...)
	// The loops currently being translated, innermost last: an opaque call
	// inside one makes every enclosing loop forget again after it (T235r2 D).
	loops   []*loopCtx
	pt      *pointsTo                    // the exposed set's points-to solution (pointsto.go)
	ptFuncs map[string]*gnolang.FuncDecl // own functions, by Viper name
	ptTi    map[string]*typeIndex        // own functions, by Viper name -> their file's types
	ptFiles []*gnolang.FileNode          // the walked files, for the completeness test
	pkgFiles []*gnolang.FileNode         // all parsed files of the package, for confinedGlobal analysis
	pkgTIs   []*typeIndex                // matching typeIndex per file in pkgFiles
	tb      *typeBound                   // the type bound over the same package (typebound.go)
	shared  []sharedCell

	// Flagged speclib stubs (T307b): Viper name -> C ("" when plain), and
	// object -> edge name; specModule is the module being read, "" for user text.
	stubFlag       map[string]string
	stubObjs       map[string]string
	stubWrites     map[string]bool // a flagged stub that writes its receiver
	stubWriteNames map[string]bool      // a flagged method stub with no go/types object
	ghostExempt    map[string]bool      // avl/ledger and avl/map ghost functions (C80)
	stubShow       map[string]string    // a flagged stub as the report names it
	specModule     string
	specModuleArg  string
}

func newTranslator(src string, ti *typeIndex) *translator {
	ti.unaliasIndex()
	stampIdents = ti != nil && ti.realm != ""
	return &translator{
		ti:              ti,
		out:             &strings.Builder{},
		lines:           strings.Split(src, "\n"),
		used:            map[int]bool{},
		structs:         map[string]bool{},
		fields:          map[string][]structField{},
		notNil:          map[string]bool{},
		heapArray:       map[string]int64{},
		heapArrayElem:   map[string]types.Type{},
		adts:            map[string]string{},
		refField:        map[string]bool{},
		refStruct:       map[string]string{},
		cellField:       map[string]string{},
		globalCell:      map[string]string{},
		globalMap:       map[string]bool{},
		globalShare:     map[string]bool{},
		globalNonNil:    map[string]bool{},
		writtenFields:   map[string]bool{},
		elemFields:      map[string]string{},
		envOf:           map[int][]string{},
		selfOf:          map[int][]string{},
		claimEnvs:       map[string]bool{},
		structType:      map[string]types.Type{},
		mapFields:       map[string]string{},
		cellFields:      map[string]string{},
		envCall:         map[*gnolang.CallExpr]int{},
		callArgs:        map[*gnolang.CallExpr][]string{},
		argExprs:        map[*gnolang.CallExpr][]string{},
		envCaps:         map[string][]envCap{},
		contracts:       map[string]bool{},
		contractClauses: map[string][]string{},
		contractSig:     map[string]string{},
		callbackOf:      map[string]string{},
		slotFields:      map[string]string{},
		slotGlobals:     map[string]string{},
		slotFrom:        map[string]string{},
		reenterCalls:    map[*gnolang.CallExpr]bool{},
		slotValues:      map[gnolang.Expr]slotDest{},
		gnoNames:        map[string]string{},
		gnoLine:         map[string]int{},
		preds:           map[string]bool{},
		predAcc:         map[string]predAccs{},
		dynamic:         map[string]bool{},
		localIface:      map[string]bool{},
		reentrantHavoc:  map[string][]string{},
		entryBank:       map[string]bool{},
		escapes:         map[string]bool{},
		dynCallers:      map[string]bool{},
		invReq:          map[string]bool{},
		escInto:         map[string]string{},
		reContract:      map[string]bool{},
		litReenter:      map[string]bool{},
		contractRan:     map[string][]string{},
		runsParam:       map[string]bool{},
		litCallees:      map[string]map[string]bool{},
		litUse:          map[string]map[string]bool{},
		litWrit:         map[string]map[string]bool{},
		litTagCon:       map[int]string{},
		litShape:        map[int]string{},
		litEmitted:      map[int]bool{},
		sibling:         map[string]bool{},
		assumedSib:      map[string]bool{},
		noContract:      map[string]bool{},
		globals:         map[string]string{},
		globalUse:       map[string]map[string]bool{},
		globalWrite:     map[string]map[string]bool{},
		globalCalls:     map[string]map[string]bool{},
		globalNeed:      map[string][]string{},
		globalWrit:      map[string]map[string]bool{},
		globalPathTerms: map[string]map[string][]pathTerm{},
		calleePathTerms: map[string]map[string][]pathTerm{},
		contractParams:  map[string][]string{},
		fnBodies:        map[string]fnBody{},
		fitRecv:         map[fitReq]types.Type{},
		contractTypes:   map[string][]string{},
		contractGo:      map[string]map[string]types.Type{},
		callbackCtx:     map[string][]string{},
		paramContract:   map[string]map[int]string{},
		paramCtx:        map[string]map[int][]string{},
		readShare:       map[string]bool{},
		ghostResult:     map[string]types.Type{},
		refusedGhosts:   map[string]bool{},
		specDecls:       map[string]bool{},
		specSeeds:       map[string]bool{},
		specCalls:       map[string]map[string]bool{},
		resultTypes:     map[string][]string{},
		types:           map[string]string{},
		gnoType:         map[string]string{},
		sigs:            map[string]string{},
		rename:          map[string]string{},
		tags:            map[string]int{},
		locals:          map[string]bool{},
		extern:          map[string]string{},
		helpers:         map[string]string{},
		declared:        map[string]bool{},
		topParam:        map[string]bool{},
		frameReq:        map[string][]string{},
		fnvalueReq:      map[string]map[int][]string{},
		realmContext:    map[string]bool{},
		results:         map[string]int{},
		pure:            map[string]bool{},
		pureDecls:       map[string]bool{},
		nopanic:         map[string]bool{},
		nopanicObjs:     map[string]bool{},
		nopanicAt:       map[int]bool{},
		nopanicBad:      map[int]bool{},
		nopanicReq:      map[string][]string{},
		nopanicVacuous:  map[string]bool{},
		nopanicCalls:    map[string][]string{},
		nopanicCond:     map[string]string{},
		stubFlag:        map[string]string{},
		stubObjs:        map[string]string{},
		stubWrites:      map[string]bool{},
		stubWriteNames:  map[string]bool{},
		ghostExempt:     map[string]bool{},
		stubShow:        map[string]string{},
		boxed:           map[string]string{},
		boxedStruct:     map[string]string{},
		boxCell:         map[string]string{},
		boxedArr:        map[string]boxArr{},
		arrCell:         map[string]string{},
		arrWhy:          map[string]string{},
		boxAlias:        map[string]string{},
		refAlias:        map[string]string{},
		refAliasGlobal:  map[string]map[string]bool{},
		globalAlias:     map[string]bool{},
		persistRefAlias: map[string]bool{},
		ownSitePrefixes: map[string]bool{},
		ranges:          map[string]bool{},
	}
}

// constantAt is the constant at span; one go/types rounded is refused, since
// its value may not be the VM's.
func (t *translator) constantAt(span gnolang.Span) constant.Value {
	if t.ti.inexactAt(span) {
		t.errorf(span, "%s", inexactConstMsg)
		return t.ti.constantRaw(span)
	}
	return t.ti.constantAt(span)
}

func (t *translator) errorf(span gnolang.Span, format string, args ...any) {
	t.errs = append(t.errs, fmt.Sprintf("%d: %s", span.Pos.Line, fmt.Sprintf(format, args...)))
}

// ---------- identifiers ----------

// viperKeywords are Viper's reserved words and built-in type names. A Gno
// identifier equal to one (`exists`, `Map`, `Set`) is mangled by ident in
// every position, and the self-check flags any declaration that still is one.
var viperKeywords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`Map Seq Set Multiset Int Bool Perm Ref
		Rational Collection result exists forall forperm old none write wildcard
		null true false let in union intersection setminus subset unfolding
		applying fresh constraining new acc perm method function predicate
		domain axiom field label goto if elseif else while var returns requires
		ensures invariant decreases inhale exhale assert assume fold unfold
		package apply import define unique adt refute quasihavoc quasihavocall
		elem ghost pure seq set multiset returning outline lemma copy backend
		epsilon lhs asserting assuming derives without inhaling exhaling folding
		packaging interpretation interpretations`) {
		m[w] = true
	}
	return m
}()

// preludeNames are the domains, domain functions, and axioms the prelude declares
// (decls.go). Viper has one namespace per file, so a Gno identifier equal to
// one (`aloc`, `alocInj`, `runesFit`, `fEq`, `Arr`, ...) is mangled like a keyword.
// Top-level functions (like strLt) stay unmangled so specifications may name them.
var preludeNames = func() map[string]bool {
	names := map[string]bool{}
	reDom := regexp.MustCompile(`(?m)^domain\s+([A-Za-z_$][\w$]*)`)
	for _, m := range reDom.FindAllStringSubmatch(prelude, -1) {
		names[m[1]] = true
	}
	reDomFn := regexp.MustCompile(`(?m)^\s+(?:function|axiom)\s+([A-Za-z_$][\w$]*)`)
	for _, m := range reDomFn.FindAllStringSubmatch(prelude, -1) {
		names[m[1]] = true
	}
	return names
}()

// isHelperName reports a name of a builtin model slices.go declares on
// demand: append, appendAll or copy, then an element field's suffix.
func isHelperName(name string) bool {
	if strings.HasPrefix(name, "mapDelete_") {
		return true
	}
	for _, p := range []string{"appendAll", "append", "copy"} {
		if rest, ok := strings.CutPrefix(name, p); ok {
			switch {
			case rest == "Int", rest == "Bool", rest == "Str", rest == "Ref", rest == "Flt":
				return true
			case strings.HasSuffix(rest, "_v") && rest != "_v":
				return true
			}
		}
	}
	return false
}

// branchFrame is a construct break or continue can leave. Viper has
// neither, but it has goto: break jumps past the construct and continue
// jumps to the step that closes a loop body. A switch carries no continue
// label, because Go's continue never leaves one.
type branchFrame struct {
	brk, cont         string
	brkUsed, contUsed bool
}

// reHavocName is the spelling havocBound gives a forget binder (hq0, hk1).
var reHavocName = regexp.MustCompile(`^h[a-z][0-9]+$`)

// mangleNonASCII rewrites any non-ASCII rune in a Gno identifier into a valid
// ASCII Viper identifier fragment using a bijective `gnoU_` escape:
//   - any literal `gnoU_` in an identifier gets an extra `_` (`gnoU__`)
//   - any non-ASCII rune r becomes `gnoU_<hex>_` (hex never starts with `_`)
// Thus distinct Gno identifiers (e.g. `α` vs `u_3b1_` vs `gnoU_3b1_`) never
// collide, while pure ASCII identifiers without `gnoU_` are unchanged.
func mangleNonASCII(name string) string {
	needsEscape := strings.Contains(name, "gnoU_")
	if !needsEscape {
		for i := 0; i < len(name); i++ {
			if name[i] >= 0x80 {
				needsEscape = true
				break
			}
		}
	}
	if !needsEscape {
		return name
	}
	escaped := strings.ReplaceAll(name, "gnoU_", "gnoU__")
	var b strings.Builder
	for _, r := range escaped {
		if r < 0x80 {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "gnoU_%x_", r)
		}
	}
	return b.String()
}

var stampHelperNames = map[string]bool{
	"rlm": true, "pctx": true,
	"frameCurrent": true, "frameOrigin": true, "frameRealmAddr": true,
	"frameOf": true, "framePrev": true, "frameRealmPath": true,
	"frameIsUserCall": true, "frameIsUserRun": true, "frameIsCode": true, "frameIsUser": true,
}

// ident keeps the Viper namespace one-to-one: a name in a renamed class, or
// one already ending in _g, gets another suffix, so hq0_g and hq0 are distinct.
// A $ is an escape no Gno name can spell, so applying ident again is safe.
func ident(name string) string {
	name = mangleNonASCII(name)
	if strings.Contains(name, "$") {
		return name
	}
	if viperKeywords[name] || preludeNames[name] || isHelperName(name) || name == envParam ||
		reHavocName.MatchString(name) || strings.HasSuffix(name, "_g") ||
		(stampIdents && stampHelperNames[name]) {
		return name + "_g"
	}
	return name
}

// escapeDerived appends a $ when the function already uses name: a $ cannot
// spell a Gno identifier, so a derived name and a program name never meet.
func (t *translator) escapeDerived(name string) string {
	if len(t.localGo[name]) > 0 || len(t.localObj[name]) > 0 {
		return name + "$"
	}
	return name
}

// trimDerived strips a derived suffix, with the $ a colliding name carries.
func trimDerived(s, suffix string) (string, bool) {
	if b, ok := strings.CutSuffix(s, suffix+"$"); ok {
		return b, true
	}
	return strings.CutSuffix(s, suffix)
}

type structField struct {
	name  string
	viper string
	cell  string     // non-empty when the field's address is taken: ptr_Int, ...
	goTyp types.Type // the declared type, for an array field's N-element zero
}

// pathTerm is one field permission inferred for a literal-indexed package
// array or slice element path such as b[0].A.n (T107d).
type pathTerm struct {
	loc   string
	idx   string
	write bool
}

// ---------- struct types ----------

// ---------- types ----------

// ---------- expressions ----------

// expr translates an expression. Calls are hoisted into temporaries first,
// because Viper methods cannot appear inside expressions.
// operandPure: an operand with no heap read and no call, so it need not be
// copied before a later operand's call (T241 R1).
func (t *translator) operandPure(op gnolang.Expr) bool {
	switch x := op.(type) {
	case *gnolang.BasicLitExpr, *gnolang.FuncLitExpr, *gnolang.ConstExpr:
		return true
	case *gnolang.NameExpr:
		switch x.Name {
		case "nil", "true", "false":
			return t.ti.isUniverse(x, string(x.Name))
		}
	}
	if t.ti.isPackage(op.GetSpan()) {
		return true
	}
	return t.constantAt(op.GetSpan()) != nil
}

// funcPlace: op, a function value, is read from a variable, a field or an
// element, which a later call may change; a declared function stays itself.
func (t *translator) funcPlace(op gnolang.Expr) bool {
	switch x := op.(type) {
	case *gnolang.NameExpr:
		_, isVar := t.ti.objectAt(x.GetSpan()).(*types.Var)
		return isVar
	case *gnolang.SelectorExpr:
		return t.ti.methodOf(x.GetSpan(), string(x.Sel)) == nil && !t.ti.isPackage(x.X.GetSpan())
	case *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr:
		return true
	}
	return false
}

// snapOperands evaluates now, in order, each operand of ops that a later
// operand's call follows: the VM reads it before that call, so the model must
// too (T231). expr returns the snapshot; the returned func drops unread ones.
func (t *translator) snapOperands(ops []gnolang.Expr, pre *[]string, indent string) func() {
	last := -1
	for i, op := range ops {
		if op != nil && t.hasUserCall(op) {
			last = i
		}
	}
	if t.refuseLateReads(ops) {
		return func() {}
	}
	if pre == nil || t.pure[t.inMethod] || last <= 0 {
		return func() {}
	}
	giveBack := t.snapsOf(ops)
	for i, op := range ops[:last] {
		if op == nil {
			continue
		}
		// The value this operand reads now may differ from the live site after
		// a later user call: copy it and keep the copy out of the merge (A99).
		frozen := t.snapOperandFrozen(op, ops[i+1:])
		// An operand that itself calls runs here, in order, and its value is
		// kept for the parent, so its calls are not pushed past later operands.
		if t.hasUserCall(op) {
			if t.snapped == nil {
				t.snapped = map[gnolang.Expr]string{}
			}
			typ := t.viperTypeAt(op)
			v := t.expr(op, pre, indent)
			if typ != "" && !t.ti.isPackage(op.GetSpan()) {
				v = t.snapValue(v, typ, pre, indent)
			}
			t.snapped[op] = v
			if strings.HasPrefix(v, "tmp") && t.types[v] != "" {
				t.noteRefTemp(v, t.ti.at(op.GetSpan()))
			}
			continue
		}
		// A conversion, builtin, literal or address reads the heap too: copy it
		// unless it is provably a constant (T241 R1).
		if t.operandPure(op) {
			continue
		}
		if _, fn := nonNil(t.ti.at(op.GetSpan())).(*types.Signature); fn && !t.funcPlace(op) {
			continue
		}
		typ := t.viperTypeAt(op)
		if t.ti.isPackage(op.GetSpan()) {
			continue
		}
		if typ == "" {
			t.errorf(op.GetSpan(), "an operand read before a later call cannot be copied: this expression is unsupported here")
			continue
		}
		if t.snapped == nil {
			t.snapped = map[gnolang.Expr]string{}
		}
		t.snapped[op] = t.snapValueForced(t.expr(op, pre, indent), typ, pre, indent, frozen)
		if v := t.snapped[op]; strings.HasPrefix(v, "tmp") && t.types[v] != "" {
			t.noteRefTemp(v, t.ti.at(op.GetSpan()))
		}
		if v := t.snapped[op]; frozen && strings.HasPrefix(v, "tmp") {
			// A read a later call may change is a snapshot, not the live
			// site: its forget term names the temporary alone (A90, A99).
			if t.snapFrozen == nil {
				t.snapFrozen = map[string]bool{}
			}
			t.snapFrozen[v] = true
		}
	}
	return giveBack
}

// snapsOf returns what puts back the copies ops have now: a copy an outer
// expression holds must outlive the inner one that copies the same operand.
func (t *translator) snapsOf(ops []gnolang.Expr) func() {
	type snap struct {
		v      string
		forced bool
	}
	held := map[gnolang.Expr]snap{}
	for _, op := range ops {
		if v, ok := t.snapped[op]; ok && t.holdSnap[op] {
			held[op] = snap{v, t.forcedSnap[op]}
		}
	}
	return func() {
		for _, op := range ops {
			delete(t.snapped, op)
			delete(t.forcedSnap, op)
			delete(t.holdSnap, op)
			if h, ok := held[op]; ok {
				t.snapped[op], t.holdSnap[op] = h.v, true
				if h.forced {
					t.forcedSnap[op] = true
				}
			}
		}
	}
}

// snapOperandFrozen reports whether a later operand's user call could change
// the value op reads. A bare local changes only when its address is taken; a
// wider expression changes when a later call can reach one of its names. When
// in doubt it says yes, so both values keep their own forget term (A99).
func (t *translator) snapOperandFrozen(op gnolang.Expr, later []gnolang.Expr) bool {
	roots := t.snapRoots(op)
	if len(roots) == 0 {
		return false
	}
	for n := range roots {
		if obj, ok := t.ti.pkg.Scope().Lookup(n).(*types.Var); ok && obj != nil && !t.locals[n] {
			return true
		}
	}
	name, bare := t.bareLocal(op)
	for _, l := range later {
		if l == nil || !t.hasUserCall(l) {
			continue
		}
		if bare {
			if t.snapAddrTaken(l)[name] {
				return true
			}
			if t.snapRecvRoots(l)[name] && !snapValueKind(t.ti.at(op.GetSpan())) {
				return true
			}
			continue
		}
		for n := range t.snapRoots(l) {
			if roots[n] {
				return true
			}
		}
	}
	return false
}

// bareLocal: op is a local variable read as a whole.
func (t *translator) bareLocal(op gnolang.Expr) (string, bool) {
	if n, ok := op.(*gnolang.NameExpr); ok && t.locals[string(n.Name)] {
		return string(n.Name), true
	}
	return "", false
}

// snapValueKind: a value of this type is reassigned only through its own
// address, so a method call on it cannot change the value read.
func snapValueKind(typ types.Type) bool {
	switch nonNil(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Signature:
		return true
	}
	return false
}

// snapAddrTaken is the root names whose address a later expression takes.
func (t *translator) snapAddrTaken(e gnolang.Expr) map[string]bool {
	out := map[string]bool{}
	gnolang.Transcribe(e, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage == gnolang.TRANS_ENTER {
			if ref, ok := n.(*gnolang.RefExpr); ok {
				if r := t.exprRoot(ref.X); r != "" {
					out[r] = true
				}
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return out
}

// snapRecvRoots is the root name of every call's receiver in e.
func (t *translator) snapRecvRoots(e gnolang.Expr) map[string]bool {
	out := map[string]bool{}
	gnolang.Transcribe(e, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		if call, ok := n.(*gnolang.CallExpr); ok {
			if sel, ok := call.Func.(*gnolang.SelectorExpr); ok {
				if r := t.exprRoot(sel.X); r != "" {
					out[r] = true
				}
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return out
}

// exprRoot is the base variable of a selector or index chain, or "".
func (t *translator) exprRoot(e gnolang.Expr) string {
	for {
		switch x := e.(type) {
		case *gnolang.NameExpr:
			if t.locals[string(x.Name)] || t.ti.isGlobal(x.GetSpan()) {
				return string(x.Name)
			}
			return ""
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.IndexExpr:
			e = x.X
		default:
			return ""
		}
	}
}

// snapRoots is every name op reads, bar package names, types and constants.
func (t *translator) snapRoots(e gnolang.Expr) map[string]bool {
	out := map[string]bool{}
	if e == nil {
		return out
	}
	gnolang.Transcribe(e, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		if nm, ok := n.(*gnolang.NameExpr); ok {
			s := string(nm.Name)
			if !t.ti.isPackage(nm.GetSpan()) && !t.ti.denotesType(nm.GetSpan()) && t.constantAt(nm.GetSpan()) == nil {
				out[s] = true
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return out
}

// snapLHS evaluates a write target's operands before the right-hand side runs:
// a call there keeps its place, and a read before any later call is copied.
// Held snaps survive the statement so an op-assign's read and write agree.
func (t *translator) snapLHS(ops []gnolang.Expr, rhsHasCall, rhsCalls bool, pre *[]string, indent string) func() {
	if pre == nil || t.pure[t.inMethod] {
		return func() {}
	}
	later, calls := make([]bool, len(ops)), make([]bool, len(ops))
	has := rhsHasCall
	for i := len(ops) - 1; i >= 0; i-- {
		later[i], calls[i] = has, rhsCalls
		if ops[i] != nil && t.hasUserCall(ops[i]) {
			has, rhsCalls = true, true
		}
	}
	giveBack := t.snapsOf(ops)
	for i, op := range ops {
		if op == nil {
			continue
		}
		if t.hasUserCall(op) {
			if t.snapped == nil {
				t.snapped = map[gnolang.Expr]string{}
			}
			typ := t.viperTypeAt(op)
			v := t.expr(op, pre, indent)
			if typ != "" && !t.ti.isPackage(op.GetSpan()) {
				v = t.snapValue(v, typ, pre, indent)
			}
			t.snapped[op] = v
			if t.forcedSnap == nil {
				t.forcedSnap = map[gnolang.Expr]bool{}
			}
			t.forcedSnap[op] = true
			if t.holdSnap == nil {
				t.holdSnap = map[gnolang.Expr]bool{}
			}
			t.holdSnap[op] = true
			if strings.HasPrefix(v, "tmp") && t.types[v] != "" {
				t.noteRefTemp(v, t.ti.at(op.GetSpan()))
			}
			continue
		}
		if !later[i] || t.operandPure(op) {
			continue
		}
		if _, fn := nonNil(t.ti.at(op.GetSpan())).(*types.Signature); fn && !t.funcPlace(op) {
			continue
		}
		typ := t.viperTypeAt(op)
		if t.ti.isPackage(op.GetSpan()) {
			continue
		}
		if typ == "" {
			t.errorf(op.GetSpan(), "an operand read before a later call cannot be copied: this expression is unsupported here")
			continue
		}
		if t.snapped == nil {
			t.snapped = map[gnolang.Expr]string{}
		}
		t.snapped[op] = t.snapValue(t.expr(op, pre, indent), typ, pre, indent)
		if t.holdSnap == nil {
			t.holdSnap = map[gnolang.Expr]bool{}
		}
		t.holdSnap[op] = true
		// The store goes where op led before the call, wherever it leads after.
		if calls[i] && !t.unheldLocal(op) {
			if t.forcedSnap == nil {
				t.forcedSnap = map[gnolang.Expr]bool{}
			}
			t.forcedSnap[op] = true
		}
		if v := t.snapped[op]; strings.HasPrefix(v, "tmp") && t.types[v] != "" {
			t.noteRefTemp(v, t.ti.at(op.GetSpan()))
		}
	}
	return giveBack
}

// forceSnapOperands evaluates every write-target operand into a temporary, in
// order, before the right side: a later write must not move a value an earlier
// target read. A bare local is copied too, unlike snapOperands (T241 R4/R5).
func (t *translator) forceSnapOperands(ops []gnolang.Expr, pre *[]string, indent string) func() {
	if pre == nil || t.pure[t.inMethod] {
		return func() {}
	}
	giveBack := t.snapsOf(ops)
	for _, op := range ops {
		if op == nil || t.operandPure(op) {
			continue
		}
		if _, fn := nonNil(t.ti.at(op.GetSpan())).(*types.Signature); fn && !t.funcPlace(op) {
			continue
		}
		if t.ti.isPackage(op.GetSpan()) {
			continue
		}
		typ := t.viperTypeAt(op)
		if typ == "" {
			t.errorf(op.GetSpan(), "an operand read before a later call cannot be copied: this expression is unsupported here")
			continue
		}
		if t.snapped == nil {
			t.snapped = map[gnolang.Expr]string{}
		}
		if t.forcedSnap == nil {
			t.forcedSnap = map[gnolang.Expr]bool{}
		}
		if t.holdSnap == nil {
			t.holdSnap = map[gnolang.Expr]bool{}
		}
		v := t.expr(op, pre, indent)
		if !isConstArg(v) {
			tmp := t.fresh(typ)
			*pre = append(*pre, fmt.Sprintf("%svar %s: %s", indent, tmp, typ),
				fmt.Sprintf("%s%s := %s", indent, tmp, v))
			v = tmp
		}
		t.snapped[op] = v
		t.forcedSnap[op] = true
		t.holdSnap[op] = true
		if strings.HasPrefix(v, "tmp") && t.types[v] != "" {
			t.noteRefTemp(v, t.ti.at(op.GetSpan()))
		}
	}
	return giveBack
}

var (
	bareIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	ctorCall  = regexp.MustCompile(`^(\w+_v)_mk\(`)
)

// emitGuarded runs fn under the active && / || guard conditions when
// t.guarded > 0, wrapping any statements fn appends to *pre inside
// `if (guardConds) { ... }` while hoisting top-level var declarations out.
func (t *translator) emitGuarded(pre *[]string, indent string, fn func() string) string {
	if t.guarded == 0 || pre == nil || len(t.guardConds) <= t.guardDepth {
		return fn()
	}
	n := len(*pre)
	prevDepth := t.guardDepth
	t.guardDepth = len(t.guardConds)
	cond := strings.Join(t.guardConds[prevDepth:], " && ")
	v := fn()
	t.guardDepth = prevDepth
	added := append([]string(nil), (*pre)[n:]...)
	if len(added) == 0 {
		return v
	}
	*pre = (*pre)[:n]
	var decls, body []string
	for _, line := range added {
		// Only this expression's own declarations move out; a helper's
		// block-scoped declaration keeps its place inside the guard.
		if strings.HasPrefix(line, indent+"var ") {
			decls = append(decls, line)
		} else {
			body = append(body, "  "+line)
		}
	}
	*pre = append(*pre, decls...)
	*pre = append(*pre, fmt.Sprintf("%sif (%s) {", indent, cond))
	*pre = append(*pre, body...)
	*pre = append(*pre, indent+"}")
	return v
}

// hoistGuarded emits a call hoisted out of the right operand of && or || under
// that operand's guard: the VM runs it only when the left lets it. Its result
// temporary is declared outside and is unconstrained when the guard fails.
func (t *translator) hoistGuarded(call *gnolang.CallExpr, pre *[]string, indent string) string {
	return t.emitGuarded(pre, indent, func() string {
		return t.hoistCall(call, pre, indent)
	})
}

// snapValue copies v into a fresh temporary of Viper type typ, under the
// lazy guards it is read under; constants and plain locals are returned as is.
func (t *translator) snapValue(v, typ string, pre *[]string, indent string) string {
	return t.snapValueForced(v, typ, pre, indent, false)
}

func (t *translator) snapValueForced(v, typ string, pre *[]string, indent string, force bool) string {
	// A fresh temporary already holds a value read now; only a bare location
	// a later call may change needs a copy (A99).
	snapTemp := strings.HasPrefix(v, "tmp") || strings.HasPrefix(v, "held")
	if pre == nil || typ == "" || isConstArg(v) || bareIdent.MatchString(v) && (!force || snapTemp) {
		return v
	}
	// A struct read back out of the heap is its ADT, whatever the Gno operand's encoding.
	if m := ctorCall.FindStringSubmatch(v); m != nil {
		typ = m[1]
	}
	tmp := t.fresh(typ)
	*pre = append(*pre, fmt.Sprintf("%svar %s: %s", indent, tmp, typ))
	if len(t.guardConds) > 0 {
		*pre = append(*pre, fmt.Sprintf("%sif (%s) { %s := %s }", indent, strings.Join(t.guardConds, " && "), tmp, v))
	} else {
		*pre = append(*pre, fmt.Sprintf("%s%s := %s", indent, tmp, v))
	}
	return tmp
}

func (t *translator) expr(e gnolang.Expr, pre *[]string, indent string) string {
	if pre == nil || !t.hasUserCall(e) {
		return t.exprOnce(e, pre, indent)
	}
	from, errs := len(*pre), len(t.errs)
	out := t.exprOnce(e, pre, indent)
	if len(t.errs) == errs && from <= len(*pre) {
		t.refuseRunTwice(e, strings.Join((*pre)[from:], "\n"))
	}
	return out
}

func (t *translator) exprOnce(e gnolang.Expr, pre *[]string, indent string) string {
	if t.refuseFuncIface(e) {
		return "null"
	}
	// A constant float expression, `1.0 / (1 << 70)` or a local `Pi`, is one
	// value: Int operands inside it would sit beside a Flt.
	if _, lit := e.(*gnolang.BasicLitExpr); !lit && t.constantAt(e.GetSpan()) != nil &&
		t.viperOf(t.ti.at(e.GetSpan())) == "Flt" {
		return t.constantLiteral(e.GetSpan())
	}
	// Go folds a constant float comparison; fEq is not reflexive, so
	// `1.5 == 1.5` proves only as the folded bool.
	if b, ok := e.(*gnolang.BinaryExpr); ok && isFloatCompare(b.Op) && t.floatOperand(b.Left) {
		if v := t.constantAt(e.GetSpan()); v != nil && v.Kind() == constant.Bool {
			return strconv.FormatBool(constant.BoolVal(v))
		}
	}
	if d, ok := t.slotValues[e]; ok {
		delete(t.slotValues, e)
		if d.contract == "" {
			return "0"
		}
		return t.slotStore(d.what, d.contract, e, pre, indent)
	}
	if v, ok := t.snapped[e]; ok && t.writeAt != e && (t.locUse != e || t.forcedSnap[e]) {
		if !t.holdSnap[e] {
			delete(t.snapped, e)
			delete(t.forcedSnap, e)
		}
		return v
	}
	switch x := e.(type) {
	case *gnolang.NameExpr:
		if t.ti.isUniverse(x, "nil") {
			return "null"
		}
		// A named constant, declared here or imported, becomes its value:
		// Viper has no package-level constants to refer to. A local of the same
		// name elsewhere in the body changes nothing: Go says which this one is.
		if _, isConst := t.ti.objectAt(x.GetSpan()).(*types.Const); isConst || !t.locals[string(x.Name)] {
			if lit := t.constantLiteral(x.GetSpan()); lit != "" {
				return lit
			}
		}
		// Below, a name in t.locals is read as that local.
		if t.locals[string(x.Name)] && t.ti.notLocal(x.GetSpan()) {
			t.errorf(x.GetSpan(), "%s is the package's here and a variable of this function elsewhere, which is unsupported: rename the variable", t.ti.objectAt(x.GetSpan()).Name())
			return "0"
		}
		// p := &s of a struct global: p names the variable's location, so a
		// write through p carries the variable's field permissions (T107d).
		if loc, ok := t.refAlias[string(x.Name)]; ok && t.writeAt != gnolang.Expr(x) {
			return loc
		}
		if hdr, ba, ok := t.arrBox(x); ok {
			return t.arrView(hdr, ba) // a whole-array read copies the buffer
		}
		if field, ok := t.boxed[string(x.Name)]; ok {
			v := t.cellName(string(x.Name)) + "." + field
			t.readRange(x, v, true, pre, indent)
			return v
		}
		// The refusal comes first: a value read of a shared global would copy
		// it and alias the object it holds.
		if t.ti.isGlobal(x.GetSpan()) && !t.locals[string(x.Name)] &&
			t.locUse != gnolang.Expr(x) && t.sharedGlobal(x) {
			typ := types.TypeString(t.ti.at(x.GetSpan()), func(p *types.Package) string { return p.Name() })
			t.errorf(x.GetSpan(), "the package-level %s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies",
				x.Name, typ, typ)
			return t.globalValue(string(x.Name), x.GetSpan())
		}
		if loc, ok := t.heapStructLoc(x); ok {
			// A struct with a location read as a value is its fields read
			// back; x.f, &x and x.M() reach the object through selectorBase.
			if v, ok := t.derefToValue(loc, t.ti.at(x.GetSpan())); ok {
				return v
			}
			return loc
		}
		if t.ti.isGlobal(x.GetSpan()) && !t.locals[string(x.Name)] {
			v := t.globalValue(string(x.Name), x.GetSpan())
			t.readRange(x, v, true, pre, indent)
			return v
		}
		// A function used as a VALUE rather than called. One of this
		// package's escapes (reentrancy.go): a closure value here, an
		// entry where it is declared. Any other is refused.
		isFunc := !t.ti.isLocalVar(x.GetSpan()) && (t.declared[ident(string(x.Name))] ||
			t.ti.externFuncAt(x.GetSpan(), string(x.Name)) != nil)
		// `h := g`, where h only ever reaches contracted slots: each one is fitted.
		rhs, def := t.aliasDef[x]
		if rhs {
			return t.namedClosure(pre, indent)
		}
		if g := t.fnAlias[string(x.Name)]; g != "" && !t.slotUse && !def {
			return t.escape(g, x, pre, indent)
		}
		if isFunc && !t.locals[string(x.Name)] && !t.pure[ident(string(x.Name))] {
			// Ours, with its body here: it escapes, and is proved as an entry.
			if g := t.ownFuncValue(x); g != "" {
				return t.escape(g, x, pre, indent)
			}
			t.errorf(x.GetSpan(), "using %s as a value is unsupported: it is a function, "+
				"and a function is not a value here", x.Name)
			return "0"
		}
		if local, ok := t.rename[string(x.Name)]; ok {
			return local
		}
		// true and false are Viper literals, not identifiers to mangle,
		// unless shadowed by a local or package declaration.
		if t.ti.isUniverse(x, "true") || t.ti.isUniverse(x, "false") {
			return string(x.Name)
		}
		if name := string(x.Name); x.GetSpan().Pos.Line > 0 && t.writeAt != gnolang.Expr(x) &&
			!t.locals[name] && !t.locals[ident(name)] &&
			t.globals[name] == "" && !t.declared[ident(name)] &&
			t.ti != nil && t.ti.at(x.GetSpan()) == nil && t.ti.objectAt(x.GetSpan()) == nil {
			t.errorf(x.GetSpan(), "undefined identifier %s", x.Name)
			return "0"
		}
		return ident(string(x.Name))
	case *gnolang.BasicLitExpr:
		return t.literal(x)
	case *gnolang.ConstExpr:
		return x.Source.String()
	case *gnolang.SelectorExpr:
		// pkg.Name of a constant: inline the value rather than name it.
		if lit := t.constantLiteral(x.GetSpan()); lit != "" {
			return lit
		}
		if t.ti.isPackage(x.X.GetSpan()) {
			return t.importedValue(x, pre, indent)
		}
		// A method VALUE -- x.M passed rather than called -- is a function
		// value carrying a receiver. Read as a field it names a destructor
		// nothing declares, and there is no contract to stand for it.
		if m := t.ti.methodOf(x.GetSpan(), string(x.Sel)); m != nil {
			if g := t.ownMethodValue(x, m); g != "" {
				if v := t.noAddress(x.X); v != "" && t.pointerReceiver(x) && !isPointer(t.ti.at(x.X.GetSpan())) {
					t.errorf(x.GetSpan(), "unsupported: the method value .%s keeps the address of %s, a value here that has none", x.Sel, v)
					return "null"
				}
				var base string
				if hasCall(x.X) { // x.X runs now, though nothing here holds it
					base = t.expr(x.X, pre, indent)
				}
				// Taking a value-receiver method value on a pointer
				// dereferences it now, so a nil pointer panics here (V6).
				if t.nopanicOn() {
					if sig, ok := m.Type().(*types.Signature); ok && sig.Recv() != nil &&
						!isPointer(sig.Recv().Type()) && isPointer(t.ti.at(x.X.GetSpan())) {
						if base == "" {
							base = t.selectorBase(x.X, pre, indent)
						}
						t.nopanicNilGuard(x.X, base, pre, indent)
					}
				}
				t.methodValueEscaped(x)
				return t.escape(g, x, pre, indent)
			}
			t.errorf(x.GetSpan(), "passing the method value .%s is unsupported: it is a function value with no contract bound to it", x.Sel)
			return "null"
		}
		slot := t.fieldSlot(x, pre, indent)
		// A field whose address is taken holds a cell; its value is inside.
		if cell := t.cellOf(x); cell != "" {
			slot += "." + cell
		}
		t.readRange(x, slot, t.valueRead(x), pre, indent)
		return slot
	case *gnolang.StarExpr:
		base := t.expr(x.X, pre, indent)
		t.nopanicNilGuard(x.X, base, pre, indent)
		// *p of a sibling struct reads its heap fields, which do not exist
		// when a field collides with the value encoding.
		if t.refuseSiblingUse(t.ti.at(x.X.GetSpan()), x.GetSpan(), true) {
			return base
		}
		// Anything but a struct lives in a one-cell object.
		if field := t.pointeeField(x.X); field != "" {
			t.readRange(x, base+"."+field, false, pre, indent)
			return base + "." + field
		}
		// *c on a struct pointer is the struct as a value, and a value is an
		// ADT here: reading the fields out is what makes the copy a copy.
		if t.refuseShared(x.GetSpan(), t.ti.at(x.GetSpan())) {
			return base
		}
		if v, ok := t.derefToValue(base, t.ti.at(x.GetSpan())); ok {
			return v
		}
		return base
	case *gnolang.RefExpr:
		return t.emitGuarded(pre, indent, func() string {
			return t.addressOf(x, pre, indent)
		})
	case *gnolang.FuncLitExpr:
		// The literal is its own function: the caller's loops are not its own,
		// so a return inside one must not mark them (T239 A).
		savedLoops := t.loops
		t.loops = nil
		out := t.liftFuncLit(x, pre, indent)
		t.loops = savedLoops
		return out
	case *gnolang.CompositeLitExpr:
		return t.emitGuarded(pre, indent, func() string {
			t.markSlotLit(x)
			ops := make([]gnolang.Expr, 0, 2*len(x.Elts))
			for _, kv := range x.Elts {
				ops = append(ops, kv.Key, kv.Value)
			}
			defer t.snapOperands(ops, pre, indent)()
			return t.compositeLit(x, pre, indent)
		})
	case *gnolang.IndexExpr:
		if t.writeAt != gnolang.Expr(x) && t.locUse != gnolang.Expr(x) {
			defer t.snapOperands([]gnolang.Expr{x.X, x.Index}, pre, indent)()
		}
		// An element read as a value is a copy; read through, it is a location.
		if t.locUse != gnolang.Expr(x) && t.refuseShared(x.GetSpan(), t.ti.at(x.GetSpan())) {
			return "null"
		}
		v := t.index(x, pre, indent)
		// A string's bytes may come from an uninterpreted function.
		if !isStringy(t.ti.at(x.X.GetSpan())) {
			t.readRange(x, v, false, pre, indent)
		}
		// A slice's array element is a sequence the type sizes.
		if _, isSl := nonNil(t.ti.at(x.X.GetSpan())).Underlying().(*types.Slice); isSl {
			if arr, ok := nonNil(t.ti.at(x.GetSpan())).Underlying().(*types.Array); ok {
				t.rangeLine(x, fmt.Sprintf("|%s| == %d", v, arr.Len()), false, pre, indent)
			}
		}
		return v
	case *gnolang.SliceExpr:
		return t.emitGuarded(pre, indent, func() string {
			return t.reslice(x, pre, indent)
		})
	case *gnolang.BinaryExpr:
		defer t.snapOperands([]gnolang.Expr{x.Left, x.Right}, pre, indent)()
		left := t.expr(x.Left, pre, indent)
		lazy := x.Op == gnolang.LAND || x.Op == gnolang.LOR
		if lazy {
			t.guarded++
			cond := left
			if x.Op == gnolang.LOR {
				cond = "!(" + left + ")"
			}
			t.guardConds = append(t.guardConds, cond)
		}
		right := t.expr(x.Right, pre, indent)
		if lazy {
			t.guarded--
			t.guardConds = t.guardConds[:len(t.guardConds)-1]
		}
		if x.Op == gnolang.EQL || x.Op == gnolang.NEQ {
			left, right = t.heldValue(x.Left, left), t.heldValue(x.Right, right)
			// Comparing an interface panics when the dynamic type is not
			// comparable; T287c refuses the row (F4 row 19).
			lt, rt := t.ti.at(x.Left.GetSpan()), t.ti.at(x.Right.GetSpan())
			// A Go nil slice (`var s []T`, zero struct slice field, `[]T(nil)`)
			// carries a zero header Ref for len/cap/append yet compares == nil.
			if isSliceType(lt) && isUntypedNil(rt) {
				t.nilSliceHelper()
				if x.Op == gnolang.NEQ {
					return fmt.Sprintf("!isNilSlice(%s)", left)
				}
				return fmt.Sprintf("isNilSlice(%s)", left)
			}
			if isUntypedNil(lt) && isSliceType(rt) {
				t.nilSliceHelper()
				if x.Op == gnolang.NEQ {
					return fmt.Sprintf("!isNilSlice(%s)", right)
				}
				return fmt.Sprintf("isNilSlice(%s)", right)
			}
			if t.nopanicOn() && (hasIface(lt) || hasIface(rt)) && !t.nilIfaceCompare(x) {
				t.nopanicRefuse(x.GetSpan(), "interface comparison")
			}
			left, right = t.boxCompared(x.Left, x.Right, left, right)
			if eq, handled := t.ifaceEq(lt, rt, left, right, x.GetSpan()); handled {
				if x.Op == gnolang.NEQ {
					return "!(" + eq + ")"
				}
				return eq
			}
			// A float is not reflexive on the VM while Viper equality is,
			// so float equality is fEq, and a struct or array holding a
			// float compares its float parts through it (C7-1); a blank
			// field is skipped, as the VM does (C7-3). An interface operand
			// went through ifaceEq above, or keeps == as a Ref.
			if (t.eqValue(lt) || t.eqValue(rt)) && lt != nil && rt != nil &&
				!types.IsInterface(lt) && !types.IsInterface(rt) {
				typ := lt
				if !t.eqValue(typ) {
					typ = rt
				}
				if eq, ok := t.floatEq(typ, left, right, x.GetSpan()); ok {
					if x.Op == gnolang.NEQ {
						return "!(" + eq + ")"
					}
					return eq
				}
				// Refused in every mode: Viper's == is reflexive and the
				// VM's float == is not, so the fall-through would lie
				// about any shape fEq cannot encode (A156).
				t.errorf(x.GetSpan(), "equality on a type holding a float or a blank field is unsupported: fEq cannot encode this shape")
				return "false"
			}
		}
		if t.viperTypeAt(x.Left) == "Seq[Int]" || t.viperTypeAt(x.Right) == "Seq[Int]" {
			if x.Op == gnolang.ADD {
				return fmt.Sprintf("(%s ++ %s)", left, right) // string concatenation
			}
			if s, ok := strComparison(x.Op, left, right); ok {
				return s
			}
		}
		// A float has no arithmetic here, only uninterpreted functions, so
		// an operator on one goes to the domain rather than to Viper's.
		if t.viperTypeAt(x.Left) == "Flt" || t.viperTypeAt(x.Right) == "Flt" {
			switch x.Op {
			case gnolang.EQL:
				return fmt.Sprintf("fEq(%s, %s)", left, right)
			case gnolang.NEQ:
				return fmt.Sprintf("!fEq(%s, %s)", left, right)
			case gnolang.GTR:
				return fmt.Sprintf("fLt(%s, %s)", right, left)
			case gnolang.GEQ:
				return fmt.Sprintf("fLe(%s, %s)", right, left)
			}
			if fn := floatOp(x.Op); fn != "" {
				v := fmt.Sprintf("%s(%s, %s)", fn, left, right)
				if float32Arith(x.Op) && isFloat32Type(t.ti.at(x.GetSpan())) {
					return "fRound32(" + v + ")"
				}
				return v
			}
			t.errorf(x.GetSpan(), "operator %s on a float is unsupported", x.Op)
			return "fZero()"
		}
		// A constant keeps its exact value; go/types has checked it fits.
		if v := t.constantAt(x.GetSpan()); v != nil && v.Kind() == constant.Int {
			return v.ExactString()
		}
		// Division and remainder disagree with Viper's operators on a
		// negative dividend, so they go through the prelude's corrections.
		if fn := divFunc(x.Op); fn != "" {
			// A nopanic body in proof mode: the division row is an assert,
			// and it replaces the -safety one rather than joining it (F11).
			if t.nopanicOn() {
				if t.pure[t.inMethod] {
					t.errorf(x.GetSpan(), "nopanic: division in pure function %s is unsupported", t.nopanicWho())
				} else {
					t.nopanicAssert(right+" != 0", "division", pre, indent)
					if t.safety && t.npc != "" {
						// C bounds the nopanic row only, never -safety's (F11).
						*pre = append(*pre, fmt.Sprintf("%sassert %s != 0 // safety: division", indent, right))
					}
				}
			} else if t.safety {
				// In safety mode the divisor has to be shown non-zero. This is
				// one of the few checks that needs nothing from the caller:
				// the divisor is an expression the function already has.
				*pre = append(*pre, fmt.Sprintf("%sassert %s != 0 // safety: division", indent, right))
			}
			return t.intResult(x, x.Op, left, right, fmt.Sprintf("%s(%s, %s)", fn, left, right), pre, indent)
		}
		// Bit operations have no Viper operator: they go through the
		// uninterpreted functions in the Bits domain.
		if fn := bitwiseFunc(x.Op); fn != "" {
			// A negative shift amount panics on the VM; the row is refused
			// until its assert lands (row 18b).
			if t.nopanicOn() && (x.Op == gnolang.SHL || x.Op == gnolang.SHR) {
				t.nopanicRefuse(x.GetSpan(), "shift")
			}
			return t.intResult(x, x.Op, left, right, fmt.Sprintf("%s(%s, %s)", fn, left, right), pre, indent)
		}
		op := binaryOp(x.Op)
		if op == "" {
			t.errorf(x.GetSpan(), "operator %s is unsupported", x.Op)
			return "0"
		}
		return t.intResult(x, x.Op, left, right, fmt.Sprintf("(%s %s %s)", left, op, right), pre, indent)
	case *gnolang.UnaryExpr:
		// ^x is a bit operation, not arithmetic negation.
		// On a sized integer it is exact: 2^n-1-x unsigned, -x-1 signed.
		if x.Op == gnolang.XOR {
			if v := t.constantAt(x.GetSpan()); v != nil && v.Kind() == constant.Int {
				return v.ExactString()
			}
			operand := t.expr(x.X, pre, indent)
			w := intWidth(t.ti.at(x.GetSpan()))
			switch {
			case w == "":
				t.errorf(x.GetSpan(), "the width of this ^ is not known, so which bits it flips is not either")
				return fmt.Sprintf("bNot(%s)", operand)
			case w[0] == 'U':
				_, hi := widthBounds(w)
				return fmt.Sprintf("(%s - %s)", hi, operand)
			}
			return fmt.Sprintf("(-(%s) - 1)", operand)
		}
		if x.Op == gnolang.ADD {
			return t.expr(x.X, pre, indent) // +x is x
		}
		op := unaryOp(x.Op)
		if op == "" {
			t.errorf(x.GetSpan(), "unary operator %s is unsupported", x.Op)
			return "0"
		}
		// A float is an uninterpreted domain, so Viper's own `-` does not
		// apply to it: `-math.Pi` read as a Perm and cost p/samcrew/piechart
		// the whole file. The domain has fNeg.
		if x.Op == gnolang.SUB && t.viperTypeAt(x.X) == "Flt" {
			return fmt.Sprintf("fNeg(%s)", t.expr(x.X, pre, indent))
		}
		if v := t.constantAt(x.GetSpan()); v != nil && v.Kind() == constant.Int {
			return v.ExactString()
		}
		operand := t.expr(x.X, pre, indent)
		return t.intResult(x, x.Op, operand, "", fmt.Sprintf("(%s%s)", op, operand), pre, indent)
	case *gnolang.TypeAssertExpr:
		value, test := t.typeAssert(x, pre, indent)
		if t.nopanicOn() && t.pure[t.inMethod] {
			t.errorf(x.GetSpan(), "nopanic: type assertion in pure function %s is unsupported", t.nopanicWho())
			return value
		}
		if len(t.guardConds) > 0 {
			test = "(" + strings.Join(t.guardConds, " && ") + ") ==> " + test
		}
		*pre = append(*pre, fmt.Sprintf("%sassert %s", indent, test))
		return value

	case *gnolang.CallExpr:
		// A float conversion to a narrow integer is refused: the VM wraps and
		// this model does not (A133). A float32 rounds through fRound32 (C7-2).
		if len(x.Args) == 1 && t.ti.denotesType(x.Func.GetSpan()) {
			toType, fromType := t.ti.at(x.GetSpan()), t.ti.at(x.Args[0].GetSpan())
			// fToInt does not wrap to a target narrower than 64 bits, so a
			// float conversion to any other integer is refused in every mode
			// (A133/A142); float32 counts as float here. A constant is folded
			// exactly, so it cannot wrap (A148).
			if w := intWidth(toType); w != "" && w != "I64" && t.constantAt(x.GetSpan()) == nil &&
				(kindOf(fromType) == types.Float64 || isFloat32Type(fromType)) {
				what := "float conversion to " + types.TypeString(toType, func(p *types.Package) string { return p.Name() })
				if who := t.nopanicWho(); who != "" {
					what += " in " + who
				}
				if t.nopanicOn() {
					t.errorf(x.GetSpan(), "nopanic: %s is unsupported: the result does not wrap to the target width", what)
				} else {
					t.errorf(x.GetSpan(), "%s is unsupported: the result does not wrap to the target width", what)
				}
			}
		}
		// A function or local that shadows a builtin name is that function,
		// not the builtin: only a go/types universe object is the builtin (H1).
		if name, ok := x.Func.(*gnolang.NameExpr); ok && t.ti.isBuiltin(name.GetSpan()) {
			switch string(name.Name) {
			case "len", "cap":
				if _, ba, ok := t.arrBox(x.Args[0]); ok {
					return strconv.FormatInt(ba.n, 10)
				}
			}
			switch string(name.Name) {
			case "len":
				arg := t.expr(x.Args[0], pre, indent)
				if t.isArrayExpr(x.Args[0]) {
					return fmt.Sprintf("|%s|", arg)
				}
				_, local := x.Args[0].(*gnolang.NameExpr)
				v := fmt.Sprintf("%s.slice_len", arg)
				if t.viperTypeAt(x.Args[0]) == "Seq[Int]" {
					v = fmt.Sprintf("|%s|", arg)
				} else if mt := t.ti.at(x.Args[0].GetSpan()); isMapType(mt) {
					v, local = fmt.Sprintf("|%s.%s|", arg, t.mapField(mt)), false
				} else {
					local = false
				}
				t.lenRange(v, local, pre, indent)
				return v
			case "make":
				return t.emitGuarded(pre, indent, func() string {
					return t.makeSlice(x, pre, indent)
				})
			case "append":
				return t.emitGuarded(pre, indent, func() string {
					return t.appendSlice(x, pre, indent)
				})
			case "cap":
				if t.isArrayExpr(x.Args[0]) {
					return fmt.Sprintf("|%s|", t.expr(x.Args[0], pre, indent))
				}
				return fmt.Sprintf("%s.slice_cap", t.expr(x.Args[0], pre, indent))
			case "copy":
				return t.emitGuarded(pre, indent, func() string {
					return t.copySlice(x, pre, indent)
				})
			case "delete":
				return t.emitGuarded(pre, indent, func() string {
					return t.deleteMap(x, pre, indent)
				})
			case "new":
				return t.emitGuarded(pre, indent, func() string {
					return t.newObject(x, pre, indent)
				})
			case "min", "max":
				return t.emitGuarded(pre, indent, func() string {
					return t.minMax(x, string(name.Name) == "min", pre, indent)
				})
			}
		}
		// A conversion BETWEEN integer types is the identity in Viper,
		// which has one unbounded Int. From anything else it is not:
		// int(f) on a float was the identity here, which claimed that a
		// float equals its integer part.
		if name, ok := x.Func.(*gnolang.NameExpr); ok && len(x.Args) == 1 && isIntType(string(name.Name)) &&
			(name.GetSpan().Pos.Line == 0 || t.ti.denotesType(name.GetSpan())) {
			if from := nonNil(t.ti.at(x.Args[0].GetSpan())); from == nil || isIntegral(from) {
				return t.convertInt(x, x.Args[0], pre, indent)
			}
		}
		return t.hoistGuarded(x, pre, indent)
	default:
		t.errorf(e.GetSpan(), "unsupported expression %T", e)
		return "/* unsupported */ 0"
	}
}

// fieldSlot names the Viper location a selector reads, before any cell is
// opened: for an ordinary field that is the value, for an addressed one the
// reference to its cell. &x.f wants this; reading x.f opens it.
// ownerOfType names the struct whose fields a value of this type has, given
// what the value IS here: an ADT's fields are destructors keyed by the
// qualified name, a heap object's are fields keyed by the bare one.
func (t *translator) ownerOfType(typ types.Type, enc string) string {
	if enc != "Ref" && isStructValue(typ) {
		return strings.TrimSuffix(t.adtFor(typ), "_v")
	}
	if structNameOfGo(typ) == "" {
		return ""
	}
	return t.typeNameOf(typ)
}

func (t *translator) fieldSlot(x *gnolang.SelectorExpr, pre *[]string, indent string) string {
	// A promoted field belongs to the embedded struct that declares it, so
	// the read walks down to that struct first.
	if path := t.ti.embedPath(x.GetSpan(), string(x.Sel)); len(path) > 0 {
		base := t.selectorBase(x.X, pre, indent)
		t.ownNilGuard(x.X, base, pre, indent)
		t.nopanicNilGuard(x.X, base, pre, indent)
		typ, enc := t.ti.at(x.X.GetSpan()), t.encodedType(x.X)
		base, typ, enc, ok := t.projectEmbedded(base, typ, enc, path)
		owner := ""
		if ok {
			owner = t.ownerOfType(typ, enc)
		}
		if owner == "" {
			t.errorf(x.GetSpan(), "the field .%s is promoted through an embedded field this cannot read out of the value it sits in", x.Sel)
			return base
		}
		if enc != "Ref" && isStructValue(typ) {
			return fmt.Sprintf("%s.%s", base, destructor(owner, string(x.Sel)))
		}
		t.heapFieldsFor(owner, typ, x.GetSpan())
		return fmt.Sprintf("%s.%s_%s", base, owner, x.Sel)
	}
	t.locUse = x.X
	base := t.selectorBase(x.X, pre, indent)
	t.locUse = nil
	t.ownNilGuard(x.X, base, pre, indent)
	t.nopanicNilGuard(x.X, base, pre, indent)
	// Decide the sibling collision before any emitter runs, so the refusal
	// is the collision text at this use rather than a missing field later.
	if t.refuseSiblingUse(t.ti.at(x.X.GetSpan()), x.GetSpan(), false) {
		return base
	}
	owner := t.ownerOf(x)
	if t.refusedStructs[owner] || t.siblingValueFieldRefused(owner) {
		t.errorf(x.GetSpan(), "the field .%s belongs to %s, a struct this file could not translate", x.Sel, owner)
		return base
	}
	if t.heapStruct(x.X) {
		t.heapFieldsFor(owner, t.ti.at(x.X.GetSpan()), x.GetSpan())
		slot := fmt.Sprintf("%s.%s_%s", base, owner, x.Sel)
		t.noteGlobalPathField(x, slot)
		return slot
	}
	// o.a.n where o.a is a struct field held as a heap object: a.n is
	// a location in it, not a destructor on a value.
	if inner, ok := x.X.(*gnolang.SelectorExpr); ok && t.refStructOf(inner) != "" {
		t.heapFieldsFor(owner, t.ti.at(x.X.GetSpan()), x.GetSpan())
		slot := fmt.Sprintf("%s.%s_%s", base, owner, x.Sel)
		t.noteGlobalPathField(x, slot)
		return slot
	}
	if isStructValue(t.ti.at(x.X.GetSpan())) {
		return fmt.Sprintf("%s.%s", base, destructor(owner, string(x.Sel)))
	}
	slot := fmt.Sprintf("%s.%s_%s", base, owner, x.Sel)
	t.noteGlobalPathField(x, slot)
	return slot
}

// ownNilGuard ends the path where an exported entry's own *T is nil before
// a field access through it: the VM panics there and the transaction reverts.
// Under a lazy && or || the guard decides, so nothing is emitted.
func (t *translator) ownNilGuard(x gnolang.Expr, base string, pre *[]string, indent string) {
	n, ok := x.(*gnolang.NameExpr)
	if !ok || pre == nil || t.pure[t.inMethod] || (t.guarded > 0 && !t.nopanicOn()) {
		return
	}
	if _, ptr := t.ti.at(n.GetSpan()).(*types.Pointer); !ptr {
		return
	}
	for _, h := range t.heldParams(t.tinv.fdOf[t.inMethod]) {
		if h.gno != string(n.Name) {
			continue
		}
		// A nopanic claim includes the nil receiver: the assume would prove
		// the row-6 assert for free (U1).
		if t.nopanicOn() {
			t.nopanicAssert(base+" != null", "nil", pre, indent)
			if t.npc != "" {
				// Outside C the VM still panics here; cut only where the read runs (C2).
				cut := base + " == null"
				if len(t.guardConds) > 0 {
					cut = "(" + strings.Join(t.guardConds, " && ") + ") && " + cut
				}
				if line := fmt.Sprintf("%sif (%s) { assume false }", indent, cut); !slices.Contains(*pre, line) {
					*pre = append(*pre, line)
				}
			}
			continue
		}
		line := fmt.Sprintf("%sif (%s == null) { assume false }", indent, base)
		if !slices.Contains(*pre, line) {
			t.ranges[line] = true
			*pre = append(*pre, line)
		}
	}
}

// selectorBase translates what a selector or method call reaches through: a
// heap-moved struct is reached as its object, every other operand as itself.
func (t *translator) selectorBase(x gnolang.Expr, pre *[]string, indent string) string {
	if loc, ok := t.heapStructLoc(x); ok {
		return loc
	}
	return t.expr(x, pre, indent)
}

// heapStruct reports whether x names a struct value that lives in a heap
// object: a local moved there, or a package-level variable (stored as a Ref).
func (t *translator) heapStruct(x gnolang.Expr) bool {
	n, ok := x.(*gnolang.NameExpr)
	if !ok {
		return false
	}
	if _, boxed := t.boxedStruct[string(n.Name)]; boxed {
		return true
	}
	if !t.ti.isGlobal(n.GetSpan()) || t.locals[string(n.Name)] || strings.HasSuffix(t.globals[string(n.Name)], "_v") {
		return false
	}
	typ := t.ti.at(n.GetSpan())
	return isStructValue(typ) && strings.HasSuffix(t.adtFor(typ), "_v")
}

// heapStructLoc names the object a heapStruct lives in.
func (t *translator) heapStructLoc(x gnolang.Expr) (string, bool) {
	if !t.heapStruct(x) {
		return "", false
	}
	n := x.(*gnolang.NameExpr)
	if _, boxed := t.boxedStruct[string(n.Name)]; boxed {
		if loc, ok := t.boxCell[string(n.Name)]; ok {
			return loc, true // a captured box lives in the closure's environment
		}
		return t.cellName(string(n.Name)), true
	}
	return t.globalValue(string(n.Name), n.GetSpan()), true
}

// cellOf names the cell field a selector's value sits in, or "" when the
// field holds its value directly.
func (t *translator) cellOf(sel *gnolang.SelectorExpr) string {
	base := t.ti.at(sel.X.GetSpan())
	owner := structNameOfGo(base)
	// go/types still calls a boxed local a value; in this encoding it is an
	// object, and its fields are locations like any other object's.
	if owner == "" || (isStructValue(base) && !t.boxedBase(sel)) {
		return ""
	}
	return t.cellField[owner+"_"+string(sel.Sel)]
}

// boxedBase reports whether the selector reads from a struct held in a heap
// object: a local whose address was taken, or a package-level variable.
func (t *translator) boxedBase(sel *gnolang.SelectorExpr) bool {
	// o.a.f where o.a is a struct field held as a heap object is in one too.
	if inner, ok := sel.X.(*gnolang.SelectorExpr); ok && t.refStructOf(inner) != "" {
		return true
	}
	return t.heapStruct(sel.X)
}

// addressedLocals names the variables whose address this function takes.
// They have to live in a heap cell from the start: Viper has no pointer to a
// local, and nothing may observe the value changing identity halfway.
// byLit marks the ones only a literal's write puts there.
func (t *translator) addressedLocals(fd *gnolang.FuncDecl) (raw map[string]*gnolang.NameExpr, byLit map[string]bool) {
	// First, so every pass below sees a literal's own names apart.
	t.renameLitShadows(fd)
	t.cellShare, t.shared = litsCapturing(fd.Body), nil
	raw = map[string]*gnolang.NameExpr{}
	written := map[string]*gnolang.NameExpr{}
	// Also box any outer variable read by a non-inlined function literal when
	// the enclosing function mutates that variable at or after the literal's
	// creation (or inside a loop / function with goto): Go closures capture by
	// reference, so the closure must observe the later write via a shared cell.
	earliestLit := map[string]int{}
	litUse := map[string]*gnolang.NameExpr{}
	hasGoto := false
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		if br, ok := n.(*gnolang.BranchStmt); ok && br.Op == gnolang.GOTO {
			hasGoto = true
		}
		if lit, ok := n.(*gnolang.FuncLitExpr); ok {
			// Skip immediately-invoked `defer func() { ... }()`, which is
			// inlined directly in the enclosing method rather than lifted.
			inlinedDefer := false
			if len(ns) >= 2 {
				if _, isCall := ns[len(ns)-1].(*gnolang.CallExpr); isCall {
					if _, isDef := ns[len(ns)-2].(*gnolang.DeferStmt); isDef {
						inlinedDefer = true
					}
				}
			}
			if !inlinedDefer {
				inLoop := false
				for _, anc := range ns {
					switch anc.(type) {
					case *gnolang.ForStmt, *gnolang.RangeStmt:
						inLoop = true
					}
				}
				litLine := lit.GetSpan().Pos.Line
				if inLoop {
					litLine = 0
				}
				litLocal := map[string]bool{}
				for _, f := range append(append(gnolang.FieldTypeExprs{}, lit.Type.Params...), lit.Type.Results...) {
					if f.Name != "" && f.Name != "_" {
						litLocal[string(f.Name)] = true
					}
				}
				gnolang.Transcribe(lit, func(_ []gnolang.Node, ft gnolang.TransField, _ int,
					cn gnolang.Node, st gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if st != gnolang.TRANS_ENTER {
						return cn, gnolang.TRANS_CONTINUE
					}
					switch cx := cn.(type) {
					case *gnolang.AssignStmt:
						if cx.Op == gnolang.DEFINE {
							for _, l := range cx.Lhs {
								if ne, ok := l.(*gnolang.NameExpr); ok {
									litLocal[string(ne.Name)] = true
								}
							}
						}
					case *gnolang.DeclStmt:
						for _, d := range cx.Body {
							if vd, ok := d.(*gnolang.ValueDecl); ok {
								for i := range vd.NameExprs {
									litLocal[string(vd.NameExprs[i].Name)] = true
								}
							}
						}
					case *gnolang.NameExpr:
						name := string(cx.Name)
						if name == "" || name == "_" || litLocal[name] || t.ti.fieldKey(cx, ft) {
							return cn, gnolang.TRANS_CONTINUE
						}
						if t.ti != nil && (t.ti.isGlobal(cx.GetSpan()) || t.ti.isPackage(cx.GetSpan()) || t.ti.isBuiltin(cx.GetSpan()) || t.ti.denotesType(cx.GetSpan())) {
							return cn, gnolang.TRANS_CONTINUE
						}
						if prev, seen := earliestLit[name]; !seen || litLine < prev {
							earliestLit[name] = litLine
							litUse[name] = cx
						}
					}
					return cn, gnolang.TRANS_CONTINUE
				})
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	if len(earliestLit) > 0 {
		rootName := func(e gnolang.Expr) string {
			for e != nil {
				switch x := e.(type) {
				case *gnolang.NameExpr:
					return string(x.Name)
				case *gnolang.SelectorExpr:
					if isStructValue(t.ti.at(x.X.GetSpan())) {
						e = x.X
						continue
					}
					return ""
				case *gnolang.IndexExpr:
					if isArrayType(t.ti.at(x.X.GetSpan())) {
						e = x.X
						continue
					}
					return ""
				default:
					return ""
				}
			}
			return ""
		}
		noteOuterWrite := func(name string, line int) {
			if name == "" || name == "_" {
				return
			}
			litLine, captured := earliestLit[name]
			if captured && (hasGoto || line >= litLine) {
				keepLocals{t: t, into: written}.set(name, litUse[name])
			}
		}
		gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			if _, isLit := n.(*gnolang.FuncLitExpr); isLit {
				return n, gnolang.TRANS_SKIP
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				for _, l := range x.Lhs {
					if x.Op != gnolang.DEFINE || t.ti == nil || t.ti.redefines(l.GetSpan()) {
						noteOuterWrite(rootName(l), x.GetSpan().Pos.Line)
					}
				}
			case *gnolang.IncDecStmt:
				noteOuterWrite(rootName(x.X), x.GetSpan().Pos.Line)
			case *gnolang.RangeStmt:
				if x.Op == gnolang.ASSIGN {
					noteOuterWrite(rootName(x.Key), x.GetSpan().Pos.Line)
					noteOuterWrite(rootName(x.Value), x.GetSpan().Pos.Line)
				}
			case *gnolang.ReturnStmt:
				if len(x.Results) > 0 {
					for _, rf := range fd.Type.Results {
						noteOuterWrite(string(rf.Name), x.GetSpan().Pos.Line)
					}
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	// A package-level variable already has a location -- its field on
	// the package's state object -- so nothing here may box one. Three
	// branches reached this map and only one checked, which cost two
	// files a cell nothing declares.
	found := keepLocals{t: t, into: raw}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		// A variable a nested literal assigns is shared with it, so it
		// needs a location for its whole life -- the same reason &x does.
		if lit, ok := n.(*gnolang.FuncLitExpr); ok {
			for name, at := range t.assignedByLit(lit) {
				// A package-level variable already has a location --
				// its field on the package's state object -- so the
				// closure writes through that. Boxing it produced a
				// cell nothing declares, which costs the whole file.
				keepLocals{t: t, into: written}.set(name, at)
			}
		}
		if ref, ok := n.(*gnolang.RefExpr); ok {
			if name, ok := ref.X.(*gnolang.NameExpr); ok {
				// Not a package-level variable: that is a function here,
				// with no location to put a cell beside. Marking one
				// boxed produced a cell nothing declares -- 54 of those
				// in p/nt/markdown/sanitize. &g falls through to the
				// refusal instead.
				if !t.ti.isGlobal(name.GetSpan()) {
					found.set(string(name.Name), name)
				}
			}
			// &v.f on a struct value: the field is a location, so the
			// struct holding it has to be one too.
			if sel, ok := ref.X.(*gnolang.SelectorExpr); ok {
				if name, ok := sel.X.(*gnolang.NameExpr); ok && isStructValue(t.ti.at(sel.X.GetSpan())) {
					found.set(string(name.Name), name)
				}
			}
		}
		// x.M() where M has a pointer receiver and x is a value: Go takes the
		// address of x, so x has to be addressable here too.
		if sel, ok := n.(*gnolang.SelectorExpr); ok {
			if name, ok := sel.X.(*gnolang.NameExpr); ok && t.pointerReceiver(sel) {
				if _, isPtr := nonNil(t.ti.at(sel.X.GetSpan())).(*types.Pointer); !isPtr {
					found.set(string(name.Name), name)
				}
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	byLit = map[string]bool{}
	for name, at := range written {
		if _, addressed := raw[name]; !addressed {
			raw[name], byLit[name] = at, true
		}
	}
	return raw, byLit
}

// litsCapturing counts, per name, the literals written directly in body
// that mention it without declaring it: each holds a share of its cell.
func litsCapturing(body []gnolang.Stmt) map[string]int {
	out := map[string]int{}
	for _, st := range body {
		gnolang.Transcribe(st, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			lit, ok := n.(*gnolang.FuncLitExpr)
			if !ok || stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			own := declaredIn(lit)
			seen := map[string]bool{}
			gnolang.Transcribe(lit, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
				n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if ne, ok := n.(*gnolang.NameExpr); ok && stage == gnolang.TRANS_ENTER {
					if nm := string(ne.Name); !own[nm] && !seen[nm] {
						seen[nm] = true
						out[nm]++
					}
				}
				return n, gnolang.TRANS_CONTINUE
			})
			return n, gnolang.TRANS_SKIP
		})
	}
	return out
}

// keepLocals is a map that silently drops package-level variables, so
// every branch of addressedLocals gets the check whether it remembers
// to make it.
type keepLocals struct {
	t    *translator
	into map[string]*gnolang.NameExpr
}

func (k keepLocals) set(name string, at *gnolang.NameExpr) {
	if k.t.ti.isGlobal(at.GetSpan()) {
		return
	}
	k.into[name] = at
}

// assignedByLit names the enclosing scope's variables a literal writes to.
// They are found before the body is translated, because the decision to
// give one a cell cannot be taken halfway through its life.
func (t *translator) assignedByLit(lit *gnolang.FuncLitExpr) map[string]*gnolang.NameExpr {
	own := map[string]bool{}
	for _, p := range lit.Type.Params {
		own[string(p.Name)] = true
	}
	for _, r := range lit.Type.Results {
		own[string(r.Name)] = true
	}
	out := map[string]*gnolang.NameExpr{}
	// An assignment's left-hand name may carry no type of its own, so the
	// occurrence kept is one go/types can answer about -- whichever it is.
	typed := map[string]*gnolang.NameExpr{}
	gnolang.Transcribe(lit, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		if name, isName := n.(*gnolang.NameExpr); isName {
			if typed[string(name.Name)] == nil && t.ti.at(name.GetSpan()) != nil {
				typed[string(name.Name)] = name
			}
		}
		if as, ok := n.(*gnolang.AssignStmt); ok && as.Op == gnolang.DEFINE {
			for _, l := range as.Lhs {
				if name, isName := l.(*gnolang.NameExpr); isName {
					own[string(name.Name)] = true
				}
			}
		}
		// The same shapes litCaptures sees, or a written capture has no cell.
		for _, l := range writeTargets(n) {
			if root := t.capturedWrite(l); root != nil && !own[string(root.Name)] {
				out[string(root.Name)] = root
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	for nm := range out {
		if at := typed[nm]; at != nil {
			out[nm] = at
		}
	}
	return out
}

// pointerReceiver reports whether the method selected here takes its receiver
// by pointer.
func (t *translator) pointerReceiver(sel *gnolang.SelectorExpr) bool {
	m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	if m == nil {
		return false
	}
	sig, ok := m.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	_, isPtr := sig.Recv().Type().(*types.Pointer)
	return isPtr
}

// operandKind names what & is applied to, so the corpus report can rank the
// forms of address-of separately: they need different encodings.
func operandKind(e gnolang.Expr) string {
	switch e.(type) {
	case *gnolang.NameExpr:
		return "a variable (&x)"
	case *gnolang.SelectorExpr:
		return "a field (&x.f)"
	case *gnolang.IndexExpr:
		return "an element (&x[i])"
	}
	return fmt.Sprintf("%T", e)
}

// addressOf handles &T{...} with a fresh heap object, and &x / &x.f by
// naming the cell the operand already lives in -- which is why a variable or
// field whose address is taken is given one from the start.
// encodedType is the Viper type the emitted expression really has, which is
// not always its Go type's own encoding: a struct field holding another
// struct holds a reference to it, so its address is itself.
func (t *translator) encodedType(x gnolang.Expr) string {
	if t.heapStruct(x) {
		return "Ref" // the object IS the struct
	}
	sel, isSel := x.(*gnolang.SelectorExpr)
	if !isSel {
		return t.viperTypeAt(x)
	}
	// Resolved the way fieldSlot resolves it, but without its error: this
	// only asks a question, and a selector it cannot name is answered by
	// the Go type instead.
	base, enc := t.ti.at(sel.X.GetSpan()), t.encodedType(sel.X)
	if path := t.ti.embedPath(sel.GetSpan(), string(sel.Sel)); len(path) > 0 {
		_, ptyp, penc, ok := t.projectEmbedded("", base, enc, path)
		if !ok {
			return t.viperTypeAt(x)
		}
		base, enc = ptyp, penc
	}
	owner := t.ownerOfType(base, enc)
	if owner == "" {
		return t.viperTypeAt(x)
	}
	// Declared before asked about: an imported struct has no heap fields
	// until something names them, and a missing entry would read as "not a
	// reference" and refuse a call that is fine.
	t.heapFieldsFor(owner, base, noSpan)
	for _, f := range t.fields[owner] {
		if f.name == string(sel.Sel) {
			return f.viper
		}
	}
	if v, ok := t.types[owner+"_"+string(sel.Sel)]; ok {
		return v
	}
	return t.viperTypeAt(x)
}

// locationOf is the Viper location an expression denotes, for the places
// Go takes an address: &x, and a pointer-receiver method called on a
// value. It reports false where the expression has no location here, so
// the caller refuses instead of passing a copy where a pointer is wanted.
func (t *translator) locationOf(x gnolang.Expr, pre *[]string, indent string) (string, bool) {
	switch x := x.(type) {
	case *gnolang.NameExpr:
		if _, boxed := t.boxed[string(x.Name)]; boxed {
			return t.cellName(string(x.Name)), true
		}
		if loc, ok := t.heapStructLoc(x); ok {
			return loc, true
		}
		if cell, ok := t.globalCell[string(x.Name)]; ok && cell != "" &&
			t.ti.isGlobal(x.GetSpan()) && !t.locals[string(x.Name)] {
			t.touchGlobal(string(x.Name), true)
			return globalLoc(string(x.Name)), true
		}
		if t.sharedGlobal(x) {
			t.locUse = x
			defer func() { t.locUse = nil }()
			return t.expr(x, pre, indent), true
		}
	case *gnolang.SelectorExpr:
		// &x.f: the slot holds the cell, so the slot is the pointer. A
		// struct field held as a heap object is already one.
		if t.cellOf(x) != "" || t.refStructOf(x) != "" {
			if isStructValue(t.ti.at(x.X.GetSpan())) && !t.boxedBase(x) {
				return "", false
			}
			return t.fieldSlot(x, pre, indent), true
		}
	}
	return "", false
}

// noLocationWhy names the refused &x kinds that have a reason of their own.
func (t *translator) noLocationWhy(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		switch {
		case t.ti.isGlobal(x.GetSpan()) && isArrayType(t.ti.at(x.GetSpan())):
			return fmt.Sprintf("taking the address of the package-level array %s is unsupported: there is no encoding for a pointer to an array", x.Name)
		case t.lifting > 0 && strings.HasPrefix(t.rename[string(x.Name)], envParam+"."):
			return fmt.Sprintf("taking the address of the captured %s inside a function literal is unsupported: the literal holds its value, not its location", x.Name)
		case t.lifting > 0:
			return fmt.Sprintf("taking the address of %s, a local of a function literal, is unsupported: a literal boxes only what a literal nested in it writes", x.Name)
		}
	case *gnolang.IndexExpr:
		if n, ok := x.X.(*gnolang.NameExpr); ok {
			if _, _, boxed := t.arrBox(n); boxed {
				return fmt.Sprintf("taking the address of an element of the sliced array %s is unsupported: a buffer element has no pointer encoding", n.Name)
			}
		}
		if _, ok := x.X.(*gnolang.StarExpr); ok {
			return "taking the address of an element of a slice reached through a pointer, &(*s)[i], is unsupported: an element has no location of its own here"
		}
	}
	return ""
}

// foreignStructBase reports whether e has a struct type declared in another
// package, whose field cells this file may not reference (T241 lesser).
func (t *translator) foreignStructBase(e gnolang.Expr) bool {
	typ := t.ti.at(e.GetSpan())
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	if typ == nil {
		return false
	}
	if _, ok := typ.Underlying().(*types.Struct); !ok {
		return false
	}
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || t.ti.pkg == nil {
		return false
	}
	return named.Obj().Pkg() != t.ti.pkg
}

func (t *translator) addressOf(x *gnolang.RefExpr, pre *[]string, indent string) string {
	if t.refuseChainCoinsMutation(x.X) || t.refuseCallbackAssign(x.X) {
		return "null"
	}
	if c, what, ok := t.fnPlace(x.X); ok && c != "" {
		t.errorf(x.GetSpan(), "taking the address of %s is unsupported: it is a slot, and a store through the pointer would owe no fit", what)
		return "null"
	}
	// A foreign struct's field cell is declared by that package's type; taking
	// its address here writes an Int where a Ref is expected (T241 lesser).
	if sel, isSel := x.X.(*gnolang.SelectorExpr); isSel && t.foreignStructBase(sel.X) {
		t.errorf(x.GetSpan(), "taking the address of a field of a foreign struct is unsupported")
		return "null"
	}
	if n, ok := x.X.(*gnolang.NameExpr); ok && isArrayType(t.ti.at(n.GetSpan())) && !t.ti.isGlobal(n.GetSpan()) {
		t.errorf(x.GetSpan(), "taking the address of the array local %s is unsupported: there is no encoding for a pointer to an array", n.Name)
		return "null"
	}
	// &b of a value puts it on the heap, so its heap fields are read.
	if t.refuseSiblingUse(t.ti.at(x.X.GetSpan()), x.GetSpan(), true) {
		return "null"
	}
	if addr, ok := t.locationOf(x.X, pre, indent); ok {
		if t.refEsc[x] != "" {
			if nm, isName := x.X.(*gnolang.NameExpr); isName {
				t.refEscapedTyped(x, t.cellLocsTyped(string(nm.Name), t.ti.at(x.X.GetSpan())))
			} else if sel, isSel := x.X.(*gnolang.SelectorExpr); isSel {
				var locs []escLoc
				if cell := t.cellOf(sel); cell != "" {
					locs = append(locs, escLoc{loc: addr + "." + cell, typ: t.ti.at(x.X.GetSpan())})
				} else if key := t.refStructOf(sel); key != "" {
					owner := t.heapOwner(key)
					t.heapFieldsFor(owner, t.structType[key], noSpan)
					for _, f := range t.fields[owner] {
						locs = append(locs, escLoc{loc: addr + "." + owner + "_" + f.name, typ: f.goTyp})
					}
				}
				if len(locs) > 0 {
					t.refEscapedTyped(x, locs)
				}
			}
		}
		// &o.f: a field's cell is o's storage, so it carries o's stamp (the VM
		// checks a pointer to a field against its base object)
		if sel, isSel := x.X.(*gnolang.SelectorExpr); isSel && t.stampMode() != "" && !noStamps && isPointer(t.ti.at(sel.X.GetSpan())) {
			if wt, ok := t.targetOf(x.X); ok && wt.global {
				*pre = append(*pre, fmt.Sprintf("%sinhale rlm(%s) == %s", indent, addr, t.ctxExpr())) // as a write to it is
			} else if hasCall(sel.X) {
				// addr made the call: a second one would run it twice
			} else if owner := t.expr(sel.X, pre, indent); owner != "" && owner != addr && t.subValueRealm() {
				t.declareRlm()
				*pre = append(*pre, fmt.Sprintf("%sinhale rlm(%s) == rlm(%s)", indent, addr, owner))
			}
		} else if t.stampMode() != "" && !noStamps && t.ownCell(x.X) {
			// &x (and &x[i], &x.f) of an own package variable: the cell is the
			// realm's, so a store through the pointer is an own-context write.
			*pre = append(*pre, fmt.Sprintf("%sinhale rlm(%s) == %s // an own package var", indent, addr, t.ctxExpr()))
		}
		return addr
	}
	if sel, isSel := x.X.(*gnolang.SelectorExpr); isSel &&
		isStructValue(t.ti.at(sel.X.GetSpan())) && !t.boxedBase(sel) &&
		(t.cellOf(sel) != "" || t.refStructOf(sel) != "") {
		t.errorf(x.GetSpan(), "taking the address of a field of a struct value is unsupported here: it is not on the heap")
		return "null"
	}
	lit, ok := x.X.(*gnolang.CompositeLitExpr)
	if !ok {
		if why := t.noLocationWhy(x.X); why != "" {
			t.errorf(x.GetSpan(), "%s", why)
			return "0"
		}
		t.errorf(x.GetSpan(), "taking the address of %s is unsupported: it has no location of its own in this encoding", operandKind(x.X))
		return "0"
	}
	t.markSlotLit(lit)
	if t.checkConstruct(lit.GetSpan(), t.ti.at(lit.GetSpan())) {
		return "0"
	}
	return t.structLitAddr(lit, x.GetSpan(), t.ti.at(lit.GetSpan()), pre, indent)
}

// structLitAddr allocates the struct literal lit of type typ on the heap:
// &T{...}, or an element {...} of a []*T literal, which Go reads as &T{...}.
func (t *translator) structLitAddr(lit *gnolang.CompositeLitExpr, span gnolang.Span, typ types.Type, pre *[]string, indent string) string {
	if t.refuseSiblingUse(typ, span, true) {
		return "null"
	}
	name := strings.TrimSuffix(t.adtFor(typ), "_v")
	if name == "" {
		name = gnoTypeString(lit.Type)
	}
	fields, ok := t.fields[name]
	if !ok {
		t.errorf(span, "&%s{...} is unsupported: its fields are not known", name)
		return "0"
	}

	ops := make([]gnolang.Expr, 0, len(lit.Elts))
	for _, kv := range lit.Elts {
		if kv.Value != nil {
			ops = append(ops, kv.Value)
		}
	}
	if t.refuseLateReads(ops) {
		return "null"
	}
	defer t.snapOperands(ops, pre, indent)()
	values := t.literalValues(lit, name, fields, pre, indent)
	tmp := t.fresh("Ref")
	*pre = append(*pre, fmt.Sprintf("%svar %s: Ref", indent, tmp))
	*pre = append(*pre, t.allocStruct(tmp, name, values, indent)...)
	return tmp
}

// ---------- operators and literals ----------

func binaryOp(op gnolang.Word) string {
	switch op {
	case gnolang.ADD:
		return "+"
	case gnolang.SUB:
		return "-"
	case gnolang.MUL:
		return "*"
	case gnolang.LSS:
		return "<"
	case gnolang.GTR:
		return ">"
	case gnolang.LEQ:
		return "<="
	case gnolang.GEQ:
		return ">="
	case gnolang.EQL:
		return "=="
	case gnolang.NEQ:
		return "!="
	case gnolang.LAND:
		return "&&"
	case gnolang.LOR:
		return "||"
	default:
		return ""
	}
}

// floatLitName is a float literal's name: its value at the type go/types
// gave it, not its text, which collides across digit separators.
func (t *translator) floatLitName(x *gnolang.BasicLitExpr, text string) string {
	c := t.constantAt(x.GetSpan())
	if c == nil || c.Kind() == constant.Unknown {
		return text
	}
	f, _ := constant.Float64Val(constant.ToFloat(c))
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// floatConst names a float literal, declaring it where it is used.
func (t *translator) floatConst(text string) string {
	mangled := strings.NewReplacer(".", "_", "-", "neg", "+", "", "e", "e", "E", "e", "_", "").Replace(text)
	name := "fLit_" + mangled
	if t.helpers[name] == "" {
		t.helpers[name] = fmt.Sprintf("\n// the float literal %s\nfunction %s(): Flt\n  ensures fEq(result, result)\n", text, name)
		t.helperOrder = append(t.helperOrder, name)
	}
	return name + "()"
}

// floatOp names the uninterpreted function standing for an operator on
// floats. Equality is Viper's own, which is right: a domain's values are
// equal exactly when they are the same value.
func floatOp(op gnolang.Word) string {
	switch op {
	case gnolang.ADD:
		return "fAdd"
	case gnolang.SUB:
		return "fSub"
	case gnolang.MUL:
		return "fMul"
	case gnolang.QUO:
		return "fDiv"
	case gnolang.LSS:
		return "fLt"
	case gnolang.LEQ:
		return "fLe"
	}
	return ""
}

// float32Arith reports an operator whose float32 result the VM rounds while
// the encoding's fAdd/fSub/fMul/fDiv are the identity (C7-2).
func float32Arith(op gnolang.Word) bool {
	switch op {
	case gnolang.ADD, gnolang.SUB, gnolang.MUL, gnolang.QUO:
		return true
	}
	return false
}

// minMax folds Go's variadic min and max into nested conditionals.
func (t *translator) minMax(call *gnolang.CallExpr, least bool, pre *[]string, indent string) string {
	if len(call.Args) == 0 {
		t.errorf(call.GetSpan(), "min and max need an argument")
		return "0"
	}
	op := ">"
	if least {
		op = "<"
	}
	if t.viperTypeAt(call) == "Flt" {
		t.errorf(call.GetSpan(), "min and max of floats are unsupported: floats are uninterpreted here, and on a NaN or a signed zero the result is not a comparison's pick")
		return "fZero()"
	}
	defer t.snapOperands(call.Args, pre, indent)()
	isStr := isStringy(t.ti.at(call.GetSpan())) || t.viperTypeAt(call) == "Seq[Int]"
	out := t.expr(call.Args[0], pre, indent)
	for _, a := range call.Args[1:] {
		next := t.expr(a, pre, indent)
		if isStr {
			if least {
				out = fmt.Sprintf("(strLt(%s, %s) ? %s : %s)", out, next, out, next)
			} else {
				out = fmt.Sprintf("(strLt(%s, %s) ? %s : %s)", next, out, out, next)
			}
		} else {
			out = fmt.Sprintf("(%s %s %s ? %s : %s)", out, op, next, out, next)
		}
	}
	return out
}

// divFunc names the prelude correction for / and %, or "". Viper's own \\
// and % are Euclidean and Gno's truncate toward zero.
func divFunc(op gnolang.Word) string {
	switch op {
	case gnolang.QUO:
		return "gnoQuo"
	case gnolang.REM:
		return "gnoRem"
	}
	return ""
}

// bitwiseFunc names the Bits function for a bit operation, or "".
func bitwiseFunc(op gnolang.Word) string {
	switch op {
	case gnolang.BAND:
		return "bAnd"
	case gnolang.BOR:
		return "bOr"
	case gnolang.XOR:
		return "bXor"
	case gnolang.SHL:
		return "bShl"
	case gnolang.SHR:
		return "bShr"
	case gnolang.BAND_NOT:
		return "bAndNot"
	}
	return ""
}

func unaryOp(op gnolang.Word) string {
	switch op {
	case gnolang.NOT:
		return "!"
	case gnolang.SUB:
		return "-"
	}
	return ""
}

// strComparison renders an ordering on strings through strLt: Viper's
// sequences have no order of their own.
func strComparison(op gnolang.Word, left, right string) (string, bool) {
	switch op {
	case gnolang.LSS:
		return fmt.Sprintf("strLt(%s, %s)", left, right), true
	case gnolang.GTR:
		return fmt.Sprintf("strLt(%s, %s)", right, left), true
	case gnolang.LEQ:
		return fmt.Sprintf("!strLt(%s, %s)", right, left), true
	case gnolang.GEQ:
		return fmt.Sprintf("!strLt(%s, %s)", left, right), true
	}
	return "", false
}

// literal renders a Go literal. Strings -- quoted or raw -- become the
// sequence of their bytes, runes become their code point, and floats are
// rejected rather than silently truncated.
func (t *translator) literal(x *gnolang.BasicLitExpr) string {
	v := x.Value
	switch {
	case strings.HasPrefix(v, `"`), strings.HasPrefix(v, "`"):
		return t.stringConst(x.GetSpan(), v)
	case strings.HasPrefix(v, "'"):
		r, ok := unquoteRuneLit(v)
		if !ok {
			t.errorf(x.GetSpan(), "unsupported rune literal %s", v)
			return "0"
		}
		return strconv.Itoa(int(r))
	case isFloatLitText(v) && t.viperTypeAt(x) == "Int":
		// `1e9` or `0x1p2` where Go reads an integer: the integer, not a float literal.
		if c := constant.ToInt(t.constantAt(x.GetSpan())); c != nil && c.Kind() == constant.Int {
			return c.ExactString()
		}
		t.errorf(x.GetSpan(), "the integer literal %s has no exact value here", v)
		return "0"
	case isFloatLitText(v),
		t.viperTypeAt(x) == "Flt":
		// Named by its value at its final type: two spellings of one value
		// share a name, and a float32 literal is rounded (A154, A157).
		name := t.floatConst(t.floatLitName(x, v))
		if isFloat32Type(t.ti.at(x.GetSpan())) {
			return "fRound32(" + name + ")"
		}
		return name
	default:
		// Viper reads decimal only, so 0xC2, 0o17, 0b101 and 1_000 have to
		// be spelled out. Go's own parser decides what they mean.
		clean := strings.ReplaceAll(v, "_", "")
		if n, err := strconv.ParseInt(clean, 0, 64); err == nil {
			return strconv.FormatInt(n, 10)
		}
		if n, err := strconv.ParseUint(clean, 0, 64); err == nil {
			return strconv.FormatUint(n, 10)
		}
		if c := constant.ToInt(t.constantAt(x.GetSpan())); c != nil && c.Kind() == constant.Int {
			return c.ExactString()
		}
		t.errorf(x.GetSpan(), "unsupported literal %s", v)
		return "0"
	}
}

// isFloatLitText reports whether a numeric literal text is written with a
// floating-point decimal/exponent (decimal `.`/`e`/`E` or hex `0x` with `.`/`p`/`P`).
func isFloatLitText(v string) bool {
	if strings.HasPrefix(v, "0x") || strings.HasPrefix(v, "0X") {
		return strings.ContainsAny(v, ".pP")
	}
	return strings.ContainsAny(v, ".eE")
}

// unquoteRuneLit decodes a Go/Gno rune literal such as `'a'`, `'\''`, `'\n'`.
// Unlike strings.Trim(v, "'"), it strips only the outer single quotes so `'\''`
// decodes to '\'' (39) rather than failing on a bare backslash.
func unquoteRuneLit(v string) (rune, bool) {
	if len(v) < 2 || v[0] != '\'' || v[len(v)-1] != '\'' {
		return 0, false
	}
	r, _, tail, err := strconv.UnquoteChar(v[1:len(v)-1], '\'')
	if err != nil || tail != "" {
		return 0, false
	}
	return r, true
}

// constantLiteral renders a compile-time constant as a Viper literal, which
// is how a constant from another package gets into the output at all.
func (t *translator) constantLiteral(span gnolang.Span) string {
	v := t.constantAt(span)
	if v == nil {
		return ""
	}
	// A float constant is named by the float64 it rounds to, so equal names
	// are equal values at run time; `Pi` and `1<<52` used as a float alike.
	if t.viperOf(t.ti.at(span)) == "Flt" {
		f, _ := constant.Float64Val(constant.ToFloat(v))
		name := t.floatConst(strconv.FormatFloat(f, 'g', -1, 64))
		if isFloat32Type(t.ti.at(span)) {
			return "fRound32(" + name + ")"
		}
		return name
	}
	switch v.Kind() {
	case constant.Int:
		return v.ExactString()
	case constant.Bool:
		return fmt.Sprintf("%t", constant.BoolVal(v))
	case constant.String:
		return t.stringConst(span, v.ExactString())
	}
	return ""
}

// longString is the byte length past which a string in code becomes a declared
// function stating each byte: Silicon stalls on many inline Seq literals (a
// 158-line markdown realm, math/bits' len8tab) and not on one ensures per byte.
const longString = 4

// opaqueString is the byte length past which a declared string states only
// its length, unless a contract names it: a page's markdown is never proved on.
// When a file has many wrapped prose literals (> opaqueProseLen each) whose
// combined unnamed length exceeds opaqueStringBudget, those unnamed prose
// literals also state only their length so Z3 does not stall on hundreds of
// unused per-byte sequence axioms.
const (
	opaqueString       = 256
	opaqueProseLen     = 48
	opaqueStringBudget = 256
)

// stringConst is stringLiteral, with a long string declared once by its bytes.
// Two strings hashing alike would share one's bytes, so a collision refuses.
func (t *translator) stringConst(span gnolang.Span, lit string) string {
	text := unquoteString(lit)
	if len(text) <= longString {
		return stringLiteral(lit)
	}
	h := fnv.New64a()
	h.Write([]byte(text))
	name := fmt.Sprintf("strLit_%016x", h.Sum64())
	if prev, ok := t.strText[name]; ok && prev != text {
		t.errorf(span, "two different string constants hash to %s; refusing rather than give one the other's bytes", name)
		return name + "()"
	}
	if _, ok := t.strText[name]; !ok {
		if t.strText == nil {
			t.strText = map[string]string{}
		}
		t.strText[name] = text
		t.helpers[name] = "" // rendered by strDecl once every contract is read
		t.helperOrder = append(t.helperOrder, name)
	}
	return name + "()"
}

// specStringConst is stringConst for a contract, which has no span.
func (t *translator) specStringConst(lit string) string {
	return t.stringConst(gnolang.Span{}, lit)
}

// strDecl declares a strLit_ helper: by its bytes, or by its length alone
// when it is over opaqueString (or over opaqueProseLen in a prose-heavy file)
// and no contract names it.
func (t *translator) strDecl(name string) string {
	text := t.strText[name]
	var b strings.Builder
	fmt.Fprintf(&b, "\n// a %d-byte string constant\nfunction %s(): Seq[Int]\n  ensures |result| == %d\n", len(text), name, len(text))
	if !t.strNamed[text] && (len(text) > opaqueString || (len(text) > opaqueProseLen && t.unnamedProseBytes() > opaqueStringBudget)) {
		return b.String()
	}
	fmt.Fprintf(&b, "  ensures result == %s\n", stringLiteral(strconv.Quote(text)))
	for i, c := range []byte(text) {
		fmt.Fprintf(&b, "  ensures result[%d] == %d\n", i, c)
	}
	return b.String()
}

// unnamedProseBytes sums the byte lengths of unnamed string literals longer
// than opaqueProseLen in this file.
func (t *translator) unnamedProseBytes() int {
	total := 0
	for _, s := range t.strText {
		if len(s) > opaqueProseLen && !t.strNamed[s] {
			total += len(s)
		}
	}
	return total
}

// nameString records that a contract states a string, so its bytes are kept.
func (t *translator) nameString(lit string) {
	if t.strNamed == nil {
		t.strNamed = map[string]bool{}
	}
	t.strNamed[unquoteString(lit)] = true
}

func unquoteString(lit string) string {
	text, err := strconv.Unquote(lit)
	if err != nil {
		text = strings.Trim(lit, "`") // a raw literal with no escapes
	}
	return text
}

// stringLiteral renders a Go string literal as the sequence of its bytes.
func stringLiteral(lit string) string {
	text := unquoteString(lit)
	if text == "" {
		return "Seq[Int]()"
	}
	parts := make([]string, 0, len(text))
	for _, b := range []byte(text) {
		parts = append(parts, strconv.Itoa(int(b)))
	}
	return "Seq(" + strings.Join(parts, ", ") + ")"
}

// ---------- type queries ----------

// ---------- dynamic types ----------

// typeAssert renders x.(T): the value itself for a reference type, an unboxing
// for a basic one. The tag test is the caller's business -- the panicking form
// asserts it, the comma-ok form returns it.
func (t *translator) typeAssert(x *gnolang.TypeAssertExpr, pre *[]string, indent string) (value, test string) {
	return t.typeAssertOn(t.expr(x.X, pre, indent), x.Type, x.GetSpan())
}

// typeAssertOn is typeAssert on an already-translated subject. A type
// switch translates its subject once, because `switch n := n.(type)` binds
// a name that shadows it: re-translating the subject per clause picks up
// the previous clause's binding and unboxes the wrong variable.
func (t *translator) typeAssertOn(base string, typeExpr gnolang.Expr, span gnolang.Span) (value, test string) {
	x := struct {
		Type gnolang.Expr
	}{typeExpr}
	test = t.assertTest(base, x.Type)
	if test == "" {
		t.errorf(span, "type assertion to an unknown type")
		return "0", "false"
	}
	ty := t.ti.at(x.Type.GetSpan())
	if ty != nil && types.IsInterface(ty) {
		return base, test
	}
	if t.isNilRef(ty) {
		if nb := t.nilBox(ty); nb != "" {
			return t.unboxPtr(base, nb, ty), test
		}
	}
	if ty != nil {
		if op := t.arrIfaceBox(ty); op != "" {
			return fmt.Sprintf("unbox_%s(%s)", op, base), test
		}
		if op := t.generalArrBox(ty); op != "" {
			return fmt.Sprintf("unbox_%s(%s)", op, base), test
		}
	}

	switch t.viperType(x.Type) {
	case "Int":
		return fmt.Sprintf("unboxInt(%s)", base), test
	case "Bool":
		return fmt.Sprintf("unboxBool(%s)", base), test
	case "Seq[Int]":
		return fmt.Sprintf("unboxStr(%s)", base), test
	case "Flt":
		return fmt.Sprintf("unboxFlt(%s)", base), test
	default:
		// A struct VALUE in an interface went through the injective
		// bridge on the way in, so it has to come back out through it:
		// the interface is a reference and the value is an ADT.
		if adt := t.viperType(x.Type); strings.HasSuffix(adt, "_v") {
			name := strings.TrimSuffix(adt, "_v")
			t.boxDomain(name, adt)
			return fmt.Sprintf("unbox_%s(%s)", name, base), test
		}
		return base, test
	}
}

// boxCompared boxes the concrete side of an interface compared with a
// concrete value, as Gno converts it: x == p compares x with any(p).
func (t *translator) boxCompared(l, r gnolang.Expr, left, right string) (string, string) {
	lt, rt := t.ti.at(l.GetSpan()), t.ti.at(r.GetSpan())
	if lt == nil || rt == nil || isUntypedNil(lt) || isUntypedNil(rt) {
		return left, right
	}
	switch li, ri := types.IsInterface(lt), types.IsInterface(rt); {
	case li && !ri:
		right = t.box(right, rt)
	case ri && !li:
		left = t.box(left, lt)
	}
	return left, right
}

// floatEq is equality on a type that holds a float: a float compares
// through fEq, and a struct or array compares field by field so each float
// part does too, and a blank field is skipped as on the VM (C7-3). An
// interface part goes through ifaceEq (A173); any other part keeps Viper ==.
func (t *translator) floatEq(typ types.Type, l, r string, span gnolang.Span) (string, bool) {
	if types.IsInterface(typ) {
		if eq, ok := t.ifaceEq(typ, typ, l, r, span); ok {
			return eq, true
		}
		return t.ifaceRefEq(l, r), true
	}
	if !t.eqValue(typ) {
		return fmt.Sprintf("(%s == %s)", l, r), true
	}
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsFloat != 0 {
			return fmt.Sprintf("fEq(%s, %s)", l, r), true
		}
		return fmt.Sprintf("(%s == %s)", l, r), true
	case *types.Array:
		n := int(u.Len())
		if n < 0 || n > 64 {
			return "", false
		}
		// A struct element lives in the sequence as a Ref, so its fields
		// are not destructors there; leave that shape to the caller.
		if _, isStruct := u.Elem().Underlying().(*types.Struct); isStruct {
			return "", false
		}
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			part, ok := t.floatEq(u.Elem(), fmt.Sprintf("%s[%d]", l, i), fmt.Sprintf("%s[%d]", r, i), span)
			if !ok {
				return "", false
			}
			parts = append(parts, part)
		}
		if len(parts) == 0 {
			return "true", true
		}
		return "(" + strings.Join(parts, " && ") + ")", true
	case *types.Struct:
		owner := strings.TrimSuffix(t.adtFor(typ), "_v")
		if owner == "" {
			return "", false
		}
		parts := make([]string, 0, u.NumFields())
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			if f.Name() == "_" {
				continue
			}
			part, ok := t.floatEq(f.Type(), fmt.Sprintf("%s.%s", l, destructor(owner, f.Name())),
				fmt.Sprintf("%s.%s", r, destructor(owner, f.Name())), span)
			if !ok {
				return "", false
			}
			parts = append(parts, part)
		}
		if len(parts) == 0 {
			return "true", true
		}
		return "(" + strings.Join(parts, " && ") + ")", true
	}
	return "", false
}

// ifaceEq is == with an interface operand that may hold a float or a blank
// field: Ref equality is reflexive and sees `_`, the VM is not and skips it
// (A159, A171). Each such dynamic type compares its payload through floatEq.
func (t *translator) ifaceEq(lt, rt types.Type, l, r string, span gnolang.Span) (string, bool) {
	if lt == nil || rt == nil || isUntypedNil(lt) || isUntypedNil(rt) {
		return "", false
	}
	if isRealmType(lt) || isRuntimeRealmType(lt) || isRealmType(rt) || isRuntimeRealmType(rt) {
		return "", false
	}
	li, ri := types.IsInterface(lt), types.IsInterface(rt)
	var cands []types.Type
	switch {
	case !li && !ri:
		return "", false
	case li && ri:
		cands = t.floatDynTypes(lt, rt)
	case t.eqModeled(lt):
		cands = []types.Type{lt}
	case t.eqModeled(rt):
		cands = []types.Type{rt}
	}
	eq := fmt.Sprintf("(%s == %s)", l, r)
	if li && ri {
		// The dynamic type may be one this file cannot see (T296).
		eq = t.ifaceRefEq(l, r)
	} else if len(cands) == 0 {
		return "", false
	}
	for i := len(cands) - 1; i >= 0; i-- {
		c := cands[i]
		k := identityTypeString(c)
		tag, unbox := t.dynUnbox(c)
		pe, ok := "", false
		if unbox != "" && !t.eqStack[k] {
			if t.eqStack == nil {
				t.eqStack = map[string]bool{}
			}
			t.eqStack[k] = true
			pe, ok = t.floatEq(c, fmt.Sprintf("%s(%s)", unbox, l), fmt.Sprintf("%s(%s)", unbox, r), span)
			delete(t.eqStack, k)
		}
		if !ok {
			// Refused only once a value of c is boxed in this file (here or
			// in box, whichever comes second): a type merely named is not.
			if t.ifaceBoxed[k] {
				t.refuseIfaceEq(k, span)
			} else if _, seen := t.ifacePending[k]; !seen {
				if t.ifacePending == nil {
					t.ifacePending = map[string]gnolang.Span{}
				}
				t.ifacePending[k] = span
			}
			continue
		}
		eq = fmt.Sprintf("(typeOf(%s) == %d && typeOf(%s) == %d ? %s : %s)", l, tag, r, tag, pe, eq)
	}
	return eq, true
}

// ifaceRefEq is interface == past the modeled dynamic types: Ref == only when
// either side is nil, a non-float basic or a pointer; else the uninterpreted
// ifaceEqU, which is not reflexive (a foreign type may hold a NaN, T296).
func (t *translator) ifaceRefEq(l, r string) string {
	if _, ok := t.helpers[ifaceEqHelper]; !ok {
		t.helpers[ifaceEqHelper] = ""
		t.helperOrder = append(t.helperOrder, ifaceEqHelper)
	}
	return fmt.Sprintf("ifaceRefEq(%s, %s)", l, r)
}

const ifaceEqHelper = "ifaceRefEq"

// ifaceEqDecl declares ifaceRefEq once every tag is known: ptrKind holds for
// each pointer and typed-nil tag of the file, and nothing makes ifaceEqU reflexive.
func (t *translator) ifaceEqDecl() string {
	var ptrs []string
	for k, tag := range t.tags {
		if strings.HasPrefix(k, "*") || strings.HasPrefix(k, "nil ") || t.refEqTags[tag] {
			ptrs = append(ptrs, fmt.Sprintf("ptrKind(%d)", tag))
		}
	}
	slices.Sort(ptrs)
	ax := ""
	if len(ptrs) > 0 {
		ax = "\n  axiom ptrTags { " + strings.Join(ptrs, " && ") + " }"
	}
	return `
// Interface == on a dynamic type the file may not see (T296): Ref equality
// is reflexive, the VM's == is not for a float inside, so it is left open.
domain IfaceEqU {
  function ifaceEqU(l: Ref, r: Ref): Bool
  // a pointer or typed-nil tag: == is identity, never a NaN
  function ptrKind(tag: Int): Bool
  axiom ifaceEqUType {
    forall l: Ref, r: Ref :: { ifaceEqU(l, r) } typeOf(l) != typeOf(r) ==> !ifaceEqU(l, r)
  }` + ax + `
}

function refEqTag(tag: Int): Bool
{ (tag <= 0 && tag != -5 && tag != -6) || ptrKind(tag) }

function ifaceRefEq(l: Ref, r: Ref): Bool
{ refEqTag(typeOf(l)) || refEqTag(typeOf(r)) ? l == r : ifaceEqU(l, r) }
`
}

// notNilPtrKind adds to each errors.New global that its dynamic type is a
// pointer (*errors.errorString), so a sentinel compare stays Ref ==.
func (t *translator) notNilPtrKind() {
	for _, nf := range t.notNilFlat {
		if d, ok := t.extern[nf[1]]; ok && !strings.Contains(d, "ptrKind") {
			t.extern[nf[1]] = d + "  ensures ptrKind(typeOf(result))\n"
			t.premises = append(t.premises, nf[0]+" holds a pointer (errors.New returns *errorString)")
		}
	}
}

func (t *translator) refuseIfaceEq(typ string, span gnolang.Span) {
	msg := fmt.Sprintf("%d: interface comparison that may hold %s is unsupported: fEq cannot encode this shape", span.Pos.Line, typ)
	if !slices.Contains(t.errs, msg) { // a nested expansion meets the same type more than once
		t.errs = append(t.errs, msg)
	}
}

// eqShaped is a type whose == is not Viper's: it holds a float or a blank field.
func eqShaped(typ types.Type) bool { return hasFloat(typ) || hasBlankField(typ) }

// eqModeled is a non-interface type whose == is not Viper's: eqShaped, or a
// struct or array reaching an interface that may hold such a type (A173).
func (t *translator) eqModeled(typ types.Type) bool {
	if typ == nil || types.IsInterface(typ) {
		return false
	}
	return eqShaped(typ) || reachesModeled(typ, t.modeledSet())
}

// eqValue is eqModeled widened, for struct/array == only, to any interface
// part: it may hold a foreign float whatever its type (T303). Map keys and
// box keep eqModeled.
func (t *translator) eqValue(typ types.Type) bool {
	return t.eqModeled(typ) || (typ != nil && !types.IsInterface(typ) && hasIfacePart(typ))
}

func hasIfacePart(typ types.Type) bool {
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Interface:
		return true
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if hasIfacePart(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return hasIfacePart(u.Elem())
	}
	return false
}

// reachesModeled is whether typ has an interface part some type of set implements.
func reachesModeled(typ types.Type, set map[string]types.Type) bool {
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Interface:
		for _, c := range set {
			if types.Implements(c, u) {
				return true
			}
		}
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if reachesModeled(u.Field(i).Type(), set) {
				return true
			}
		}
	case *types.Array:
		return reachesModeled(u.Elem(), set)
	}
	return false
}

// modeledSet is every comparable eqModeled type an interface may hold:
// float32, float64 and the types this file mentions, closed under reaching.
func (t *translator) modeledSet() map[string]types.Type {
	if t.eqSet != nil {
		return t.eqSet
	}
	all := map[string]types.Type{}
	add := func(c types.Type) {
		if c == nil || types.IsInterface(c) || !types.Comparable(c) {
			return
		}
		if bt, ok := c.(*types.Basic); ok && bt.Info()&types.IsUntyped != 0 {
			c = types.Default(bt)
		}
		all[identityTypeString(c)] = c
	}
	add(types.Typ[types.Float64])
	add(types.Typ[types.Float32])
	for _, c := range t.ti.bySpan {
		add(types.Unalias(c))
	}
	set := map[string]types.Type{}
	for changed := true; changed; {
		changed = false
		for k, c := range all {
			if set[k] == nil && (eqShaped(c) || reachesModeled(c, set)) {
				set[k], changed = c, true
			}
		}
	}
	t.eqSet = set
	return set
}

// floatDynTypes is every eqModeled type an interface value of both static
// types may hold (modeledSet). A type the file never names is outside the model.
func (t *translator) floatDynTypes(a, b types.Type) []types.Type {
	ia, _ := a.Underlying().(*types.Interface)
	ib, _ := b.Underlying().(*types.Interface)
	if ia == nil || ib == nil {
		return nil
	}
	seen := map[string]types.Type{}
	for k, c := range t.modeledSet() {
		if types.Implements(c, ia) && types.Implements(c, ib) {
			seen[k] = c
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]types.Type, len(keys))
	for i, k := range keys {
		out[i] = seen[k]
	}
	return out
}

// dynUnbox is the tag box gives a value of typ and the function reading the
// value back, or "" for a shape box does not lift.
func (t *translator) dynUnbox(typ types.Type) (int, string) {
	if isStructValue(typ) {
		adt := t.adtFor(typ)
		if adt == "" {
			return 0, ""
		}
		name := strings.TrimSuffix(adt, "_v")
		t.boxDomain(name, adt)
		return t.tagOf(structTag(name)), "unbox_" + name
	}
	if name := t.arrIfaceBox(typ); name != "" {
		return t.tagOf(t.tagKey(typ)), "unbox_" + name
	}
	// The tag basicBox gives; its bridge need not be declared to read back.
	key := t.tagKey(typ)
	if _, ok := typ.Underlying().(*types.Basic); !ok || key == "" || t.viperOf(typ) != "Flt" {
		return 0, ""
	}
	return t.tagOf(key), "unboxFlt"
}

// switchEq is a switch case's comparison of the tag with a case value. A
// float tag, or a struct or array holding one, compares through fEq (C7-1);
// a shape fEq cannot encode is refused in every mode (A155). An interface
// tag or case goes through ifaceEq, the concrete side boxed (A159).
func (t *translator) switchEq(tag, ct types.Type, subject, c string, span gnolang.Span) string {
	if isSliceType(tag) && isUntypedNil(ct) {
		t.nilSliceHelper()
		return fmt.Sprintf("isNilSlice(%s)", subject)
	}
	if isUntypedNil(tag) && isSliceType(ct) {
		t.nilSliceHelper()
		return fmt.Sprintf("isNilSlice(%s)", c)
	}
	if tag != nil && ct != nil && !isUntypedNil(ct) {
		switch ti, ci := types.IsInterface(tag), types.IsInterface(ct); {
		case ti && !ci:
			c = t.box(c, ct)
		case ci && !ti:
			subject = t.box(subject, tag)
		}
	}
	if eq, handled := t.ifaceEq(tag, ct, subject, c, span); handled {
		return eq
	}
	if t.eqValue(tag) {
		if eq, ok := t.floatEq(tag, subject, c, span); ok {
			return eq
		}
		t.errorf(span, "a switch tag holding a float or a blank field is unsupported: fEq cannot encode this shape")
		return "false"
	}
	return fmt.Sprintf("%s == %s", subject, c)
}

// assertTest is whether base's dynamic type is the one typeExpr names, or ""
// for a type with no tag. An interface type is any dynamic type that
// implements it, which the model leaves open; a pointer type includes its nil.
func (t *translator) assertTest(base string, typeExpr gnolang.Expr) string {
	tag := t.tagFor(typeExpr)
	if tag == 0 {
		return ""
	}
	ty := t.ti.at(typeExpr.GetSpan())
	if ty != nil && types.IsInterface(ty) {
		return fmt.Sprintf("(%s != null && implIface(typeOf(%s), %d))", base, base, tag)
	}
	if t.isNilRef(ty) {
		if nb := t.nilBox(ty); nb != "" {
			return fmt.Sprintf("(typeOf(%s) == %d || %s == %s)", base, tag, base, nb)
		}
	}
	return fmt.Sprintf("typeOf(%s) == %d", base, tag)
}

// A function we could not translate, with the file it came from: its
// abstract declaration still needs that file's annotations and types.
type droppedFunc struct {
	fd    *gnolang.FuncDecl
	lines []string
	ti    *typeIndex
}

// projectEmbedded walks a promoted method's receiver down to the embedded
// field that declares it. A struct value's fields are ADT destructors and a
// pointer's are heap fields, so each step has to know which it is holding.
func (t *translator) projectEmbedded(base string, typ types.Type, enc string, path []*types.Var) (string, types.Type, string, bool) {
	for _, f := range path {
		switch {
		// What the base IS here decides, not what its Go type is: a struct
		// value whose address was taken lives on the heap, and reading an
		// ADT destructor off it would name a field nothing declares.
		case enc != "Ref" && isStructValue(typ):
			key := strings.TrimSuffix(t.adtFor(typ), "_v")
			if key == "" {
				return base, typ, "", false
			}
			base = base + "." + destructor(key, f.Name())
			enc = ""
			for _, ff := range t.fields[key] {
				if ff.name == f.Name() {
					enc = ff.viper
				}
			}
		default:
			owner := t.typeNameOf(typ)
			if owner == "" || structNameOfGo(typ) == "" {
				return base, typ, "", false
			}
			t.heapFieldsFor(owner, typ, noSpan)
			base = fmt.Sprintf("%s.%s_%s", base, owner, f.Name())
			enc = t.types[owner+"_"+f.Name()]
		}
		typ = f.Type()
	}
	return base, typ, enc, true
}

// derefToValue reads a struct out of the heap as a value. Go copies the
// struct when a value-receiver method is reached through a pointer, so the
// call needs the ADT built from the object's current fields.
//
// The ADT is keyed by the qualified name and the heap fields by the bare
// one, so an imported struct reads `c.Canvas_Width` and builds
// `svg_Canvas_v_mk`. Reading them under one name writes a proof about
// fields nothing else touches.
func (t *translator) derefToValue(ref string, typ types.Type) (string, bool) {
	t.noteWholeRead(typ)
	return t.copiedOut(ref, typ)
}

// copiedOut is derefToValue for a callee that promises nothing about the copy.
func (t *translator) copiedOut(ref string, typ types.Type) (string, bool) {
	key := strings.TrimSuffix(t.adtFor(typ), "_v")
	if key == "" {
		return ref, false
	}
	owner := t.heapOwner(key)
	t.heapFieldsFor(owner, typ, noSpan)
	fields := t.fields[key]
	if len(fields) == 0 {
		if _, ok := t.structType[key]; ok && t.adts[key] != "" {
			return ctorName(key) + "()", true // struct{}: its one value, not the object
		}
		return ref, false
	}
	args := make([]string, len(fields))
	for i, f := range fields {
		args[i] = fmt.Sprintf("%s.%s_%s", ref, owner, f.name)
		if f.cell != "" {
			args[i] += "." + f.cell // the value, not the cell it sits in
		}
	}
	return fmt.Sprintf("%s(%s)", ctorName(key), strings.Join(args, ", ")), true
}

// noteWholeRead: the package reads every field of typ at once, `*p == T{}`, so
// the next pass forgets them where a call may write them (FP-206).
func (t *translator) noteWholeRead(typ types.Type) {
	st, ok := nonNil(typ).(*types.Struct)
	if !ok || t.ti == nil {
		return
	}
	if t.ti.fieldReceiver == nil {
		t.ti.fieldReceiver = map[string]bool{}
	}
	t.ti.fieldReceiver[identityTypeString(types.Unalias(typ))] = true
	for i := 0; i < st.NumFields(); i++ {
		t.noteWholeRead(st.Field(i).Type())
	}
}

// unitValue names the one value of struct{}. It is not nil, because Gno's
// struct{}{} is not nil and code tests what a set returned against nil.
func (t *translator) unitValue() string {
	const name = "unitValue"
	if t.helpers[name] == "" {
		t.helpers[name] = "\n// the one value of struct{}, which is not nil\nfunction " + name + "(): Ref\n  ensures result != null\n"
		t.helperOrder = append(t.helperOrder, name)
	}
	return name + "()"
}

// calleeName is the name a call selects, which is how the call indexes tell
// apart two calls that share a start -- `rlm.Previous().Address()` has one
// start and two of them.
func calleeName(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return string(x.Name)
	case *gnolang.SelectorExpr:
		return string(x.Sel)
	case *gnolang.CallExpr:
		return calleeName(x.Func)
	}
	return ""
}

// variadicArity gives the number of arguments to suffix an external
// variadic function's stub with, or -1 when one stub will do: a call that
// spreads a slice passes it whole, and a function declared in this file
// is translated rather than stubbed.
func (t *translator) variadicArity(call *gnolang.CallExpr, name string, argc int) int {
	if call.Varg || t.declared[name] {
		return -1
	}
	sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func))
	if sig == nil || !sig.Variadic() {
		return -1
	}
	return argc
}

// sliceLike lets an array field reuse the slice machinery: once it is on
// the heap its elements are in the same place, so only the element type
// is needed to name the field they sit in.
type sliceLike struct{ elem types.Type }

// sharedGlobal reports whether a name is a package-level struct with pointer
// methods, which is stored as a reference to its own object.
func (t *translator) sharedGlobal(x *gnolang.NameExpr) bool {
	if t.locals[string(x.Name)] || !t.ti.isGlobal(x.GetSpan()) {
		return false
	}
	typ := t.ti.at(x.GetSpan())
	return t.globals[string(x.Name)] == "Ref" && isStructValue(typ) && hasPointerMethods(typ)
}

// intResult is the value v of an integer operator as the VM computes it:
// + - * << and unary - wrap, and / overflows only at MinInt / -1.
// Comparisons and the rest pass through. With -check-overflow, each sized
// +, -, *, unary -, and signed MinInt/-1 asserts the exact result fits.
func (t *translator) intResult(x gnolang.Expr, op gnolang.Word, left, right, v string, pre *[]string, indent string) string {
	typ := t.ti.at(x.GetSpan())
	emitOverflow := func(cond string) {
		if !checkOverflow || pre == nil {
			return
		}
		if len(t.guardConds) > 0 {
			cond = "(" + strings.Join(t.guardConds, " && ") + ") ==> " + cond
		}
		if t.pure[t.inMethod] {
			t.pureOverflow = append(t.pureOverflow, cond)
			return
		}
		*pre = append(*pre, fmt.Sprintf("%sassert %s // overflow", indent, cond))
	}
	switch op {
	case gnolang.ADD, gnolang.SUB, gnolang.MUL:
		if t.viperOf(typ) != "Int" && t.viperTypeAt(x) != "Int" {
			return v
		}
		if w := intWidth(typ); w != "" {
			emitOverflow(fmt.Sprintf("in%s(%s)", w, v))
			return wrapTo(typ, v)
		}
		t.errorf(x.GetSpan(), "the width of this integer arithmetic is not known, so how it wraps is not either")
		return v
	case gnolang.SHL:
		return wrapTo(typ, v)
	case gnolang.QUO:
		if w := intWidth(typ); w != "" && w[0] == 'I' {
			emitOverflow(fmt.Sprintf("(%s == -1 ==> in%s(-(%s)))", right, w, left))
			return fmt.Sprintf("(%s == -1 ? %s : %s)", right, wrapTo(typ, "-("+left+")"), v)
		}
	}
	return v
}

// convertInt is an integer conversion: the identity where every value of
// the source fits the target, the VM's truncation otherwise.
func (t *translator) convertInt(call, arg gnolang.Expr, pre *[]string, indent string) string {
	if v := t.constantAt(call.GetSpan()); v != nil && v.Kind() == constant.Int {
		return v.ExactString()
	}
	v := t.expr(arg, pre, indent)
	from, to := intWidth(t.ti.at(arg.GetSpan())), intWidth(t.ti.at(call.GetSpan()))
	if to == "" || (from != "" && widthFits(from, to)) {
		return v
	}
	return fmt.Sprintf("wrap%s(%s)", to, v)
}

// readRange tells the model a sized read's range where it happens: the VM
// keeps every stored integer in its type. Under a guard only a read defined
// whatever the guard says (total) gets one, and a pure body gets none.
func (t *translator) readRange(x gnolang.Expr, v string, total bool, pre *[]string, indent string) {
	if w := intWidth(t.ti.at(x.GetSpan())); w != "" && t.constantAt(x.GetSpan()) == nil {
		t.rangeLine(x, fmt.Sprintf("in%s(%s)", w, v), total, pre, indent)
	}
}

// lenRange is len's range, 0..maxInt64; a string's is never negative anyway.
func (t *translator) lenRange(v string, total bool, pre *[]string, indent string) {
	fact := fmt.Sprintf("0 <= %s && %s <= 9223372036854775807", v, v)
	if strings.HasPrefix(v, "|") {
		fact = fmt.Sprintf("%s <= 9223372036854775807", v)
	}
	t.rangeLine(nil, fact, total, pre, indent)
}

func (t *translator) rangeLine(x gnolang.Expr, fact string, total bool, pre *[]string, indent string) {
	if pre == nil || t.pure[t.inMethod] || (x != nil && x == t.writeAt) || (t.guarded > 0 && !total) {
		return
	}
	line := fmt.Sprintf("%sinhale %s", indent, fact)
	if slices.Contains(*pre, line) {
		return
	}
	t.ranges[line] = true
	*pre = append(*pre, line)
}

// valueRead reports whether a selector reads a struct value's field out of
// a local, which touches no heap and so is defined under any guard.
func (t *translator) valueRead(x *gnolang.SelectorExpr) bool {
	n, ok := x.X.(*gnolang.NameExpr)
	return ok && t.locals[string(n.Name)] && t.cellOf(x) == "" && !t.heapStruct(n) &&
		isStructValue(t.ti.at(n.GetSpan())) && !t.boxedBase(x)
}

// takeRanges moves the range lines out of pre, keeping the rest in order.
func (t *translator) takeRanges(pre *[]string) []string {
	var out, rest []string
	for _, l := range *pre {
		if t.ranges[l] {
			out = append(out, l)
		} else {
			rest = append(rest, l)
		}
	}
	*pre = rest
	return out
}

func isFloatCompare(op gnolang.Word) bool {
	switch op {
	case gnolang.EQL, gnolang.NEQ, gnolang.LSS, gnolang.LEQ, gnolang.GTR, gnolang.GEQ:
		return true
	}
	return false
}

// floatOperand reports whether e is a float, typed or an untyped constant.
func (t *translator) floatOperand(e gnolang.Expr) bool {
	if v := t.constantAt(e.GetSpan()); v != nil && v.Kind() == constant.Float {
		return true
	}
	b, ok := nonNil(t.ti.at(e.GetSpan())).Underlying().(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}

// go/constant rounds past 4096 bits where the VM still computes exactly, so
// a value taken from go/types could name the wrong number.
const inexactConstMsg = "constant too large to evaluate exactly (over 4096 bits) is unsupported: go/types rounds it, the VM does not"
