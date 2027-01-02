package main

// The exposed set as a points-to fixpoint (gnoprove-realms.md §3): abstract
// objects (allocation sites, package variables' own storage, ext for what came
// from outside) flow between cells (variables, parameters, results, fields and
// contents of objects) by every assignment, call and return, order-independent.
// An expression shape the walker does not know sends its operands to top: out.

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

const (
	topCell  = "top"       // what flows here has left the realm
	extObj   = "ext"       // an object that came from outside: already out
	extFresh = "ext:fresh" // an object a caller passed to an entry: fresh at entry
	extLib   = "ext:lib"   // an object a library hands to a callback of ours
)

// ptObj is an abstract object: its type, and where it was made.
type ptObj struct {
	typ  types.Type
	site string
}

// ptExit is a cell whose objects leave the realm, and how.
type ptExit struct {
	cell, how string
	inCall    bool // into a call the flow follows, which by itself keeps nothing
}

// ptLib: a call of /p/ code with the values it can reach.
type ptLib struct {
	all   []string
	cells []string // those whose code it may hand an object to, and their types
	typs  []types.Type
	how   string
	given []types.Type // what the call gives it
}

type ptLoad struct {
	dst, src, field string
	lib             bool        // by /p/ code: whatever field it can name
	only            *writeKinds // when set, an outside object only where the field may lead to such memory
}
type ptStore struct {
	dst, field, src, fn string
	lib                 bool        // by /p/ code: it cannot write a field of the realm's own types
	only                *writeKinds // when set, only into objects of these types
	around              *writeKinds // when set, only into objects that lead to these types
}

// pointsTo is one package's constraint system and its solution.
type pointsTo struct {
	objs   map[string]ptObj
	pts    map[string]map[string]bool
	copies map[string][]string // dst <- src
	into   map[string][]ptEdge // the edges from a cell, nil when they must be built again
	linked map[ptLink]bool     // the rules flow already has edges for
	queue  [][2]string         // what a cell gained and flow has not carried on
	sorted map[string][]string // inOrder's lists
	deeps  map[string]string   // deep's cells
	grew   bool                // solve must look again
	loads  []ptLoad
	stores []ptStore
	exits  []ptExit
	vars   []string             // package variables, in order
	given  map[string]givenPart // an object that is an address: of what
	unseen map[gnolang.Node]int // a number for each node with no source position
	// solved: each exposed object with how it left and a witness path
	exposed     map[string][2]string
	storeFn     map[string]string // field cell -> the function that first stored into it
	typeHeld    map[string]bool   // applyTypeOut: what outside code may keep, by its type
	stays       map[string]bool   // function literals their frame only calls: no type lets them out
	own         func(*types.Package) bool
	forged      func(types.Type) bool  // outside code can make an object of that type of ours
	sharing     map[string]bool        // shareField: the cells done,
	handedBack  map[string]bool        // the types a caller hands back to us,
	sameField   map[string][][2]string // and by type, each object's field with the type's
	callvals    []ptCallVal
	whens       []ptWhen
	codes       []ptCode
	methods     func(*types.Named) []string // of our type, by Viper name
	lits        map[string]bool // the objects that are function literals
	litParams   map[string][]string
	litResults  map[string]int
	funcs       map[string]*gnolang.FuncDecl // own functions, for callbacks
	callbacks   []ptCallback
	inside      map[string][]string // leadTo: the cells of each object
	mvRecv      map[string]string   // a method value object -> the cell of its receiver
	mvName      map[string]string   // a method value object -> its method's Gno name
	flowExposed map[string]bool     // what the flow alone exposed (TestTypeBoundSuperset)
	outside     map[string]bool     // functions whose outside copy (fx:) is wired
	litExits    map[string][]ptExit // a literal kept by an own callee: its exits, once it is exposed
	live        map[string]bool     // fixpoint: receivers and literals already wired
	ifaces      []ptIface
	ifaceLib    map[*gnolang.CallExpr]bool // debug: a /p/ object's contents reached the result
	mvWired     map[string]bool            // debug: a called method value's receiver was wired
	// debug: calls, arguments (by call and index), keys and callbacks the walker wired
	wired    map[gnolang.Node]bool
	argWired map[string]bool
	// debug, for the completeness test: every node eval saw, every call wired
	visited map[gnolang.Node]int
	called  map[*gnolang.CallExpr]bool
	n       int
	// at: the cells eval gave each expression, one or more a context
	at map[gnolang.Expr][]string
	// inline: an object and a struct or array it holds by value
	inline  [][2]string
	held    map[string]bool // objects someone outside may keep
	toBank  map[string]bool // exits into Banker.SendCoins, whose promise wants the chain's own banker
	foreign *foreignTypes
	libs    []ptLib
	lib     []ptGiven // what library code gets (libbag.go)
	cellTyp map[string]types.Type  // of a parameter's or result's cell; nil when not known
	mixed   map[string]bool        // a cell two variables of different types share
	hidden  map[string]*writeKinds // the objects of hide
	pkg     *types.Package
	impl    map[[2]types.Type]bool // implements' answers
	named   []*types.Named         // every type of the checked packages
	code    *codeIndex
	refTyp  map[string]types.Type  // of the place an address object names; nil when not known
	lent    map[string]bool        // objects another realm holds while a call of ours runs
	others  []types.Type           // of what code that may be another realm's gets while a call of ours runs
	ran     map[string]bool        // our functions such code runs then: it gets their results
	// ofLib: by library type (spotType), the cells of the expressions that are
	// one or point to one
	ofLib map[string]map[string]bool
}

func newPointsTo() *pointsTo {
	return &pointsTo{ofLib: map[string]map[string]bool{}, sorted: map[string][]string{}, deeps: map[string]string{}, ran: map[string]bool{}, cellTyp: map[string]types.Type{}, refTyp: map[string]types.Type{}, impl: map[[2]types.Type]bool{}, hidden: map[string]*writeKinds{}, objs: map[string]ptObj{extObj: {}, extFresh: {}, extLib: {}}, pts: map[string]map[string]bool{},
		copies: map[string][]string{}, storeFn: map[string]string{},
		at: map[gnolang.Expr][]string{}, outside: map[string]bool{}, litExits: map[string][]ptExit{}, live: map[string]bool{}, toBank: map[string]bool{},
		exits: []ptExit{{topCell, "used in an expression the analysis does not follow", false}}}
}

func (p *pointsTo) fresh() string { p.n++; return fmt.Sprintf("t%d", p.n) }

func (p *pointsTo) add(cell, obj string) bool {
	s := p.pts[cell]
	if cell == "" || obj == "" || s[obj] || !p.holds(cell, obj) {
		return false
	}
	if s == nil {
		s = map[string]bool{}
		p.pts[cell] = s
	}
	s[obj], p.grew = true, true
	p.queue = append(p.queue, [2]string{cell, obj})
	return true
}

func (p *pointsTo) copyTo(dst, src string) {
	if dst != "" && src != "" && dst != src {
		p.copies[dst] = append(p.copies[dst], src)
		p.into, p.grew = nil, true
	}
}

// edge is copyTo, also while solve runs.
func (p *pointsTo) edge(dst, src string) {
	p.copies[dst] = append(p.copies[dst], src)
	if p.grew = true; p.into != nil {
		p.link(src, ptEdge{dst: dst})
	}
}

func (p *pointsTo) alloc(cell, site string, typ types.Type) {
	if _, ok := p.objs[site]; !ok {
		p.objs[site] = ptObj{typ: typ, site: site}
	}
	p.add(cell, site)
}

// fieldCell is the cell of an object's field or contents ("[*]"); ext's
// fields hold ext.
func (p *pointsTo) fieldCell(obj, field string) string {
	c := obj + "." + field
	if obj == extObj {
		p.add(c, extObj)
	}
	if typ := p.objs[obj].typ; typ != nil && p.ownStruct(typ) {
		p.shareField(typ, obj, field, c)
	}
	if typ := p.objs[obj].typ; isFreshObj(obj) && (typ == nil || !p.ownStruct(typ) || p.forged(typ)) {
		p.add(c, extFresh)
	}
	if isLibObj(obj) {
		p.add(c, extLib)
	}
	if ft := p.fieldType(obj, field); valueAgg(ft) {
		// a struct or array held by value is part of obj: its own object, always there
		sub := obj + "/" + field
		if _, ok := p.objs[sub]; !ok {
			p.objs[sub] = ptObj{typ: ft, site: sub}
			if field != "[*]" && field != "[k]" {
				p.inline, p.grew = append(p.inline, [2]string{obj, sub}), true
			}
		}
		p.add(c, sub)
	}
	return c
}

// ownStruct: typ is a struct type of this package, or a pointer to one.
func (p *pointsTo) ownStruct(typ types.Type) bool {
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || p.own == nil || !p.own(n.Obj().Pkg()) {
		return false
	}
	_, ok = n.Underlying().(*types.Struct)
	return ok
}

// shareField: an object of our struct type that a caller hands back is one of
// those we made, so its field and theirs hold the same things.
func (p *pointsTo) shareField(typ types.Type, obj, field, cell string) {
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	of := typeKey(typ)
	all := "type:" + of + ":" + field
	if p.sharing[cell] {
		return
	}
	if p.sharing == nil {
		p.sharing, p.handedBack, p.sameField = map[string]bool{}, map[string]bool{}, map[string][][2]string{}
	}
	p.sharing[cell] = true
	p.sameField[of] = append(p.sameField[of], [2]string{cell, all})
	p.edge(all, cell)
	switch {
	case p.handedBack[of]:
		p.edge(cell, all)
	case isFreshObj(obj):
		p.handedBack[of] = true
		for _, f := range p.sameField[of] {
			p.edge(f[0], f[1])
		}
	}
}

// isRefObj: o is an address, whose "*" cell is the place it names.
func isRefObj(o string) bool {
	return strings.HasPrefix(o, "ref:") || strings.HasPrefix(o, "fref:")
}

// names notes that the address object ref names a place of type typ.
func (p *pointsTo) names(ref string, typ types.Type) {
	if was, ok := p.refTyp[ref]; ok && (was == nil || typ == nil || !types.Identical(was, typ)) {
		typ = nil
	}
	p.refTyp[ref] = typ
}

// memory is a pointer to the type of the memory o is, nil when not known.
func (p *pointsTo) memory(o string) types.Type {
	if typ := p.refTyp[o]; typ != nil {
		return types.NewPointer(typ)
	}
	return p.objs[o].typ
}

// fits: o may be what a place of type typ holds. Two structs, or a struct and
// a map, of different forms are never one object, and an interface holds only
// what has its methods, under any type of the same form.
func (p *pointsTo) fits(o string, typ types.Type) bool {
	form := func(typ types.Type) types.Type {
		if typ == nil {
			return nil
		}
		if ptr, ok := typ.Underlying().(*types.Pointer); ok {
			typ = ptr.Elem()
		}
		switch u := typ.Underlying().(type) {
		case *types.Struct, *types.Map:
			return u
		}
		return nil
	}
	if into := p.hidden[o]; into != nil {
		return p.madeByLib(typ, into)
	}
	if p.isFn(o) && typ != nil {
		_, sig := typeUnder(typ).(*types.Signature)
		return sig || types.IsInterface(typ)
	}
	ot := p.objs[o].typ
	if it, ok := typeUnder(typ).(*types.Interface); ok && ot != nil && !types.IsInterface(ot) && it.NumMethods() > 0 {
		return p.implements(ot, it)
	}
	a, b := form(ot), form(typ)
	return a == nil || b == nil || types.IdenticalIgnoreTags(a, b)
}

