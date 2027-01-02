package main

// Which fields of this package's own objects can code outside it write? One it
// can take the address of: a /p/ or standard library method runs as the owner of
// the object it is called on, and writes through any pointer it is given or keeps.

import (
	"fmt"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// givenPart is a part of an object, or of a variable, whose address was taken.
type givenPart struct {
	in    types.Type // the struct it is a field of, nil for a variable
	name  string
	typ   types.Type
	spell string
}

// loosePart is memory code outside may write, as the translation names it.
type loosePart struct {
	re         *regexp.Regexp
	inner      string // what follows a read of one part of it, which is listed by itself
	typ, field string // the struct type and field, when it is one
	what, how  string
}

func (p loosePart) readIn(s string) bool {
	for _, m := range p.re.FindAllStringIndex(s, -1) {
		if p.inner == "" || !strings.HasPrefix(s[m[1]:], p.inner) {
			return true
		}
	}
	return false
}

// nameable: a library can name typ, and so write through a pointer to it. It
// can import neither this package nor any other realm, and only the owner of a
// pointer may convert it to another type.
func (t *translator) nameable(typ types.Type) bool { return t.canName(typ, map[types.Type]bool{}) }

func (t *translator) canName(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return true
	}
	seen[typ] = true
	switch x := types.Unalias(typ).(type) {
	case *types.Named:
		pk := x.Obj().Pkg()
		return pk == nil || pk.Path() == gnoBuiltinsPkg || !t.isLocalPkg(pk) && pk != t.ti.pkg && !isRealmPath(pk.Path())
	case *types.Pointer:
		return t.canName(x.Elem(), seen)
	case *types.Slice:
		return t.canName(x.Elem(), seen)
	case *types.Array:
		return t.canName(x.Elem(), seen)
	case *types.Map:
		return t.canName(x.Key(), seen) && t.canName(x.Elem(), seen)
	case *types.Signature:
		return t.canName(x.Params(), seen) && t.canName(x.Results(), seen)
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if !t.canName(x.At(i).Type(), seen) {
				return false
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if !t.canName(x.Field(i).Type(), seen) {
				return false
			}
		}
	}
	return true
}

// looseFields lists what outsiders may write in the objects that left the realm.
func (t *translator) looseFields() []loosePart {
	if t.pt == nil || t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	var out []loosePart
	done := map[string]bool{}
	add := func(p loosePart, re string) {
		if !done[re] {
			done[re] = true
			p.re = regexp.MustCompile(re)
			out = append(out, p)
		}
	}
	local := func(typ types.Type) *types.Named {
		if n, ok := types.Unalias(typ).(*types.Named); ok && t.isLocalPkg(n.Obj().Pkg()) && n.Obj().Pkg() != nil {
			return n
		}
		return nil
	}
	cell := func(typ types.Type, how string) {
		if v := t.vacExistingViperOf(typ); v != "" {
			add(loosePart{what: "a *" + t.shortType(typ), how: how}, `\.ptr_`+regexp.QuoteMeta(viperTag(v))+`\b`)
		}
	}
	// part marks field f of a struct whose translation is called key, and says
	// whether any of it can be written.
	var inside func(typ types.Type, how string) bool
	part := func(key, typ string, f *types.Var, how string) bool {
		inner := ""
		if !t.nameable(f.Type()) {
			if !inside(f.Type(), how) {
				return false
			}
			if n := local(f.Type()); n != nil {
				inner = "." + adtName(t.qualName(n.Obj())) + "_"
			}
		}
		name := regexp.QuoteMeta(key) + `(?:_v)?_` + regexp.QuoteMeta(f.Name())
		add(loosePart{inner: inner, typ: typ, field: f.Name(), what: typ + "." + f.Name(), how: how}, `\.`+name+`\b`)
		return true
	}
	inside = func(typ types.Type, how string) bool {
		if a, ok := typeUnder(typ).(*types.Array); ok {
			return t.nameable(a) || inside(a.Elem(), how)
		}
		n := local(typ)
		if n == nil {
			return t.nameable(typ) && !isRefKind(typ)
		}
		st, _ := n.Underlying().(*types.Struct)
		any := false
		for i := 0; st != nil && i < st.NumFields(); i++ {
			f := st.Field(i)
			if f.Exported() && t.outsidersHold(n.Obj().Name()) || f.Embedded() && !isRefKind(f.Type()) {
				any = part(t.qualName(n.Obj()), n.Obj().Name(), f, how) || any
			}
		}
		return any
	}
	for _, o := range sortedKeys(t.pt.exposed) {
		how := t.pt.exposed[o][0]
		if g, ok := t.pt.given[o]; ok {
			if !t.nameable(g.typ) && !inside(g.typ, how) {
				continue
			}
			cell(g.typ, how)
			if g.in == nil {
				add(loosePart{what: g.spell, how: how}, `\bglob_`+regexp.QuoteMeta(g.name)+`\b`)
				continue
			}
			if n := local(g.in); n != nil {
				name := regexp.QuoteMeta(t.qualName(n.Obj())) + `(?:_v)?_` + regexp.QuoteMeta(g.name)
				add(loosePart{typ: n.Obj().Name(), field: g.name, what: g.spell, how: how}, `\.`+name+`\b`)
			}
			continue
		}
		typ := t.pt.objs[o].typ
		if typ == nil || isFreshObj(o) { // keptByCaller refuses a caller's object
			continue
		}
		if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
			if typ = ptr.Elem(); typeUnder(typ) != nil {
				if _, isStruct := typeUnder(typ).(*types.Struct); !isStruct && t.nameable(typ) {
					cell(typ, how)
				}
			}
		}
		if n := local(typ); n != nil {
			inside(typ, how)
		}
	}
	return out
}

// isRefKind: a value of typ leads to its memory, so holding the value is not
// holding the memory it is kept in.
func isRefKind(typ types.Type) bool {
	switch typeUnder(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Signature, *types.Interface:
		return true
	}
	return false
}

func (t *translator) shortType(typ types.Type) string {
	return types.TypeString(typ, func(p *types.Package) string {
		if p == t.ti.pkg {
			return ""
		}
		return p.Name()
	})
}

var reAccOpen = regexp.MustCompile(`\bacc\(`)

// withoutAcc drops every acc(...): holding a place is not reading it.
func withoutAcc(s string) string {
	for {
		m := reAccOpen.FindStringIndex(s)
		if m == nil {
			return s
		}
		end, ok := closeParenOK(s, m[1])
		if !ok {
			return s
		}
		s = s[:m[0]] + "true" + s[end:]
	}
}

// refuseLooseInvariants refuses each promise about every transaction that
// reads, itself or through what it calls, a place outsiders may write.
func (t *translator) refuseLooseInvariants(bodies map[string]string, reachable func([]string) []string) {
	loose := t.looseFields()
	if len(loose) == 0 {
		return
	}
	calls := func(s string) (out []string) {
		for _, m := range reCall.FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
		return out
	}
	check := func(text string, own func(loosePart) bool) (loosePart, string, bool) {
		texts := []string{withoutAcc(text)}
		names := []string{""}
		for _, f := range reachable(calls(text)) {
			texts, names = append(texts, withoutAcc(bodies[f])), append(names, f)
		}
		for i, s := range texts {
			for _, p := range loose {
				if p.readIn(s) || i == 0 && own != nil && own(p) {
					return p, names[i], true
				}
			}
		}
		return loosePart{}, "", false
	}
	msg := func(shown string, p loosePart, via string) string {
		if via != "" {
			via = " (via " + via + ")"
		}
		return fmt.Sprintf("0: unsupported: the invariant `%s`, because it reads %s%s, %s, and code outside can have a library write there through its address between transactions; keep that field unexported and its address inside the package", shown, p.what, via, p.how)
	}
	for _, inv := range t.invariants {
		if p, via, bad := check(t.invVpr[inv], nil); bad {
			t.refuseInv(inv, msg(inv, p, via))
		}
	}
	for _, r := range t.entryRules {
		if p, via, bad := check(t.invVpr["rule "+r.name], nil); bad {
			t.errs = append(t.errs, strings.Replace(msg(r.expr, p, via), "the invariant", "rule "+r.name, 1))
		}
	}
	for _, inv := range t.tinv.invs {
		p, via, bad := check(t.typeInvViper(inv), func(p loosePart) bool {
			return p.typ == inv.typ && regexp.MustCompile(`\b`+regexp.QuoteMeta(inv.binder)+`\.`+regexp.QuoteMeta(p.field)+`\b`).MatchString(inv.clause)
		})
		if bad && !slices.ContainsFunc(t.errs, func(e string) bool { return strings.Contains(e, inv.clause) }) {
			t.refuseInv(inv.key(), msg(fmt.Sprintf("%s(%s): %s", inv.typ, inv.binder, inv.clause), p, via))
		}
	}
}