// implements: an object of type typ, or a pointer to it, may be in an it.
func (p *pointsTo) implements(typ types.Type, it *types.Interface) bool {
	key := [2]types.Type{typ, it}
	yes, ok := p.impl[key]
	if ok {
		return yes
	}
	if ptr, isPtr := typ.Underlying().(*types.Pointer); isPtr {
		typ = ptr.Elem()
	}
	has := func(typ types.Type) bool {
		return types.Implements(typ, it) || types.Implements(types.NewPointer(typ), it)
	}
	yes = has(typ) || slices.ContainsFunc(p.named, func(n *types.Named) bool {
		return types.IdenticalIgnoreTags(n.Underlying(), typ.Underlying()) && has(n)
	})
	p.impl[key] = yes
	return yes
}

// resultCells are the cells of the results of the function or literal at.
func resultCells(at string, sig *types.Signature) (out []string) {
	for j := 0; j < sig.Results().Len(); j++ {
		out = append(out, fmt.Sprintf("%s:%d", at, j))
	}
	return out
}

// typed notes the types of the cells of a function's parameters or results; two
// of one name have none.
func (p *pointsTo) typed(cells []string, tup *types.Tuple) {
	for i, c := range cells {
		var typ types.Type
		if tup != nil && len(cells) == tup.Len() {
			typ = tup.At(i).Type()
		}
		if was, ok := p.cellTyp[c]; p.mixed[c] || ok && (was == nil || typ == nil || !types.Identical(was, typ)) {
			typ = nil
		}
		p.cellTyp[c] = typ
	}
}

// mix notes the names of fd's body, whose cells begin with at, that variables of
// different types share; nil is every package initializer.
func (p *pointsTo) mix(ti *typeIndex, fd *gnolang.FuncDecl, at string) {
	if p.mixed == nil {
		p.mixed = map[string]bool{}
	}
	typs := map[string]types.Type{}
	note := func(o types.Object) {
		v, ok := o.(*types.Var)
		if !ok || v.IsField() || v.Pkg() != ti.pkg || v.Parent() == ti.pkg.Scope() || fd != nil && !ti.declaredIn(v, fd.GetSpan()) {
			return
		}
		was, ok := typs[v.Name()]
		if ok && !types.Identical(was, v.Type()) {
			p.mixed[at+":"+v.Name()] = true
		}
		typs[v.Name()] = v.Type()
	}
	for _, o := range ti.goInfo.Defs {
		note(o)
	}
	for _, o := range ti.goInfo.Implicits { // v of switch v := x.(type), in each case
		note(o)
	}
}

// holds: a value in cell can be the object o, going by their types.
func (p *pointsTo) holds(cell, o string) bool {
	typ := p.cellTyp[cell]
	if typ == nil {
		return true
	}
	return refType(typ) && !isRealmValueType(typ) && p.fits(o, typ)
}

// fieldType is the type of obj's field (or element, "[*]"), or nil.
// isFn: o is a function value.
func (p *pointsTo) isFn(o string) bool { return p.lits[o] || strings.HasPrefix(o, "fnval:") }

// isExt: o stands for an object code outside this package made.
func isExt(o string) bool { return o == extObj || isFreshObj(o) || isLibObj(o) }

func isLibObj(o string) bool   { return strings.HasPrefix(o, extLib) }
func isFreshObj(o string) bool { return strings.HasPrefix(o, extFresh) }

// givenObj is the object of kind extLib or extFresh handed to us in the
// parameter cell: one for each type, when that is known.
func (p *pointsTo) givenObj(kind, cell string) string {
	typ := p.cellTyp[cell]
	if typ == nil || types.IsInterface(typ) {
		return kind
	}
	o := kind + " " + types.TypeString(typ, nil)
	if _, ok := p.objs[o]; !ok {
		p.objs[o] = ptObj{typ: typ, site: o}
		if p.exposed != nil {
			p.exposed[o] = p.exposed[kind]
		}
	}
	return o
}

// handed: an outsider hands us something in the parameter cell. A number, a
// string or a struct of them is a copy.
func (p *pointsTo) handed(cell string) bool {
	if typ := p.cellTyp[cell]; typ != nil && !refType(typ) {
		return false
	}
	return p.add(cell, p.givenObj(extFresh, cell))
}

func (p *pointsTo) fieldType(obj, field string) types.Type {
	typ := p.objs[obj].typ
	if typ == nil {
		return nil
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if u.Field(i).Name() == field {
				return u.Field(i).Type()
			}
		}
	case *types.Array:
		if field == "[*]" {
			return u.Elem()
		}
	case *types.Slice:
		if field == "[*]" {
			return u.Elem()
		}
	case *types.Map:
		if field == "[*]" {
			return u.Elem()
		}
	}
	return nil
}

// valueAgg: a struct or array type that can hold a pointer, stored by value.
func valueAgg(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch typ.Underlying().(type) {
	case *types.Struct, *types.Array:
		return refType(typ)
	}
	return false
}

// ptEdge: what one cell holds, dst holds too, when keep (nil: always) says so.
type ptEdge struct {
	dst, fn string // fn: the function whose store this is
	keep    func(o string) bool
}

// isLinked reports whether rule i of this kind was already applied to o, and notes it.
func (p *pointsTo) isLinked(kind string, i int, o string) bool {
	key := ptLink{kind, o, i}
	was := p.linked[key]
	p.linked[key] = true
	return was
}

type ptLink struct {
	kind, obj string
	i         int
}

// link adds an edge from src and carries what src holds already.
func (p *pointsTo) link(src string, e ptEdge) {
	p.into[src] = append(p.into[src], e)
	for o := range p.pts[src] {
		p.carry(e, o)
	}
}

func (p *pointsTo) carry(e ptEdge, o string) {
	if p.pts[e.dst][o] || e.keep != nil && !e.keep(o) || !p.add(e.dst, o) || e.fn == "" {
		return
	}
	if _, seen := p.storeFn[e.dst]; !seen {
		p.storeFn[e.dst] = e.fn
	}
}

// flow carries what each cell gained along the edges from it.
func (p *pointsTo) flow() {
	if p.into == nil {
		p.into, p.linked, p.queue = map[string][]ptEdge{}, map[ptLink]bool{}, nil
		for dst, srcs := range p.copies {
			for _, src := range srcs {
				p.into[src] = append(p.into[src], ptEdge{dst: dst})
			}
		}
		for src := range p.into {
			for o := range p.pts[src] {
				p.queue = append(p.queue, [2]string{src, o})
			}
		}
	}
	for len(p.queue) > 0 {
		q := p.queue[len(p.queue)-1]
		p.queue = p.queue[:len(p.queue)-1]
		for _, e := range p.into[q[0]] {
			p.carry(e, q[1])
		}
	}
}

// solve runs the constraints to a fixpoint.
func (p *pointsTo) solve() {
	p.into = nil
	for p.grew = true; p.grew; {
		p.grew = false
		p.whens = slices.DeleteFunc(p.whens, func(c ptWhen) bool {
			if len(p.pts[c.when]) == 0 {
				return false
			}
			p.copyTo(c.dst, c.src)
			return true
		})
		p.flow()
		for i, l := range p.loads {
			for o := range p.pts[l.src] {
				if p.isLinked("load", i, o) {
					continue
				}
				fields := []string{l.field}
				if l.lib {
					fields = p.libFields(o)
				}
				if l.field != "[*]" && l.field != "[k]" && !p.ownTyped(o) {
					fields = append(fields, "[*]") // where /p/ code stores: it may be this field
					if ft := p.fieldType(o, l.field); !isExt(o) && !p.isFn(o) && ft != nil && typeReaches(ft, nil, isFuncType) {
						p.add(p.fieldCell(o, "[*]"), o) // a function it made there may have captured o
						p.add(l.dst, o)
					}
				}
				for _, f := range fields {
					p.link(p.fieldCell(o, f), ptEdge{dst: l.dst, keep: func(o2 string) bool {
						if o2 == extObj && l.only != nil && o != extObj && !l.only.leads(p.fieldType(o, f)) {
							return false
						}
						return l.lib || (f == l.field || p.fits(o2, p.fieldType(o, l.field)))
					}})
				}
			}
		}
		for _, in := range p.inline { // what /p/ code stores in an object may land in a struct it holds by value
			for o2 := range p.pts[in[0]+".[*]"] {
				p.add(in[1]+".[*]", o2)
			}
		}
		for _, cv := range p.callvals {
			for o := range p.pts[cv.fn] {
				var from string
				switch {
				case strings.HasPrefix(o, "fnval:"):
					from = fmt.Sprintf("fn:%s:result:%d", fnvalName(o), cv.i)
					p.wireReceiver(o)
				case p.lits[o]:
					from = fmt.Sprintf("lit:%s:%d", o, cv.i)
				default:
					if !isExt(o) && p.runsLib(o) {
						p.add(cv.lib, o)
					}
					continue
				}
				for o2 := range p.pts[from] {
					p.add(cv.res, o2)
				}
				for k, q := range p.heldParams(o) {
					if k < len(cv.args) {
						for o2 := range p.pts[cv.args[k]] {
							p.add(q, o2)
						}
					}
				}
			}
		}
		for _, ic := range p.ifaces {
			for o := range p.pts[ic.recv] {
				if isExt(o) || p.ownTyped(o) || strings.HasPrefix(o, "fnval:") || p.lits[o] {
					continue
				}
				var srcs []string
				for o2 := range p.pts[p.fieldCell(o, "[*]")] {
					srcs = append(srcs, o2)
				}
				p.add(ic.res, o)
				p.add(ic.lib, o)
				for _, o2 := range srcs {
					p.add(ic.res, o2)
				}
				for _, a := range ic.args {
					for o2 := range p.pts[a] {
						p.add(p.fieldCell(o, "[*]"), o2)
						p.add(ic.res, o2)
					}
				}
				if p.ifaceLib != nil {
					p.ifaceLib[ic.call] = true
				}
			}
		}
		for _, c := range p.codes {
			for o := range p.pts[c.src] {
				if p.lits[o] || strings.HasPrefix(o, "fnval:") {
					if c.runs.form(p.objs[o].typ) {
						p.add(c.dst, o)
					}
				} else if n := p.namedOf(o); n != nil {
					for _, name := range p.methods(n) {
						if fd := p.funcs[name]; fd != nil && c.runs.method(name) && p.add(c.dst, "fnval:"+name) && fd.Recv.Name != "" {
							p.add("fn:"+name+":"+string(fd.Recv.Name), o)
						}
					}
				}
			}
		}
		for _, cb := range p.callbacks {
			for o := range p.pts[cb.fn] {
				var params []string
				var results []string
				switch {
				case p.lits[o]:
					params = p.litParams[o]
					for j := 0; j < p.litResults[o]; j++ {
						results = append(results, fmt.Sprintf("lit:%s:%d", o, j))
					}
				case strings.HasPrefix(o, "fnval:"):
					name := fnvalName(o)
					p.wireReceiver(o)
					if fd := p.funcs[name]; fd != nil {
						for _, q := range fd.Type.Params {
							params = append(params, "fn:"+name+":"+string(q.Name))
						}
						for j := range fd.Type.Results {
							results = append(results, fmt.Sprintf("fn:%s:result:%d", name, j))
						}
					}
				}
				for _, q := range params {
					for _, src := range cb.shown {
						for o2 := range p.pts[src] {
							p.add(q, o2)
						}
					}
				}
				for _, r := range results {
					for _, dst := range cb.res {
						for o2 := range p.pts[r] {
							p.add(dst, o2)
						}
					}
					for _, dst := range cb.back {
						for d := range p.pts[dst] {
							if p.ownTyped(d) {
								continue
							}
							fc := p.fieldCell(d, "[*]")
							for o2 := range p.pts[r] {
								p.add(fc, o2)
							}
						}
					}
				}
			}
		}
		for i, s := range p.stores {
			for o := range p.pts[s.dst] {
				if p.isFn(o) || p.isLinked("store", i, o) {
					continue // no code stores in a function value
				}
				if s.around != nil && !s.around.leads(p.memory(o)) || s.only != nil && (!s.only.has(p.memory(o)) || s.field == "[k]" && !p.mayBeMap(o)) {
					continue
				}
				fields := []string{s.field}
				if s.lib && p.ownTyped(o) {
					fields = p.exportedFields(o) // /p/ code reaches only these
				} else if s.lib && s.field == "[*]" && isRefObj(o) {
					fields = []string{"[*]", "*"} // the variable or field an address names
				}
				for _, f := range fields {
					p.link(s.src, ptEdge{dst: p.fieldCell(o, f), fn: s.fn})
				}
			}
		}
	}
	p.expose()
}

// expose marks every object reachable from an exit, with how it left; an
// object reached through another's field was stored there.
func (p *pointsTo) expose() {
	p.exposed = map[string][2]string{extObj: {"came from outside", ""}, extFresh: {"an argument from outside", ""}, extLib: {"an argument from outside", ""}}
	queue := []string{extObj} // what is stored into an outside object leaves with it
	for _, o := range sortedKeys(p.objs) {
		if o != extObj && isExt(o) {
			p.exposed[o] = p.exposed[extLib]
			queue = append(queue, o)
		}
	}
	cells := sortedKeys(p.pts)
	// witness names each object by a package variable that reaches it. Doing a
	// BFS per object is O(objs * cells): boards2's 1905 objects over 5942 cells
	// never finished. Name every object in one BFS instead (T172).
	paths := p.witnessPaths(cells)
	mark := func(o, how, path string) {
		if _, seen := p.exposed[o]; !seen {
			p.exposed[o] = [2]string{how, path}
			queue = append(queue, o)
		}
	}
	for _, e := range p.exits {
		for _, o := range sortedKeys(p.pts[e.cell]) {
			mark(o, e.how, paths[o])
		}
	}
	within := map[string][][2]string{} // an object's readable cells: field, cell
	for _, c := range cells {
		if i := strings.LastIndex(c, "."); i >= 0 && p.readable(c[:i], c[i+1:]) {
			within[c[:i]] = append(within[c[:i]], [2]string{c[i+1:], c})
		}
	}
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		for _, in := range within[o] {
			c := in[1]
			for _, o2 := range sortedKeys(p.pts[c]) {
				how := p.exposed[o][0]
				if w := p.exposed[o][1]; w != "" {
					how = "stored into " + w
					if fn := p.storeFn[c]; fn != "" {
						how += " by " + fn
					}
					how += " (" + p.exposed[o][0] + ")"
				}
				mark(o2, how, paths[o2])
			}
		}
	}
	p.held = map[string]bool{} // what someone outside may still hold when its call is over
	for _, o := range sortedKeys(p.objs) {
		if isExt(o) {
			queue = append(queue, o)
		}
	}
	for _, e := range p.exits {
		if !e.inCall {
			queue = append(queue, sortedKeys(p.pts[e.cell])...)
		}
	}
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		if p.held[o] {
			continue
		}
		p.held[o] = true
		for _, in := range within[o] {
			queue = append(queue, sortedKeys(p.pts[in[1]])...)
		}
	}
	p.lent = map[string]bool{} // what a call hands out: its holder runs while the call does
	for _, e := range p.exits {
		if !e.inCall && strings.HasPrefix(e.how, "handed to ") {
			queue = append(queue, sortedKeys(p.pts[e.cell])...)
		}
	}
	for _, name := range sortedKeys(p.ran) { // and what our code it runs gives back
		for j := range max(len(p.funcs[name].Type.Results), 1) {
			queue = append(queue, sortedKeys(p.pts[fmt.Sprintf("fx:%s:result:%d", name, j)])...)
		}
	}
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		if p.lent[o] || isExt(o) {
			continue
		}
		p.lent[o] = true
		for j := range p.litResults[o] {
			queue = append(queue, sortedKeys(p.pts[fmt.Sprintf("lit:%s:%d", o, j)])...)
		}
		for _, in := range within[o] {
			queue = append(queue, sortedKeys(p.pts[in[1]])...)
		}
	}
}

// runsForeign: the library called with l can call code of another realm. What
// our own types hold is out of its reach: it only calls their methods.
func (p *pointsTo) runsForeign(l ptLib) bool {
	seen := map[string]bool{}
	var in func(objs map[string]bool, typ types.Type) bool
	in = func(objs map[string]bool, typ types.Type) bool {
		for _, o := range sortedKeys(objs) {
			if o == extObj || isFreshObj(o) {
				if typ == nil || typeReaches(typ, nil, mayBeCode) {
					return true
				}
				continue
			}
			if seen[o] || p.ownTyped(o) || p.lits[o] || strings.HasPrefix(o, "fnval:") {
				continue
			}
			seen[o] = true
			fields := []string{"[*]", "[k]", "*"}
			if p.objs[o].typ != nil {
				fields = append(fields, p.allFields(o)...)
			}
			for _, f := range fields {
				ft := p.fieldType(o, f)
				if ft == nil {
					ft = p.objs[o].typ // one of its fields, or what it is the address of
				}
				if in(p.pts[p.fieldCell(o, f)], ft) {
					return true
				}
			}
		}
		return false
	}
	for i, c := range l.cells {
		if in(p.pts[c], l.typs[i]) {
			return true
		}
	}
	return false
}

// mayBeCode: a value of type h may be code, or carry methods not known here.
func mayBeCode(h types.Type) bool {
	switch h.Underlying().(type) {
	case *types.Signature, *types.Interface:
		return true
	}
	return false
}

// witness names an object by a package variable that reaches it, with a path
// of at most three steps, or "".
func (p *pointsTo) witness(o string) string {
	return p.witnessDo(o, sortedKeys(p.pts))
}

// witnessPaths is one BFS from every package variable naming each reachable
// object by a path of at most three steps. One pass covers all objects, where
// witnessDo per object was O(objs * cells).
func (p *pointsTo) witnessPaths(cells []string) map[string]string {
	type step struct{ obj, path string }
	paths := map[string]string{}
	var frontier []step
	for _, v := range p.vars {
		for x := range p.pts["var:"+v] {
			if _, seen := paths[x]; !seen {
				paths[x] = v
				frontier = append(frontier, step{x, v})
			}
		}
	}
	for depth := 0; depth < 3; depth++ {
		var next []step
		for _, s := range frontier {
			for _, c := range cells {
				f, ok := strings.CutPrefix(c, s.obj+".")
				if !ok || strings.Contains(f, ".") {
					continue
				}
				seg := "." + f
				if f == "[*]" {
					seg = f
				}
				for x := range p.pts[c] {
					if _, seen := paths[x]; !seen {
						paths[x] = s.path + seg
						next = append(next, step{x, s.path + seg})
					}
				}
			}
		}
		frontier = next
	}
	return paths
}

// witnessDo is witness over a pre-sorted cell list, so expose can name many
// objects without re-sorting p.pts each time.
func (p *pointsTo) witnessDo(o string, cells []string) string {
	type step struct{ obj, path string }
	var frontier []step
	for _, v := range p.vars {
		for x := range p.pts["var:"+v] {
			if x == o {
				return v
			}
			frontier = append(frontier, step{x, v})
		}
	}
	for depth := 0; depth < 3; depth++ {
		var next []step
		for _, s := range frontier {
			for _, c := range cells {
				f, ok := strings.CutPrefix(c, s.obj+".")
				if !ok || strings.Contains(f, ".") {
					continue
				}
				seg := "." + f
				if f == "[*]" {
					seg = f
				}
				for x := range p.pts[c] {
					if x == o {
						return s.path + seg
					}
					next = append(next, step{x, s.path + seg})
				}
			}
		}
		frontier = next
	}
	return ""
}