// typeInvViper is inv's clause as Viper, after its Gno text: memory with no
// field of its own (`*t.p`) has a name only there.
func (t *translator) typeInvViper(inv typeInv) string {
	sc := t.typeInvScope(inv.typ, inv.binder, inv.clause)
	if sc == nil {
		return inv.clause
	}
	errs, premises := t.errs, t.premises
	out, _ := t.specBoolExpr(inv.clause, sc, nil)
	t.errs, t.premises = errs, premises
	return inv.clause + " " + out
}

// give notes that the object ref is the address of e, or of a part of it.
func (w *ptWalk) give(ref string, e gnolang.Expr) {
	typ := w.t.ti.at(e.GetSpan())
	for {
		switch x := e.(type) {
		case *gnolang.IndexExpr: // an element of an array is part of what holds the array
			if _, isArr := nonNil(w.t.ti.at(x.X.GetSpan())).(*types.Array); !isArr {
				return
			}
			e = x.X
			continue
		case *gnolang.SelectorExpr:
			in := w.t.ti.at(x.X.GetSpan())
			if path := w.t.ti.embedPath(x.GetSpan(), string(x.Sel)); len(path) > 0 {
				in = path[len(path)-1].Type()
			}
			if ptr, ok := nonNil(in).(*types.Pointer); ok {
				in = ptr.Elem()
			}
			w.p.give(ref, givenPart{in, string(x.Sel), typ, w.t.shortType(in) + "." + string(x.Sel)})
		case *gnolang.NameExpr:
			if w.t.ti.isGlobal(x.GetSpan()) {
				w.p.give(ref, givenPart{nil, string(x.Name), typ, string(x.Name)})
			}
		case *gnolang.StarExpr, *gnolang.CallExpr, *gnolang.TypeAssertExpr, *gnolang.CompositeLitExpr:
			// the address is a pointer's own, noted where that was made
		default:
			unlisted(x, kValue) // only what has an address
		}
		return
	}
}

func (p *pointsTo) give(ref string, g givenPart) {
	if p.given == nil {
		p.given = map[string]givenPart{}
	}
	p.given[ref] = g
}

func (t *translator) noteInvVpr(key, clause string) {
	if t.invVpr == nil {
		t.invVpr = map[string]string{}
	}
	t.invVpr[key] = clause
}

// givesReceiver: a method of this signature may return the address of its
// receiver, or of a part of it.
func givesReceiver(sig *types.Signature) bool {
	recv, ok := typeUnder(sig.Recv().Type()).(*types.Pointer)
	for i := 0; ok && i < sig.Results().Len(); i++ {
		switch u := typeUnder(sig.Results().At(i).Type()).(type) {
		case *types.Pointer:
			if memoryHas(recv.Elem(), u.Elem()) {
				return true
			}
		case *types.Slice:
			if memoryHas(recv.Elem(), u) {
				return true
			}
		}
	}
	return false
}