// inOrder is what the cell holds, sorted, for reading only. A cell only ever
// gains objects, so a list as long as the set is still the set.
func (p *pointsTo) inOrder(cell string) []string {
	if got := p.sorted[cell]; len(got) != len(p.pts[cell]) {
		p.sorted[cell] = sortedKeys(p.pts[cell])
	}
	return p.sorted[cell]
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// objectsAt are the objects a path from a package variable reaches:
// "tree", "instances[*].token", "h.X".
func (p *pointsTo) objectsAt(path string) []string {
	root, rest := p.pathRoot(path)
	cur := sortedKeys(p.pts["var:"+root])
	if o, ok := strings.CutPrefix(root, "@"); ok {
		cur = []string{o} // an object bound by a type invariant
	}
	for rest != "" {
		var field string
		if strings.HasPrefix(rest, "[*]") {
			field, rest = "[*]", rest[3:]
		} else {
			rest = rest[1:]
			j := strings.IndexAny(rest, ".[")
			if j < 0 {
				j = len(rest)
			}
			field, rest = rest[:j], rest[j:]
		}
		var next []string
		for _, o := range cur {
			next = append(next, sortedKeys(p.pts[p.fieldCell(o, field)])...)
		}
		cur = next
	}
	return cur
}

// leadTo is objs and every object they lead to, what is kept hidden included.
func (p *pointsTo) leadTo(objs []string) []string {
	if p.inside == nil {
		p.inside = map[string][]string{}
		for c := range p.pts {
			if i := strings.LastIndex(c, "."); i >= 0 {
				p.inside[c[:i]] = append(p.inside[c[:i]], c)
			}
		}
	}
	todo, seen := slices.Clone(objs), map[string]bool{}
	for len(todo) > 0 {
		o := todo[0]
		if todo = todo[1:]; seen[o] {
			continue
		}
		seen[o] = true
		for _, c := range p.inside[o] {
			todo = append(todo, sortedKeys(p.pts[c])...)
		}
		if recv := p.mvRecv[o]; recv != "" {
			todo = append(todo, sortedKeys(p.pts[recv])...)
		}
	}
	return sortedKeys(seen)
}

// pathRoot splits a path after its variable or its "@object", whose name may
// hold a type, dots and brackets included: the longest known one.
func (p *pointsTo) pathRoot(path string) (root, rest string) {
	at, o := 0, ""
	if name, ok := strings.CutPrefix(path, "@"); ok {
		for k := range p.objs {
			if after, ok := strings.CutPrefix(name, k); ok && len(k) > len(o) && (after == "" || after[0] == '.' || after[0] == '[') {
				o = k
			}
		}
		at = len("@") + len(o)
	}
	if o == "" {
		if at = strings.IndexAny(path, ".["); at < 0 {
			at = len(path)
		}
	}
	return path[:at], path[at:]
}

// ---------- the walker ----------

// ptWalk generates one function's constraints.
type ptWalk struct {
	t   *translator
	p   *pointsTo
	ctx string // "" for calls from this package, "@x" for an entry called from outside
	fn  string // the cell prefix of this function's locals
	gno string // its Gno name, for "stored into ... by"
	// lost: no code gets hold of what this body panics with (caught)
	lost bool
}

// localCell is the cell of a name: a package variable or a local of fn.
func (w *ptWalk) localCell(x *gnolang.NameExpr) string {
	if x.Name == "_" || w.t.ti.isUniverse(x, "nil") || w.t.ti.isUniverse(x, "true") || w.t.ti.isUniverse(x, "false") {
		return ""
	}
	if w.t.ti.isGlobal(x.GetSpan()) {
		return "var:" + string(x.Name)
	}
	if o := w.t.ti.pkg.Scope().Lookup(string(x.Name)); o != nil && !w.t.locals[string(x.Name)] && !w.t.ti.isLocalVar(x.GetSpan()) {
		switch o.(type) {
		case *types.Var:
			return "var:" + string(x.Name)
		case *types.Const, *types.TypeName:
			return ""
		}
	}
	c := w.fn + ":" + string(x.Name)
	if typ := w.t.ti.at(x.GetSpan()); valueAgg(typ) {
		// a local struct or array value: its storage is an object of its own
		o := "lv:" + c
		if w.p.mixed[c] {
			o += "#" + typeKey(typ)
		}
		if _, ok := w.p.objs[o]; !ok {
			w.p.objs[o] = ptObj{typ: typ, site: o}
		}
		w.p.add(c, o)
	}
	return c
}

// eval is the cell holding what e may point at ("" for no object).
func (w *ptWalk) eval(e gnolang.Expr) string {
	return w.evalAs(e, false)
}

// evalAs is eval, keeping the object of a value-typed expression when it is
// being stored into an interface: boxing it there makes the object reachable.
func (w *ptWalk) evalAs(e gnolang.Expr, keep bool) string {
	if e == nil {
		return ""
	}
	p := w.p
	if p.visited != nil {
		p.visited[e]++
	}
	if w.t.ti.denotesType(e.GetSpan()) {
		return "" // a type, not a value
	}
	c := w.evalShape(e)
	p.at[e] = append(p.at[e], c)
	typ := w.t.ti.at(e.GetSpan())
	if n := namedOf(typ); n != nil && c != "" && n.Obj().Pkg() != nil && !p.own(n.Obj().Pkg()) {
		of := ownerOf(typ)
		if p.ofLib[of] == nil {
			p.ofLib[of] = map[string]bool{}
		}
		p.ofLib[of][c] = true
	}
	if typ != nil && !refType(typ) && !keep {
		return "" // a number or a string carries no object; its parts were wired above
	}
	return c
}

// intoIface: a destination whose type is an interface stores a value there.
func (w *ptWalk) intoIface(l gnolang.Expr) bool {
	typ := w.t.ti.at(l.GetSpan())
	if typ == nil {
		return false
	}
	_, ok := nonNil(typ).Underlying().(*types.Interface)
	return ok
}

// evalShape is eval by expression kind: every sub-expression is evaluated.
func (w *ptWalk) evalShape(e gnolang.Expr) string {
	p := w.p
	switch x := e.(type) {
	case *gnolang.NameExpr:
		if f, ok := w.t.ti.pkg.Scope().Lookup(string(x.Name)).(*types.Func); ok && !w.t.ti.isGlobal(x.GetSpan()) && !w.t.ti.isLocalVar(x.GetSpan()) && f != nil {
			c := p.fresh() // an own function used as a value
			p.alloc(c, "fnval:"+ident(string(x.Name)), nil)
			return c
		}
		return w.localCell(x)
	case *gnolang.BasicLitExpr, *gnolang.ConstExpr:
		return ""
	case *gnolang.SelectorExpr:
		if w.t.ti.isPackage(x.X.GetSpan()) {
			c := p.fresh()
			p.add(c, extObj) // another package's variable or function
			return c
		}
		if m := w.t.ti.methodOf(x.GetSpan(), string(x.Sel)); m != nil {
			// a method value carries its receiver, and calls its method
			c := p.fresh()
			recv := w.eval(x.X)
			p.copyTo(c, recv)
			sig, _ := m.Type().(*types.Signature)
			if sig != nil && sig.Recv() != nil && isPointer(sig.Recv().Type()) && !isPointer(w.t.ti.at(x.X.GetSpan())) {
				ref := "fref:" + w.site(x)
				p.alloc(c, ref, nil)
				w.give(ref, x.X)
			}
			if sig != nil && m.Pkg() != nil && m.Pkg() != w.t.ti.pkg && !isRealmPath(m.Pkg().Path()) {
				// a library's method runs here whenever the value is called, and owes nothing
				p.exits = append(p.exits, ptExit{c, "kept as the function value " + callText(x), false})
			}
			if sig != nil && sig.Recv() != nil && m.Pkg() == w.t.ti.pkg {
				// the value: which method, and the receiver it will be called on
				o := "fnval:" + methodName(w.t.typeNameOf(sig.Recv().Type()), string(x.Sel)) + "@" + w.site(x)
				p.alloc(c, o, nil)
				if p.mvRecv == nil {
					p.mvRecv, p.mvName = map[string]string{}, map[string]string{}
				}
				p.mvRecv[o] = recv
				p.mvName[o] = string(x.Sel)
			}
			return c
		}
		c := p.fresh()
		p.loads = append(p.loads, ptLoad{c, w.fieldBase(x), string(x.Sel), false, nil})
		return c
	case *gnolang.IndexExpr:
		c := p.fresh()
		p.loads = append(p.loads, ptLoad{c, w.eval(x.X), "[*]", false, nil})
		w.eval(x.Index)
		return c
	case *gnolang.SliceExpr:
		w.eval(x.Low)
		w.eval(x.High)
		w.eval(x.Max)
		if _, isArr := nonNil(w.t.ti.at(x.X.GetSpan())).(*types.Array); isArr {
			c, ref := p.fresh(), "fref:"+w.site(x)
			p.alloc(c, ref, nil)
			w.give(ref, x.X)
			p.copyTo(c, w.eval(x.X))
			return c
		}
		return w.eval(x.X)
	case *gnolang.StarExpr:
		// the pointee: the pointer's own objects, and the cell an &x points to
		c := p.fresh()
		px := w.eval(x.X)
		p.copyTo(c, px)
		p.loads = append(p.loads, ptLoad{c, px, "*", false, nil})
		return c
	case *gnolang.RefExpr:
		if base, field, ok := w.fieldOf(x.X); ok {
			// &b.f, &a[i]: a pointer to that field's cell, both ways
			c := p.fresh()
			ref := "fref:" + w.site(x)
			p.alloc(c, ref, nil)
			p.names(ref, w.t.ti.at(x.X.GetSpan()))
			w.give(ref, x.X)
			p.stores = append(p.stores, ptStore{base, field, p.fieldCell(ref, "*"), w.gno, false, nil, nil})
			p.loads = append(p.loads, ptLoad{p.fieldCell(ref, "*"), base, field, false, nil}, ptLoad{c, base, field, false, nil})
			return c
		}
		inner := w.eval(x.X)
		if inner == "" {
			inner = w.evalShape(x.X) // &v of a value with no pointer in it: still its object (T110)
		}
		if _, named := x.X.(*gnolang.NameExpr); !named || inner == "" {
			return inner
		}
		// &x: a pointer to x's cell, whose "*" is x itself, both ways
		c := p.fresh()
		ref := "ref:" + inner
		p.alloc(c, ref, nil)
		p.names(ref, w.t.ti.at(x.X.GetSpan()))
		p.copyTo(p.fieldCell(ref, "*"), inner)
		p.copyTo(inner, p.fieldCell(ref, "*"))
		p.copyTo(c, inner)
		return c
	case *gnolang.TypeAssertExpr:
		c := p.fresh()
		p.cellTyp[c] = w.t.ti.at(x.Type.GetSpan())
		p.copyTo(c, w.eval(x.X))
		return c
	case *gnolang.CompositeLitExpr:
		return w.composite(x)
	case *gnolang.CallExpr:
		return w.call(x, 0)
	case *gnolang.FuncLitExpr:
		// its own frame: results to "lit:<site>", out when it escapes
		lit := *w
		lit.lost = false
		lit.stmts(x.Body, "lit:"+w.site(x), &x.Type)
		c := p.fresh()
		p.alloc(c, w.site(x), w.t.ti.at(x.GetSpan()))
		if p.lits == nil {
			p.lits = map[string]bool{}
		}
		p.lits[w.site(x)] = true
		if p.litParams == nil {
			p.litParams = map[string][]string{}
		}
		for _, q := range x.Type.Params {
			p.litParams[w.site(x)] = append(p.litParams[w.site(x)], w.fn+":"+string(q.Name))
		}
		sig, _ := nonNil(w.t.ti.at(x.GetSpan())).Underlying().(*types.Signature)
		if sig != nil {
			p.typed(p.litParams[w.site(x)], sig.Params())
			p.typed(resultCells("lit:"+w.site(x), sig), sig.Results())
		}
		p.litResults[w.site(x)] = len(x.Type.Results)
		return c
	case *gnolang.BinaryExpr:
		w.eval(x.Left)
		w.eval(x.Right)
		return ""
	case *gnolang.UnaryExpr:
		return w.eval(x.X)
	case *gnolang.KeyValueExpr:
		// only inside a composite, which reads it there; met alone, it goes out
		p.copyTo(topCell, w.eval(x.Key))
		p.copyTo(topCell, w.eval(x.Value))
		c := p.fresh()
		p.add(c, extObj)
		return c
	default:
		unlisted(x, 0) // unknown takes it for anything from outside
	}
	return w.unknown(e)
}

// unknown: a shape the walker does not handle. Its operands go out, and what
// it yields is treated as anything from outside.
func (w *ptWalk) unknown(e gnolang.Expr) (c string) {
	defer goOn() // a node Transcribe itself rejects: its value is still ext
	c = w.p.fresh()
	w.p.add(c, extObj)
	gnolang.Transcribe(e, func(ns []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node,
		stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER || n == gnolang.Node(e) {
			return n, gnolang.TRANS_CONTINUE
		}
		if sub, ok := n.(gnolang.Expr); ok {
			w.p.copyTo(topCell, w.eval(sub))
			return n, gnolang.TRANS_SKIP
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return c
}

func (w *ptWalk) site(n gnolang.Node) string {
	sp, file := n.GetSpan(), strings.ReplaceAll(w.t.ti.self, ".", "_")
	if sp.Pos.Line == 0 { // a node we made: two of them are two objects
		k, ok := w.p.unseen[n]
		if !ok {
			if w.p.unseen == nil {
				w.p.unseen = map[gnolang.Node]int{}
			}
			k = len(w.p.unseen)
			w.p.unseen[n] = k
		}
		return fmt.Sprintf("%s:0:0.%d%s", file, k, w.ctx)
	}
	return fmt.Sprintf("%s:%d:%d%s", file, sp.Pos.Line, sp.Pos.Column, w.ctx)
}

func (w *ptWalk) composite(x *gnolang.CompositeLitExpr) string {
	p := w.p
	c := p.fresh()
	o := w.site(x)
	typ := litType(w.t.ti.at(x.GetSpan()))
	p.alloc(c, o, typ)
	for i, kv := range x.Elts {
		if p.visited != nil {
			p.visited[&x.Elts[i]]++
		}
		if kv.Key != nil && p.visited != nil {
			p.visited[kv.Key]++ // a field name or a key
		}
		if _, isMap := nonNil(typ).(*types.Map); isMap && kv.Key != nil {
			p.copyTo(p.fieldCell(o, "[k]"), w.eval(kv.Key)) // a map's keys are its objects too
			w.markKey(kv.Key)
		} else {
			w.eval(kv.Key)
		}
		field := "[*]"
		if st, isStruct := nonNil(typ).(*types.Struct); isStruct {
			if k, ok := kv.Key.(*gnolang.NameExpr); ok && kv.Key != nil {
				field = string(k.Name)
			} else if kv.Key == nil && i < st.NumFields() {
				field = st.Field(i).Name() // positional: the i-th declared field
			}
			if p.wired != nil && field != "[*]" {
				p.wired[&x.Elts[i]] = true
			}
		}
		p.copyTo(p.fieldCell(o, field), w.eval(kv.Value))
	}
	return c
}

// call wires a call's arguments and results, and returns its i-th result.
func (w *ptWalk) call(x *gnolang.CallExpr, i int) string {
	p := w.p
	t := w.t
	res := fmt.Sprintf("call:%s:%d", w.site(x), i)
	if sig, _ := nonNil(t.ti.at(x.Func.GetSpan())).Underlying().(*types.Signature); sig != nil && t.ti.builtin(x.Func) == "" {
		p.typed(resultCells("call:"+w.site(x), sig), sig.Results())
	}
	if p.called != nil {
		p.called[x] = true
		if p.visited != nil {
			p.visited[x]++
			p.visited[x.Func]++ // the callee: resolved here, or evaluated below as a value
		}
	}
	if t.ti.denotesType(x.Func.GetSpan()) && len(x.Args) == 1 {
		return w.eval(x.Args[0]) // a conversion
	}
	var args []string
	argNodes := x.Args
	if inner, ok := soleCall(x); ok {
		// f(g()) with g returning several values: each result is one argument
		if sig, _ := nonNil(t.ti.at(inner.Func.GetSpan())).(*types.Signature); sig != nil && sig.Results().Len() > 1 {
			for j := 0; j < sig.Results().Len(); j++ {
				args = append(args, w.call(inner, j))
			}
			argNodes = nil
		}
	}
	if argNodes != nil {
		for _, a := range x.Args {
			args = append(args, w.eval(a))
		}
	}
	if nm, ok := x.Func.(*gnolang.NameExpr); ok {
		if b, builtin := types.Universe.Lookup(t.ti.builtin(nm)).(*types.Builtin); builtin {
			switch b.Name() {
			case "append":
				w.markWired(x)
				if len(args) > 0 {
					// a fresh backing array: the first argument's contents and the new elements
					arr := w.site(x)
					p.alloc(res, arr, t.ti.at(x.GetSpan()))
					old := p.fresh()
					p.loads = append(p.loads, ptLoad{old, args[0], "[*]", false, nil})
					p.copyTo(p.fieldCell(arr, "[*]"), old)
					p.copyTo(res, args[0])
					for k, a := range args[1:] {
						if x.Varg && k == len(args)-2 {
							c := p.fresh() // s = append(s, t...): t's contents
							p.loads = append(p.loads, ptLoad{c, a, "[*]", false, nil})
							a = c
						}
						p.stores = append(p.stores, ptStore{res, "[*]", a, w.gno, false, nil, nil})
					}
				}
			case "new", "make":
				w.markWired(x)
				p.alloc(res, w.site(x), t.ti.at(x.GetSpan()))
			case "panic":
				w.markWired(x)
				if len(args) > 0 && !w.lost { // whoever recovers the panic holds it
					p.others = append(p.others, w.t.givenTypes(x)...)
					p.exits = append(p.exits, ptExit{args[0], "a panic in " + w.gno, false})
				}
			default:
				w.markWired(x) // len, cap, delete...: nothing of ours is kept
			case "copy":
				w.markWired(x)
				if len(args) == 2 {
					if len(args[0]) > 0 && len(x.Args) > 0 {
						p.alloc(args[0], w.site(x), w.t.ti.at(x.Args[0].GetSpan())) // a destination with no array yet
					}
					c := p.fresh()
					p.loads = append(p.loads, ptLoad{c, args[1], "[*]", false, nil})
					p.stores = append(p.stores, ptStore{args[0], "[*]", c, w.gno, false, nil, nil})
				}
			}
			return res
		}
		if fd := w.ownFunc(ident(string(nm.Name))); fd != nil && t.locals[string(nm.Name)] == false && !t.ti.isLocalVar(nm.GetSpan()) {
			w.bind(fd, "", args, x, res, i)
			w.markWired(x)
			return res
		}
	}
	if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) {
		if m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel)); m != nil {
			sig, _ := m.Type().(*types.Signature)
			if sig != nil && sig.Recv() != nil && !types.IsInterface(sig.Recv().Type()) {
				recv := w.eval(sel.X)
				callArgs := args
				// A method expression T.M(recv): the receiver is the first
				// call argument, not the selector's base. The base is a type.
				if t.ti.denotesType(sel.X.GetSpan()) {
					recv = ""
					if len(args) > 0 {
						recv, callArgs = args[0], args[1:]
					}
					for k := range args {
						w.markArg(x, k) // the receiver is a call argument here
					}
				}
				for _, f := range t.ti.embedPath(sel.GetSpan(), string(sel.Sel)) {
					c := p.fresh() // a promoted method: its receiver is the embedded field
					p.loads = append(p.loads, ptLoad{c, recv, f.Name(), false, nil})
					recv = c
				}
				if m.Pkg() == t.ti.pkg {
					if fd := w.ownFunc(methodName(t.typeNameOf(sig.Recv().Type()), string(sel.Sel))); fd != nil {
						w.bind(fd, recv, callArgs, x, res, i)
						w.markWired(x)
						return res
					}
				} else if m.Pkg() != nil && !isRealmPath(m.Pkg().Path()) {
					w.libCall(x, m, append([]string{recv}, callArgs...))
					gives, inside := t.mayReturn(m, -1, i)
					if t.mayWrap(m, i) {
						w.library(m, callArgs, res, x, i, recv)
					} else {
						w.library(m, callArgs, res, x, i)
					}
					w.markWired(x)
					// what it is handed goes into the receiver, and its contents come back;
					// without an assumed contract (whose frame bounds what it writes) the
					// receiver is one more argument: stored into any other's contents, returned
					known := t.assumedLib[methodName(t.typeNameOf(sig.Recv().Type()), string(sel.Sel))] ||
						t.assumedLib[methodName(t.typeNameOf(sig.Recv().Type()), string(sel.Sel))+"_g"]
					for _, a := range callArgs {
						if a != "" && recv != "" && known {
							p.stores = append(p.stores, ptStore{recv, "[*]", a, w.gno, true, nil, nil})
						}
					}
					if gives {
						c := p.fresh()
						p.loads = append(p.loads, ptLoad{c, recv, "[*]", false, nil})
						p.copyTo(res, c)
					}
					// a function it returns may hold that address, which no type shows
					heldByFunc := inside && isPointer(sig.Recv().Type()) && i < sig.Results().Len() && typeReaches(sig.Results().At(i).Type(), nil, isFuncType)
					if (givesReceiver(sig) || heldByFunc) && !isPointer(t.ti.at(sel.X.GetSpan())) {
						ref := "fref:" + w.site(x)
						p.alloc(res, ref, nil)
						w.give(ref, sel.X)
					}
					w.throws(m, recv, callArgs)
					if !known {
						if gives {
							p.copyTo(res, w.deep(recv))
						}
						w.mix(m, recv, callArgs, x)
					}
					w.callbacks(x, recv, callArgs, !known, m, res, i)
					return res
				}
			}
		}
	}
	if t.handsOver(x) == "" {
		if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && t.ti.isPackage(sel.X.GetSpan()) {
			f := t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel))
			w.libCall(x, f, args)
			w.library(f, args, res, x, i) // keeps nothing past init
			if f != nil {
				w.throws(f, "", args)
				w.mix(f, "", args, x)
			}
			w.markWired(x)
			w.callbacks(x, "", args, true, f, res, i)
			return res
		}
	}
	// a realm's function, a dynamic call, or a callee not resolved: out
	how := "handed to " + t.handsOver(x)
	if how == "handed to " {
		how = "handed to " + callText(x.Func)
	}
	ex := "exit:" + w.site(x)
	for k, a := range args {
		p.copyTo(ex, a)
		w.markArg(x, k)
		if k < len(x.Args) && p.wired != nil {
			p.wired[x.Args[k]] = true // a callback handed out: whoever holds it calls it
		}
	}
	p.exits = append(p.exits, ptExit{ex, how, false})
	if t.sendsCoins(x) {
		p.toBank[ex] = true
	}
	p.others = append(p.others, w.t.givenTypes(x)...)
	w.markWired(x)
	if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) {
		if m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel)); m != nil {
			if sig, _ := m.Type().(*types.Signature); sig != nil && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
				// an interface call: any own method of that name may run, bound as a call
				recv := w.eval(sel.X)
				callArgs := args
				if t.ti.denotesType(sel.X.GetSpan()) {
					recv = ""
					if len(args) > 0 {
						recv, callArgs = args[0], args[1:]
					}
					for k := range args {
						w.markArg(x, k)
					}
				}
				for _, fd := range w.ownMethodsNamed(string(sel.Sel)) {
					w.bind(fd, recv, callArgs, x, res, i)
				}
				// a /p/ object behind it: the library rule with no contract
				lib := p.fresh()
				p.ifaces = append(p.ifaces, ptIface{x, recv, callArgs, res, lib})
				for _, lm := range t.libMethods(m) {
					if t.mayWrap(lm.fn, i) {
						w.library(lm.fn, callArgs, res, x, i, lib)
					} else {
						w.library(lm.fn, callArgs, res, x, i)
					}
					w.throws(lm.fn, recv, callArgs)
					w.mix(lm.fn, recv, callArgs, x)
					w.callbacks(x, lib, w.when(lib, callArgs), true, lm.fn, res, i)
				}
			}
		}
	}
	if _, isSel := x.Func.(*gnolang.SelectorExpr); !isSel || t.ti.methodOf(x.Func.GetSpan(), calleeName(x.Func)) == nil {
		// a function value: whatever literal or function it holds returns here
		lib := p.fresh() // or the code of one a library made, with what that holds
		p.callvals = append(p.callvals, ptCallVal{w.eval(x.Func), res, i, args, lib})
		shown, made := w.when(lib, args), p.fresh()
		w.library(nil, shown, made, x, i, lib)
		w.callbacks(x, lib, shown, true, nil, made, i)
		p.whens = append(p.whens, ptWhen{lib, res, made})
		w.gives(x, nil, append([]string{w.eval(x.Func)}, args...))
	} else if sel := x.Func.(*gnolang.SelectorExpr); len(t.libMethods(t.ti.methodOf(sel.GetSpan(), string(sel.Sel)))) > 0 {
		w.gives(x, nil, append([]string{w.eval(sel.X)}, args...))
	}
	if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) {
		w.eval(sel.X) // an interface's receiver runs its own type's code: not handed out
	}
	p.add(res, extObj)
	return res
}

// when is cells, each empty until the cell lib holds something.
func (w *ptWalk) when(lib string, cells []string) (out []string) {
	for _, c := range cells {
		d := ""
		if c != "" {
			d = w.p.fresh()
			w.p.whens = append(w.p.whens, ptWhen{lib, d, c})
		}
		out = append(out, d)
	}
	return out
}

// libCall notes the call x of the library function fn, nil when it is not
// known, with args, a method's receiver first.
func (w *ptWalk) libCall(x *gnolang.CallExpr, fn *types.Func, args []string) {
	w.gives(x, fn, args)
	l := ptLib{all: args, how: callText(x.Func), given: w.t.givenTypes(x)}
	for i, a := range args {
		if fn == nil {
			l.cells, l.typs = append(l.cells, a), append(l.typs, nil)
			continue
		}
		sig := fn.Type().(*types.Signature)
		v := sig.Recv()
		if v != nil {
			i--
		}
		if n := sig.Params().Len(); i >= 0 {
			if n == 0 {
				continue
			}
			v = sig.Params().At(min(i, n-1))
		}
		if w.t.lendsToCode(fn, i) {
			l.cells, l.typs = append(l.cells, a), append(l.typs, v.Type())
		}
	}
	w.p.libs = append(w.p.libs, l)
}

// library: what the i-th result of the /p/ function f, nil when it is not known,
// may be: a new object, or what an argument that its code returns leads to. What
// it stores where is mix's part; code not known may store any argument in another.
func (w *ptWalk) library(f *types.Func, args []string, res string, x *gnolang.CallExpr, i int, around ...string) {
	p := w.p
	for k := range args {
		w.markArg(x, k)
	}
	o := w.site(x)
	back, self := around, []string{}
	for k, a := range args {
		if a == "" {
			continue
		}
		is, inside := w.t.mayReturn(f, k, i)
		if is {
			self = append(self, a)
		}
		if inside {
			back = append(back, a)
		}
	}
	p.alloc(res, o, w.t.ti.at(x.GetSpan()))
	made := &writeKinds{any: true}
	if f != nil {
		made = w.t.movesOf(f)
	}
	if len(back) > 0 && (made == nil || made.any || made.made) {
		p.hide("in:"+o, p.fieldCell(o, "[*]"), made)
	}
	own := ""
	if leadsOn(w.t.ti.at(x.GetSpan()), i) {
		own = w.madeIn(f, x)
		p.add(p.fieldCell(o, "[*]"), own)
	}
	for _, a := range back {
		d := w.deep(a)
		if slices.Contains(self, a) {
			p.copyTo(res, d)
		}
		for _, made := range []string{o, own} { // a constructor may keep what it is handed
			if made != "" {
				p.copyTo(p.fieldCell(made, "[*]"), d)
				p.copyTo(p.fieldCell(made, "[k]"), d)
			}
		}
	}
	if f != nil {
		return
	}
	for i, a := range args {
		for j, b := range args {
			if a != "" && b != "" && i != j && a != b {
				p.stores = append(p.stores, ptStore{a, "[*]", b, w.gno, true, nil, nil})
			}
		}
	}
}

// madeIn is the object that stands for all the library function f, called at x,
// made inside, "" when that is nothing: a later call may store in it.
func (w *ptWalk) madeIn(f *types.Func, x *gnolang.CallExpr) string {
	inner := &writeKinds{any: true}
	if f != nil {
		if k := w.t.makesOf(f); k.none() {
			return ""
		} else if k != nil {
			inner = k
		}
	}
	own := "own:" + w.site(x)
	w.p.alloc(w.p.fieldCell(own, "[*]"), own, nil)
	w.p.hidden[own] = w.p.hidden[own].with(inner)
	return own
}

// leadsOn: the i-th result, of a call of type typ, leads to memory that holds references.
func leadsOn(typ types.Type, i int) bool {
	if tup, ok := typ.(*types.Tuple); ok {
		if i >= tup.Len() {
			return false
		}
		typ = tup.At(i).Type()
	}
	if typ == nil {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Pointer:
		return refType(u.Elem())
	case *types.Slice:
		return refType(u.Elem())
	case *types.Map:
		return refType(u.Elem()) || refType(u.Key())
	}
	return refType(typ)
}

func (w *ptWalk) ownFunc(name string) *gnolang.FuncDecl {
	return w.t.ptFuncs[name]
}

// bind: arguments to the callee's parameter cells, its i-th result back.
func (w *ptWalk) bind(fd *gnolang.FuncDecl, recv string, args []string, x *gnolang.CallExpr, res string, i int) {
	p := w.p
	callee := "fn:" + w.t.declName(fd)
	if fd.IsMethod && fd.Recv.Name != "" {
		p.copyTo(callee+":"+string(fd.Recv.Name), recv)
	}
	ps := fd.Type.Params
	variadic := false
	if len(ps) > 0 {
		if st, ok := ps[len(ps)-1].Type.(*gnolang.SliceTypeExpr); ok && st.Vrd {
			variadic = true
		}
	}
	for k, a := range args {
		if len(ps) == 0 {
			break
		}
		j := min(k, len(ps)-1)
		cell := callee + ":" + string(ps[j].Name)
		w.markArg(x, k)
		if variadic && j == len(ps)-1 && !x.Varg {
			// the variadic parameter is a fresh slice holding every extra argument
			o := "va:" + w.site(x)
			p.alloc(cell, o, nil)
			p.copyTo(p.fieldCell(o, "[*]"), a)
			continue
		}
		p.copyTo(cell, a)
	}
	for j := 0; j < max(len(fd.Type.Results), 1); j++ {
		p.copyTo(fmt.Sprintf("call:%s:%d", w.site(x), j), fmt.Sprintf("%s:result:%d", callee, j))
	}
}

// assign wires lhs := rhs: a name gets it, a field or element is a store.
func (w *ptWalk) assign(l gnolang.Expr, src string) {
	p := w.p
	if p.visited != nil && l != nil {
		p.visited[l]++ // a target: written here, not read
	}
	switch x := l.(type) {
	case *gnolang.NameExpr:
		p.copyTo(w.localCell(x), src)
	case *gnolang.SelectorExpr:
		if w.t.ti.isPackage(x.X.GetSpan()) {
			p.copyTo(topCell, src)
			return
		}
		p.stores = append(p.stores, ptStore{w.fieldBase(x), string(x.Sel), src, w.gno, false, nil, nil})
	case *gnolang.IndexExpr:
		base := w.eval(x.X)
		key := w.eval(x.Index)
		if _, isMap := nonNil(w.t.ti.at(x.X.GetSpan())).Underlying().(*types.Map); isMap {
			p.stores = append(p.stores, ptStore{base, "[k]", key, w.gno, false, nil, nil})
			w.markKey(x.Index)
		}
		p.stores = append(p.stores, ptStore{base, "[*]", src, w.gno, false, nil, nil})
	case *gnolang.StarExpr:
		px := w.eval(x.X)
		p.copyTo(px, src)                                                          // the pointee is the pointer's object
		p.stores = append(p.stores, ptStore{px, "*", src, w.gno, false, nil, nil}) // or the cell an &x points to
		w.copyParts(px, src, w.t.ti.at(x.GetSpan()))
	default:
		p.copyTo(topCell, src)
	}
}

// copyParts: `*p = v` for a struct or array v changes the object itself, so
// its other names see what v's parts hold too.
func (w *ptWalk) copyParts(px, src string, typ types.Type) {
	if typ == nil || px == "" || src == "" {
		return
	}
	part := func(field string) {
		c := w.p.fresh()
		w.p.loads = append(w.p.loads, ptLoad{c, src, field, false, nil})
		w.p.stores = append(w.p.stores, ptStore{px, field, c, w.gno, false, nil, nil})
	}
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			if f := u.Field(i); refType(f.Type()) || valueAgg(f.Type()) {
				part(f.Name())
			}
		}
	case *types.Array:
		part("[*]")
	}
}

// stmts walks fd's body (literals included, each with its own results).
func (w *ptWalk) stmts(body gnolang.Body, results string, ft *gnolang.FuncTypeExpr) {
	// named results reach the result cells on any return, bare or deferred
	if ft != nil {
		for j, r := range ft.Results {
			if r.Name != "" && r.Name != "_" {
				w.p.copyTo(fmt.Sprintf("%s:%d", results, j), w.fn+":"+string(r.Name))
			}
		}
	}
	gnolang.Transcribe(&gnolang.BlockStmt{Body: body}, func(ns []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER || n == nil {
			return n, gnolang.TRANS_CONTINUE
		}
		switch ptStmtKind(n) {
		case "container":
			if sw, ok := n.(*gnolang.SwitchStmt); ok && sw.IsTypeSwitch && sw.VarName != "" {
				w.p.copyTo(w.fn+":"+string(sw.VarName), w.eval(sw.X)) // the switched value, typed
			}
			return n, gnolang.TRANS_CONTINUE
		case "top":
			w.toTop(n) // a statement the walker does not model: its operands go out
			return n, gnolang.TRANS_SKIP
		}
		switch x := n.(type) {
		case *gnolang.AssignStmt:
			if x.Op != gnolang.ASSIGN && x.Op != gnolang.DEFINE {
				// `m[k] op= v` reads and writes the element, so its key is a
				// key cell exactly like a plain store's (T325).
				for _, l := range x.Lhs {
					if w.p.visited != nil {
						w.p.visited[l]++
					}
					if ix, ok := l.(*gnolang.IndexExpr); ok {
						base := w.eval(ix.X)
						key := w.eval(ix.Index)
						if _, isMap := nonNil(w.t.ti.at(ix.X.GetSpan())).Underlying().(*types.Map); isMap {
							w.p.stores = append(w.p.stores, ptStore{base, "[k]", key, w.gno, false, nil, nil})
							w.markKey(ix.Index)
						}
					} else {
						w.eval(l)
					}
				}
				for _, r := range x.Rhs {
					w.eval(r)
					if len(x.Lhs) == 1 {
						if ix, ok := x.Lhs[0].(*gnolang.IndexExpr); ok {
							w.p.stores = append(w.p.stores, ptStore{w.eval(ix.X), "[*]", w.eval(r), w.gno, false, nil, nil})
						}
					}
				}
				return n, gnolang.TRANS_SKIP
			}
			w.assignAll(x.Lhs, x.Rhs)
			return n, gnolang.TRANS_SKIP
		case *gnolang.IncDecStmt: // m[x]++ makes x a key
			w.assign(x.X, "")
			return n, gnolang.TRANS_SKIP
		case *gnolang.ValueDecl:
			var ls []gnolang.Expr
			for i := range x.NameExprs {
				ls = append(ls, &x.NameExprs[i])
			}
			if len(x.Values) == 0 {
				for _, l := range ls {
					w.p.alloc(w.eval(l), w.site(l), w.t.ti.at(l.GetSpan())) // a zero value of its own
				}
			}
			w.assignAllInto(x.Type, ls, x.Values)
			return n, gnolang.TRANS_SKIP
		case *gnolang.RangeStmt:
			c, k := w.p.fresh(), w.p.fresh()
			xs := w.eval(x.X)
			w.p.loads = append(w.p.loads, ptLoad{c, xs, "[*]", false, nil}, ptLoad{k, xs, "[k]", false, nil})
			if x.Value != nil {
				w.assign(x.Value, c)
			}
			if x.Key != nil {
				w.assign(x.Key, k) // a map's key; an index or a rune carries nothing
			}
			w.stmts(x.Body, results, nil)
			return n, gnolang.TRANS_SKIP
		case *gnolang.ReturnStmt:
			if len(x.Results) == 1 && results != "" {
				if call, ok := x.Results[0].(*gnolang.CallExpr); ok {
					if sig, _ := nonNil(w.t.ti.at(call.Func.GetSpan())).(*types.Signature); sig != nil && sig.Results().Len() > 1 {
						for j := 0; j < sig.Results().Len(); j++ {
							w.p.copyTo(fmt.Sprintf("%s:%d", results, j), w.call(call, j))
						}
						return n, gnolang.TRANS_SKIP
					}
				}
			}
			for j, r := range x.Results {
				w.p.copyTo(fmt.Sprintf("%s:%d", results, j), w.eval(r))
			}
			return n, gnolang.TRANS_SKIP
		case gnolang.Expr:
			w.eval(x) // a call statement, a condition: its calls are wired
			return n, gnolang.TRANS_SKIP
		default:
			unlisted(n, kAny) // ptStmtKind keeps every other kind from here
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// assignAll: one value per target, or one call's results spread over them.
func (w *ptWalk) assignAll(ls, rs []gnolang.Expr) {
	if len(ls) == len(rs) {
		for i := range ls {
			w.assign(ls[i], w.evalAs(rs[i], w.intoIface(ls[i])))
		}
		return
	}
	if len(rs) == 1 {
		if call, ok := rs[0].(*gnolang.CallExpr); ok {
			for i, l := range ls {
				w.assign(l, w.call(call, i))
			}
			return
		}
		src := w.eval(rs[0]) // v, ok := m[k] / x.(T)
		for _, l := range ls {
			w.assign(l, src)
		}
	}
}

// assignAllInto is assignAll for a declaration: the declared type (when it
// is an interface) boxes a value-typed initializer, so keep its object.
func (w *ptWalk) assignAllInto(declType gnolang.Expr, ls, rs []gnolang.Expr) {
	if len(ls) == len(rs) && w.declIface(declType) {
		for i := range ls {
			w.assign(ls[i], w.evalAs(rs[i], true))
		}
		return
	}
	w.assignAll(ls, rs)
}

// declIface: the declared type of a var is an interface type.
func (w *ptWalk) declIface(declType gnolang.Expr) bool {
	if declType == nil || w.t.ti == nil {
		return false
	}
	typ := w.t.ti.at(declType.GetSpan())
	if typ == nil {
		if obj := w.t.ti.objectAt(declType.GetSpan()); obj != nil {
			typ = obj.Type()
		}
	}
	if typ == nil {
		return false
	}
	_, ok := nonNil(typ).Underlying().(*types.Interface)
	return ok
}

// readable: a holder of o can reach its field f: any field or content of a
// /p/ or unnamed object, only an exported field of the realm's own struct
// (its methods are the realm's code, and their results are exits).
func (p *pointsTo) readable(o, f string) bool {
	typ := p.objs[o].typ
	if f == "[*]" || f == "[k]" || typ == nil || isExt(o) && !p.ownStruct(typ) {
		return true
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj().Pkg() != nil && p.own != nil && p.own(n.Obj().Pkg()) {
		st, _ := n.Underlying().(*types.Struct)
		for i := 0; st != nil && i < st.NumFields(); i++ {
			if st.Field(i).Name() == f && st.Field(i).Embedded() {
				return true // its exported fields and methods are promoted
			}
		}
		return token.IsExported(f)
	}
	return true
}

// ownTyped: the object is of a struct type this package declares.
func (p *pointsTo) ownTyped(o string) bool {
	typ := p.objs[o].typ
	if typ == nil || p.own == nil {
		return false
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	return ok && n.Obj().Pkg() != nil && p.own(n.Obj().Pkg())
}

// exportedFields are the cells /p/ code can write in an object of the realm's
// own type: its exported fields (it runs under the realm's context, §4), or
// the contents of an own slice or map type; never an unexported field.
func (p *pointsTo) exportedFields(o string) []string {
	closed := p.closed(o)
	typ := p.objs[o].typ
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return []string{"[*]", "[k]"}
	}
	var out []string
	for i := 0; i < st.NumFields(); i++ {
		if f := st.Field(i); !closed && f.Exported() || closed && f.Embedded() {
			out = append(out, f.Name())
		}
	}
	return out
}

// closed: o is a struct of a type of ours that /p/ code has no type for. It
// cannot select its fields; it reaches the embedded ones by their methods.
func (p *pointsTo) closed(o string) bool {
	if !p.ownTyped(o) {
		return false
	}
	typ := p.objs[o].typ
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	_, ok := typeUnder(typ).(*types.Struct)
	return ok && !p.libForm(typ)
}

// libForm: a type of another package has the form of typ, so a pointer to one
// converts to a pointer to the other.
func (p *pointsTo) libForm(typ types.Type) bool {
	return slices.ContainsFunc(p.named, func(m *types.Named) bool {
		return m.Obj().Pkg() != p.pkg && types.IdenticalIgnoreTags(m.Underlying(), typ.Underlying())
	})
}

// libFields are the cells /p/ code can read in o: its contents and every field
// it can name.
func (p *pointsTo) libFields(o string) []string {
	if p.closed(o) {
		return p.exportedFields(o)
	}
	out := []string{"[*]"}
	typ := p.objs[o].typ
	if p.mayBeMap(o) {
		out = append(out, "[k]")
	}
	if typ == nil {
		return out
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	st, ok := typ.Underlying().(*types.Struct)
	for i := 0; ok && i < st.NumFields(); i++ {
		if f := st.Field(i); f.Exported() || !p.ownTyped(o) {
			out = append(out, f.Name())
		}
	}
	return out
}

func (p *pointsTo) mayBeMap(o string) bool {
	typ := p.objs[o].typ
	if typ == nil {
		return true
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	_, ok := typ.Underlying().(*types.Map)
	return ok || types.IsInterface(typ)
}

// deep is a cell for all /p/ code reaches from a: a, its contents, theirs. It is
// for reading: all who ask about a share it.
func (w *ptWalk) deep(a string) string {
	if d := w.p.deeps[a]; d != "" {
		return d
	}
	d := w.p.fresh()
	w.p.deeps[a] = d
	w.p.copyTo(d, a)
	w.p.loads = append(w.p.loads, ptLoad{d, d, "[*]", true, nil})
	return d
}

// hide adds to cell the object o that stands for all those /p/ code made around
// what cell holds; into is the types of the memory it stores such things in.
func (p *pointsTo) hide(o, cell string, into *writeKinds) {
	p.alloc(cell, o, nil)
	p.hidden[o] = p.hidden[o].with(into) // there may be two callees at one call
	p.copyTo(p.fieldCell(o, "[*]"), cell)
	p.copyTo(p.fieldCell(o, "[k]"), cell)
}

// madeByLib: /p/ code may have made an object of type typ that leads to memory
// of the types into. It cannot name a type of ours, but one of the same form.
func (p *pointsTo) madeByLib(typ types.Type, into *writeKinds) bool {
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj().Pkg() == p.pkg && !types.IsInterface(n) && !p.libForm(n) {
		return false
	}
	if into.exact {
		return into.has(typ)
	}
	return into.leads(typ)
}

// throws: what f, /p/ code, may panic with leaves with that panic.
func (w *ptWalk) throws(f *types.Func, recv string, args []string) {
	if w.lost {
		return
	}
	for i, a := range append([]string{recv}, args...) {
		if a != "" && w.t.mayThrow(f, i-1) {
			w.p.exits = append(w.p.exits, ptExit{w.deep(a), "a panic in " + f.FullName(), false})
		}
	}
}

// mix: f, /p/ code, may store anything it reaches from what it is handed into
// any memory it reaches of a type it stores references in.
func (w *ptWalk) mix(f *types.Func, recv string, args []string, x *gnolang.CallExpr) {
	moves := w.t.movesOf(f)
	if moves.none() {
		return
	}
	all, into := w.p.fresh(), w.p.fresh()
	add := func(a string, typ types.Type) {
		if a == "" {
			return
		}
		w.p.copyTo(all, w.deep(a))
		if moves.leads(typ) {
			w.p.copyTo(into, a)
		}
	}
	sig := f.Type().(*types.Signature)
	if sig.Recv() != nil {
		add(recv, sig.Recv().Type())
	}
	for i, a := range args {
		var typ types.Type
		if n := sig.Params().Len(); i < n-1 || i < n && !sig.Variadic() {
			typ = sig.Params().At(i).Type()
		}
		add(a, typ)
	}
	if moves == nil || moves.made || moves.any {
		around := w.p.fresh()
		w.p.hide("new:"+w.site(x), all, moves)
		w.p.add(around, "new:"+w.site(x))
		for _, f := range []string{"[*]", "[k]"} {
			w.p.stores = append(w.p.stores, ptStore{into, f, around, w.gno, true, nil, moves})
		}
	}
	w.p.loads = append(w.p.loads, ptLoad{into, into, "[*]", true, moves})
	for _, f := range []string{"[*]", "[k]"} {
		w.p.stores = append(w.p.stores, ptStore{into, f, all, w.gno, true, moves, nil})
	}
}

// ptCallVal: a call through the function value in fn; its i-th result is res.
type ptCallVal struct {
	fn, res string
	i       int
	args    []string // its arguments: into the held callee's parameters (T110)
	lib     string   // the function values in fn that a library made
}

// ptCode adds to dst the functions in src that code of this form may run, and
// the methods of our values there.
type ptCode struct {
	dst, src string
	runs     *ourRuns
}

// ptWhen copies src to dst once the cell when holds anything.
type ptWhen struct{ when, dst, src string }

// fieldBase is the cell of the object a field selector reads, through the
// embedded fields a promoted field is reached by.
func (w *ptWalk) fieldBase(x *gnolang.SelectorExpr) string {
	base := w.eval(x.X)
	for _, f := range w.t.ti.embedPath(x.GetSpan(), string(x.Sel)) {
		c := w.p.fresh()
		w.p.loads = append(w.p.loads, ptLoad{c, base, f.Name(), false, nil})
		base = c
	}
	return base
}

// fieldOf: e is a field or element read, as its object's cell and field.
func (w *ptWalk) fieldOf(e gnolang.Expr) (string, string, bool) {
	if w.p.visited != nil {
		w.p.visited[e]++ // read through its field's cell here
	}
	switch x := e.(type) {
	case *gnolang.SelectorExpr:
		if w.t.ti.isPackage(x.X.GetSpan()) || w.t.ti.methodOf(x.GetSpan(), string(x.Sel)) != nil {
			return "", "", false
		}
		return w.fieldBase(x), string(x.Sel), true
	case *gnolang.IndexExpr:
		w.eval(x.Index)
		return w.eval(x.X), "[*]", true
	case *gnolang.NameExpr, *gnolang.CompositeLitExpr, *gnolang.StarExpr: // the caller takes the object itself
	default:
		unlisted(x, kValue) // only what has an address
	}
	return "", "", false
}

// toTop sends every sub-expression of n out.
func (w *ptWalk) toTop(n gnolang.Node) {
	defer goOn()
	gnolang.Transcribe(n, func(ns []gnolang.Node, _ gnolang.TransField, _ int, c gnolang.Node,
		stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER || c == n {
			return c, gnolang.TRANS_CONTINUE
		}
		if sub, ok := c.(gnolang.Expr); ok {
			w.p.copyTo(topCell, w.eval(sub))
			return c, gnolang.TRANS_SKIP
		}
		return c, gnolang.TRANS_CONTINUE
	})
}

// ptStmtKind classifies a statement for the walker: "modeled" (a case below),
// "container" (its children are walked: every expression in it is evaluated),
// or "top" (anything else: its operands go out).
func ptStmtKind(n gnolang.Node) string {
	switch n.(type) {
	case *gnolang.AssignStmt, *gnolang.IncDecStmt, *gnolang.ValueDecl, *gnolang.RangeStmt, *gnolang.ReturnStmt:
		return "modeled"
	case *gnolang.BlockStmt, *gnolang.BranchStmt, *gnolang.DeclStmt, *gnolang.DeferStmt, *gnolang.EmptyStmt,
		*gnolang.ExprStmt, *gnolang.ForStmt, *gnolang.IfStmt, *gnolang.IfCaseStmt,
		*gnolang.SwitchStmt, *gnolang.SwitchClauseStmt, *gnolang.TypeDecl:
		return "container"
	case gnolang.Expr:
		return "modeled"
	default:
		unlisted(n, 0) // top: its operands go out
	}
	return "top"
}

// ptExprKinds are the expression kinds eval models; any other goes out.
var ptExprKinds = []gnolang.Expr{&gnolang.NameExpr{}, &gnolang.BasicLitExpr{}, &gnolang.ConstExpr{},
	&gnolang.SelectorExpr{}, &gnolang.IndexExpr{}, &gnolang.SliceExpr{}, &gnolang.StarExpr{}, &gnolang.RefExpr{},
	&gnolang.TypeAssertExpr{}, &gnolang.CompositeLitExpr{}, &gnolang.CallExpr{}, &gnolang.FuncLitExpr{},
	&gnolang.BinaryExpr{}, &gnolang.UnaryExpr{}}

// ptDebug turns on the walker's visit counts (the completeness test).
var ptDebug bool

// ptCallback: a callback handed to a library call: what is shown to it.
type ptCallback struct {
	fn    string   // the cell holding the callback value
	shown []string // cells whose objects reach its parameters
	back  []string // cells its results are stored into the contents of (a call with no contract)
	res   []string // cells its results reach through the call's own result
	fnGno string
	known bool // shown holds all the caller can hand it, but for memory without references
}

// soleCall: the call's one argument is itself a call.
func soleCall(x *gnolang.CallExpr) (*gnolang.CallExpr, bool) {
	if len(x.Args) != 1 {
		return nil, false
	}
	c, ok := x.Args[0].(*gnolang.CallExpr)
	return c, ok
}

func (w *ptWalk) markWired(x *gnolang.CallExpr) {
	if w.p.wired != nil {
		w.p.wired[x] = true
	}
}

func (w *ptWalk) markArg(x *gnolang.CallExpr, k int) {
	if w.p.argWired != nil {
		w.p.argWired[fmt.Sprintf("%p#%d", x, k)] = true
	}
}

func (w *ptWalk) markKey(e gnolang.Expr) {
	if w.p.wired != nil {
		w.p.wired[e] = true
	}
}

// ownMethodsNamed are every method of this package with that name: an
// interface call may run any of them.
func (w *ptWalk) ownMethodsNamed(name string) []*gnolang.FuncDecl {
	var out []*gnolang.FuncDecl
	for _, k := range sortedKeys(w.t.ptFuncs) {
		if fd := w.t.ptFuncs[k]; fd.IsMethod && string(fd.Name) == name {
			out = append(out, fd)
		}
	}
	return out
}

// callbacks: each function of ours that a library call can get at, in what it is
// handed or in what it kept before, may be shown all the call can get at, or a
// new value around that; with no contract its results may be stored back.
func (w *ptWalk) callbacks(x *gnolang.CallExpr, recv string, args []string, back bool, f *types.Func, res string, i int) {
	runs := w.t.runsOurs(f)
	for k, a := range x.Args {
		if _, fn := nonNil(w.t.ti.at(a.GetSpan())).Underlying().(*types.Signature); fn && k < len(args) && w.p.wired != nil {
			w.p.wired[a] = true
		}
	}
	if runs.none() {
		return
	}
	p, all, fns, shown := w.p, w.p.fresh(), w.p.fresh(), w.p.fresh()
	p.codes = append(p.codes, ptCode{fns, all, runs})
	p.whens = append(p.whens, ptWhen{fns, shown, all})
	for _, a := range append([]string{recv}, args...) {
		if a != "" {
			p.copyTo(all, w.deep(a))
		}
	}
	typs := make([]types.Type, 0, len(x.Args)+1)
	if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && recv != "" {
		typs = append(typs, w.t.ti.at(sel.X.GetSpan()))
	}
	for _, a := range x.Args {
		typs = append(typs, w.t.ti.at(a.GetSpan()))
	}
	for _, typ := range typs { // and the methods of our own types it can call
		for _, name := range w.t.ownMethodsIn(typ) {
			if runs.method(name) {
				p.add(fns, "fnval:"+name)
			}
		}
	}
	if own := w.madeIn(f, x); own != "" {
		p.add(shown, own)
	}
	if made := w.t.boxesOf(f); !made.none() {
		p.hide("shown:"+w.site(x), shown, made)
	}
	var into []string
	if back {
		into = append(into, recv)
		into = append(into, args...)
	}
	var results []string // cells the call's result is, or leads to
	for k := -1; k < len(args); k++ {
		is, inside := w.t.mayReturn(f, k, i)
		if is && len(results) == 0 {
			results = append(results, res)
		}
		if inside {
			results = append(results, w.p.fieldCell(w.site(x), "[*]"))
			break
		}
	}
	given := w.p.fresh() // what one of ours returns, the library may hand to the next
	p.copyTo(shown, w.deep(given))
	results = append(results, given)
	p.callbacks = append(p.callbacks, ptCallback{fns, []string{shown}, into, results, w.gno, f != nil && w.t.makesOf(f) != nil})
}

// methodNames are the methods of our type n or a pointer to it, promoted ones too.
func (t *translator) methodNames(n *types.Named) (out []string) {
	ms := types.NewMethodSet(types.NewPointer(n))
	for i := range ms.Len() {
		sig := ms.At(i).Obj().Type().(*types.Signature)
		if name := methodName(t.typeNameOf(sig.Recv().Type()), ms.At(i).Obj().Name()); t.ptFuncs[name] != nil {
			out = append(out, name)
		}
	}
	return out
}

// ownMethodsIn are the methods of this package's types that a holder of a value
// of type typ can call through an interface. An interface may hold any of our
// types that has its methods, also one with no memory, which is no object here.
func (t *translator) ownMethodsIn(typ types.Type) (out []string) {
	seen := map[*types.Named]bool{}
	add := func(n *types.Named) {
		if n.Obj().Pkg() != t.ti.pkg || types.IsInterface(n) || seen[n] {
			return
		}
		seen[n] = true
		for _, name := range t.pt.methods(n) {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	typeReaches(typ, nil, func(h types.Type) bool {
		if n, ok := types.Unalias(h).(*types.Named); ok {
			add(n)
		}
		if it, ok := h.Underlying().(*types.Interface); ok {
			for _, n := range t.pt.named {
				if types.Implements(types.NewPointer(n), it) {
					add(n)
				}
			}
		}
		return false
	})
	return out
}

// givenBack are the types of what a holder of a value of type typ gets by
// calling the functions and interface methods in it.
func givenBack(typ types.Type) (out []types.Type) {
	typeReaches(typ, nil, func(h types.Type) bool {
		switch u := h.Underlying().(type) {
		case *types.Signature:
			out = append(out, tupleTypes(u.Results())...)
		case *types.Interface:
			for i := range u.NumMethods() {
				out = append(out, tupleTypes(u.Method(i).Type().(*types.Signature).Results())...)
			}
		}
		return false
	})
	return out
}

func tupleTypes(tup *types.Tuple) (out []types.Type) {
	for i := range tup.Len() {
		out = append(out, tup.At(i).Type())
	}
	return out
}

// givenTypes are the types of what the call x gives its callee.
func (t *translator) givenTypes(x *gnolang.CallExpr) []types.Type {
	args := x.Args
	if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) {
		args = append(gnolang.Exprs{sel.X}, args...)
	}
	out := make([]types.Type, len(args))
	for i, a := range args {
		if out[i] = t.ti.at(a.GetSpan()); out[i] == nil {
			out[i] = types.Universe.Lookup("any").Type() // not known: it may hold anything
		}
	}
	return out
}

// ptIface: a call through an interface; a /p/ object behind it runs library code.
type ptIface struct {
	call *gnolang.CallExpr
	recv string
	args []string
	res  string
	lib  string // its receivers of /p/ types
}

// heldParams are the parameter cells, in argument order, of the literal,
// function or method a value object o holds (a method expression's receiver first).
func (p *pointsTo) heldParams(o string) []string {
	if p.lits[o] {
		return p.litParams[o]
	}
	fd := p.funcs[fnvalName(o)]
	if !strings.HasPrefix(o, "fnval:") || fd == nil {
		return nil
	}
	var out []string
	if recv, mv := p.mvRecv[o]; mv && recv == "" && fd.IsMethod {
		out = append(out, "fn:"+fnvalName(o)+":"+string(fd.Recv.Name))
	}
	for _, q := range fd.Type.Params {
		out = append(out, "fn:"+fnvalName(o)+":"+string(q.Name))
	}
	return out
}

// fnvalName is the function a fnval object names (a method value's site cut).
func fnvalName(o string) string {
	name := strings.TrimPrefix(o, "fnval:")
	if i := strings.Index(name, "@"); i >= 0 {
		name = name[:i]
	}
	return name
}

// wireReceiver: a method value called, here or through a callback, runs its
// method on the receiver it carries.
func (p *pointsTo) wireReceiver(o string) bool {
	recv, ok := p.mvRecv[o]
	if !ok {
		return false
	}
	fd := p.funcs[fnvalName(o)]
	if fd == nil {
		// A method value on an interface dispatches to the receiver's own
		// method; the bound pair carries only the method's name.
		changed, found := false, false
		for o2 := range p.pts[recv] {
			named := p.namedOf(o2)
			if named == nil {
				continue
			}
			key := ownMethod(named.Obj().Name(), p.mvName[o])
			if fd2 := p.funcs[key]; fd2 != nil && fd2.IsMethod && fd2.Recv.Name != "" {
				q := "fn:" + key + ":" + string(fd2.Recv.Name)
				changed = p.add(q, o2) || changed
				found = found || p.pts[q][o2] || !p.holds(q, o2)
			}
		}
		if p.mvWired != nil && found {
			p.mvWired[o] = true
		}
		return changed
	}
	if !fd.IsMethod || fd.Recv.Name == "" {
		return false
	}
	changed := false
	for o2 := range p.pts[recv] {
		changed = p.add("fn:"+fnvalName(o)+":"+string(fd.Recv.Name), o2) || changed
	}
	if p.mvWired != nil {
		p.mvWired[o] = true
	}
	return changed
}

// namedOf is the named type of an object of this package's own type, or nil.
func (p *pointsTo) namedOf(o string) *types.Named {
	typ := p.objs[o].typ
	if typ == nil || p.own == nil {
		return nil
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || !p.own(n.Obj().Pkg()) {
		return nil
	}
	return n
}

// runsLib: calling a function value that is o, or was taken from it, may run a
// library's code. A struct of ours has such a method only when it embeds one.
func (p *pointsTo) runsLib(o string) bool {
	n := p.namedOf(o)
	if n == nil {
		return true
	}
	if _, isFunc := n.Underlying().(*types.Signature); isFunc || types.IsInterface(n) {
		return true
	}
	ms := types.NewMethodSet(types.NewPointer(n))
	for i := range ms.Len() {
		if pkg := ms.At(i).Obj().Pkg(); pkg == nil || !p.own(pkg) {
			return true
		}
	}
	return false
}

// methodReceivers: o, and the own objects in its embedded fields, whose
// promoted methods a holder of o calls. Each is named once.
func (p *pointsTo) methodReceivers(o string) []string {
	out, seen := []string{o}, map[string]bool{o: true}
	for i := 0; i < len(out); i++ {
		n := p.namedOf(out[i])
		if n == nil {
			out = slices.Delete(out, i, i+1)
			i--
			continue
		}
		st, ok := n.Underlying().(*types.Struct)
		for j := 0; ok && j < st.NumFields(); j++ {
			if f := st.Field(j); f.Embedded() {
				for _, o2 := range sortedKeys(p.pts[out[i]+"."+f.Name()]) {
					if !seen[o2] {
						seen[o2] = true
						out = append(out, o2)
					}
				}
			}
		}
	}
	return out
}
