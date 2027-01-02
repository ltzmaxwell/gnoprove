package main

// A call through an interface can do anything an exported entry point
// can do.
//
// Viper's permissions are linear, so a callee given none provably
// cannot touch what the caller holds, and an invariant across the call
// comes out PROVED. For a STATIC cross-package call that conclusion is
// earned outside the model, and by a theorem: Gno forbids import
// cycles, so the callee cannot name its caller and has no way back in.
// That is why a proof across `avl.Tree.Set` needs no apology.
//
// An interface value is the exception. It holds whatever realm
// registered it, and that realm can call an exported function here and
// change exactly the state the invariant is about. Reporting that was
// not enough -- the proof still came out verified, and a reader who
// skipped the line got a false one. So the model says it instead: at a
// dynamic call site, every permission an exported function could reach
// is exhaled and inhaled again, which is Viper for "this may now be
// anything". A postcondition that depended on it fails, as it should.

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

var reMethodHead = regexp.MustCompile(`(?m)^method (\w+)\(`)

// accTerms pulls the whole of each `acc(...)` out of a contract,
// parentheses balanced, so the term can be exhaled verbatim.
func accTerms(src string) []string {
	var out []string
	for i := 0; ; {
		at := strings.Index(src[i:], "acc(")
		if at < 0 {
			return out
		}
		open := i + at + len("acc(")
		shut := closeParen(src, open)
		if shut <= open {
			return out
		}
		out = append(out, "acc("+src[open:shut-1]+")")
		i = shut
	}
}

// exported reports whether Gno code outside this package can call it.
func exported(gnoName string) bool {
	name := gnoName
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimPrefix(name, "*")
	for _, r := range name {
		return unicode.IsUpper(r)
	}
	return false
}

type reentrantFn struct {
	held   []string // acc terms its precondition asks for
	pre    []string // the precondition's lines, for a guard to be read off
	called []string // what its body calls
	body   bool
}

// reentrancyScan reads every method out of the emitted Viper: what its
// precondition asks permission for, and what its body calls.
func reentrancyScan(vpr string) map[string]reentrantFn {
	src := reComment.ReplaceAllString(vpr, "")
	out := map[string]reentrantFn{}
	heads := reMethodHead.FindAllStringSubmatchIndex(src, -1)
	for i, m := range heads {
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		at := strings.Index(src[m[0]:end], "\n{")
		if at < 0 {
			// No body: a stub, or an assumed contract. Kept only for a
			// latch to read its requires; nothing here calls anything.
			out[src[m[2]:m[3]]] = reentrantFn{pre: requiresOf(src[m[1]:end])}
			continue
		}
		at += m[0]
		var called []string
		for _, c := range reCallStmt.FindAllStringSubmatch(src[at:end], -1) {
			called = append(called, c[1])
		}
		head := src[m[1]:at]
		// Unnamed Viper return parameters (res0, res1, ...) appear only in
		// ensures and remain uninitialized until a return statement; scanning
		// them into `held` would exhale/inhale permissions on an uninitialized
		// Ref at dynamic calls earlier in the body.
		unnamedRes := unnamedResultsOf(head)
		held := slices.DeleteFunc(heldTerms(head), func(term string) bool {
			return usesAnyIdent(term, unnamedRes)
		})
		out[src[m[2]:m[3]]] = reentrantFn{
			held:   held,
			pre:    requiresOf(head),
			called: called,
			body:   true,
		}
	}
	return out
}

// quantPrefix marks a held term that is a whole quantified permission,
// `(forall q: Int :: ... ==> acc(aloc(s.slice_arr, q).elem_F, p))`: a
// slice's elements, havocked as one by exhaling and inhaling the quantifier.
const quantPrefix = "forall:"

// keepPrefix marks a held term that is exhaled and immediately inhaled back:
// the deep reach through a slice element or map value, which the caller must
// keep permission to (its own top-level structure) but with unknown values.
const keepPrefix = "keep:"

// grantPrefix marks a held term that was once inhaled back unexhaled. Such a
// term is now dropped rather than emitted: an inhale with no exhale holds the
// cell twice, which makes every later claim provable.
const grantPrefix = "grant:"

// arrayLenPrefix marks a static-length fact for an array field: the length of
// a [N]T field is fixed by its type, so re-aiming the field must re-assert it
// (|f| == N), or a later read of f[i] is undefined.
const arrayLenPrefix = "arrlen:"

var (
	reQuantSliceBase = regexp.MustCompile(`aloc\(([A-Za-z_][A-Za-z0-9_.]*)\.slice_arr,`)
	reUnnamedResSig  = regexp.MustCompile(`\breturns\s*\(([^)]*)\)`)
	reUnnamedResName = regexp.MustCompile(`\b(res\d+)\s*:`)
)

func unnamedResultsOf(head string) []string {
	m := reUnnamedResSig.FindStringSubmatch(head)
	if m == nil {
		return nil
	}
	var out []string
	for _, rm := range reUnnamedResName.FindAllStringSubmatch(m[1], -1) {
		out = append(out, rm[1])
	}
	return out
}

func usesAnyIdent(s string, names []string) bool {
	for _, nm := range names {
		if regexp.MustCompile(`\b` + regexp.QuoteMeta(nm) + `\b`).MatchString(s) {
			return true
		}
	}
	return false
}

// expandLets substitutes every `(let v == (rhs) in body)` in s with body[v := rhs],
// so heldTerms never extracts an inner `(forall ...)` or `acc(...)` whose slice
// expression still names an unbound let-binder (e.g. `q74` from ownsAll(glob)).
func expandLets(s string) string {
	for {
		at := strings.Index(s, "(let ")
		if at < 0 {
			return s
		}
		shut := closeParen(s, at+1)
		if shut <= at+1 {
			return s
		}
		inner := s[at+len("(let ") : shut-1]
		eq := strings.Index(inner, " == (")
		if eq <= 0 {
			return s
		}
		name := strings.TrimSpace(inner[:eq])
		rhsOpen := eq + len(" == (")
		rhsShut := closeParen(inner, rhsOpen)
		if rhsShut <= rhsOpen {
			return s
		}
		rhs := inner[rhsOpen : rhsShut-1]
		rest := inner[rhsShut:]
		const inTok = " in "
		if !strings.HasPrefix(rest, inTok) {
			return s
		}
		body := rest[len(inTok):]
		wordRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
		replaced := wordRe.ReplaceAllStringFunc(body, func(string) string { return rhs })
		s = s[:at] + replaced + s[shut:]
	}
}

// heldTerms is accTerms, but a quantified permission over slice elements
// comes back whole, as one quantPrefix term.
func heldTerms(head string) []string {
	head = expandLets(head)
	var rest strings.Builder
	var quant []string
	for i := 0; i < len(head); {
		at := strings.Index(head[i:], "(forall ")
		if at < 0 {
			rest.WriteString(head[i:])
			break
		}
		open := i + at
		shut := closeParen(head, open+1)
		grp := head[open:shut]
		// A quantified permission is havocked whole: its terms name the bound
		// variable. avl/objects' own is havocked by its stub (objectsHavoc).
		if strings.Contains(grp, "acc(aloc(") || strings.Contains(grp, "acc(") && !strings.Contains(grp, "obj(") {
			rest.WriteString(head[i:open])
			// Preserve a `base != null ==>` guard on the same clause line so
			// an optional nil slice or unassigned return variable (`res0 == null`)
			// does not exhale through `null.slice_off` in the unheld-header arm.
			emit := grp
			if m := reQuantSliceBase.FindStringSubmatch(grp); m != nil {
				lineStart := strings.LastIndexByte(head[:open], '\n') + 1
				if strings.Contains(head[lineStart:open], m[1]+" != null ==>") {
					emit = "(" + m[1] + " != null ==> " + grp + ")"
				}
			}
			// One quantifier, whatever its bound variable is called. Erasing
			// the name is only for this comparison: the term is emitted as is.
			if !slices.ContainsFunc(quant, func(x string) bool {
				return quantShape(strings.TrimPrefix(x, quantPrefix)) == quantShape(emit)
			}) {
				quant = append(quant, quantPrefix+emit)
			}
		} else {
			rest.WriteString(head[i:shut])
		}
		i = shut
	}
	return append(accTerms(rest.String()), quant...)
}

// quantElemField names the element field of a quantified element permission,
// whatever parentheses and whitespace a spelling puts around it (T254). ""
// when the line holds none; a quantified predicate permission is not this.
func quantElemField(line string) string {
	for i := 0; ; {
		at := strings.Index(line[i:], "acc")
		if at < 0 {
			return ""
		}
		at += i
		j := at + len("acc")
		for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
			j++
		}
		if j >= len(line) || line[j] != '(' {
			i = j
			continue
		}
		shut := closeParen(line, j+1)
		if shut <= j+1 {
			return ""
		}
		loc := indexOperand(line[j+1 : shut-1])
		if strings.HasPrefix(loc, "aloc(") {
			if k := closeParen(loc, len("aloc(")); k > 0 {
				rest := indexOperand(loc[k:])
				if n := strings.IndexAny(rest, ", \t"); n >= 0 {
					rest = rest[:n]
				}
				if strings.HasPrefix(rest, ".elem_") {
					return rest[len("."):]
				}
			}
		}
		i = shut
	}
}

var reQuantBound = regexp.MustCompile(`\((?:forall|exists) (\w+):`)

// quantShape erases every bound-variable name in a quantified permission, so
// two spellings of one quantifier compare equal. Comparison only.
func quantShape(s string) string {
	for _, m := range reQuantBound.FindAllStringSubmatch(s, -1) {
		s = regexp.MustCompile(`\b`+regexp.QuoteMeta(m[1])+`\b`).ReplaceAllString(s, "q")
	}
	return s
}

// emitHeld is the spelling to emit for held term h: accLocation is for
// comparison and rewrites a quantifier's binder, which must stay fresh.
func emitHeld(h, loc string) string {
	if strings.HasPrefix(loc, quantPrefix) {
		return h
	}
	return loc
}

// spelledHeld recovers the original spelling of an erased loc.
func spelledHeld(held []string, loc string) string {
	for _, h := range held {
		if accLocation(h) == loc {
			return emitHeld(h, loc)
		}
	}
	return loc
}

func requiresOf(head string) []string {
	var pre []string
	for _, l := range strings.Split(head, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "requires") {
			pre = append(pre, l)
		}
	}
	return pre
}

var reCallStmt = regexp.MustCompile(`(?m)^\s*(?:[\w, ]+:=\s*)?([A-Za-z_]\w*)\(`)

// accLocation is what an acc term is ABOUT, with the share dropped:
// `acc(x.f, 1/2)` and `acc(x.f)` name one location. Matching whole
// terms missed the fractional case, and a caller holding a share then
// kept its value across a dynamic call -- which is the false proof
// this whole file exists to prevent, just quieter.
func accLocation(term string) string {
	if strings.HasPrefix(term, quantPrefix) {
		return quantPrefix + quantShape(strings.TrimPrefix(term, quantPrefix))
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(term, "acc("), ")")
	// The share is the last argument outside every bracket: a location may itself be a
	// call, acc(f(g, p).x), whose commas are not the share's.
	nest, cut := 0, -1
	for i, r := range inner {
		switch r {
		case '(':
			nest++
		case ')':
			nest--
		case ',':
			if nest == 0 {
				cut = i
			}
		}
	}
	if cut >= 0 {
		inner = inner[:cut]
	}
	return inner
}

// reachableFromOutside is what a call back in could ask permission for:
// every acc term an exported method's precondition names.
func (t *translator) reachableFromOutside(methods map[string]reentrantFn) map[string]bool {
	out := map[string]bool{}
	for name, f := range methods {
		if !t.isEntry(name) && t.litDoors[name] == "" && !t.escapes[name] {
			continue
		}
		// A refused entry still runs on chain: what it may touch comes from
		// its Gno source (the global closure), not its translated contract.
		for _, g := range t.globalNeed[name] {
			if t.isInitOnlyGlobal(g) {
				continue
			}
			out[globalLoc(g)] = true
		}
		if !f.body {
			continue
		}
		for _, h := range f.held {
			loc := accLocation(h)
			if t.litDoors[name] != "" && strings.HasPrefix(loc, "ClosureEnv(") {
				continue // a literal's own captures: litEscaped lends those
			}
			if g, ok := strings.CutPrefix(loc, "globals().glob_"); ok && !strings.Contains(g, ".") && t.isInitOnlyGlobal(g) {
				continue
			}
			out[loc] = true
		}
	}
	return out
}

// isInitOnlyGlobal reports whether package variable g is unexported, never
// addressed, and written exclusively by init() (never by any exported entry,
// escaping closure, or helper reachable from them, with zero refused functions).
// In Go/Gno init() runs once at deployment and cannot be re-entered, so no
// re-entering call can overwrite globals().glob_<g>.
func (t *translator) isInitOnlyGlobal(g string) bool {
	if g == "" || (g[0] >= 'A' && g[0] <= 'Z') || t.pkgRefused || t.globalAddressed[g] || t.globalCell[g] != "" || t.outside.globals[g] != "" || len(t.siblings) > 0 {
		return false
	}
	for m, ws := range t.globalWrit {
		if !ws[g] {
			continue
		}
		if !t.isInitMethodName(m) {
			return false
		}
	}
	return true
}

// isInitMethodName reports whether Viper method name m was emitted from a real
// Go `func init()` declaration (never a user type/func named `init_*`).
func (t *translator) isInitMethodName(m string) bool {
	if t.initMethodSet != nil {
		return t.initMethodSet[m]
	}
	return m == "init"
}

var rePredHead = regexp.MustCompile(`(?m)^predicate (\w+)\(`)
var rePredInst = regexp.MustCompile(`^(\w+)\(`)

// predicateBodies maps each predicate with a body to the acc terms in it.
func predicateBodies(vpr string) map[string][]string {
	out := map[string][]string{}
	for name, body := range predicateBodyText(vpr) {
		out[name] = accTerms(body)
	}
	return out
}

// predicateBodyText is each bodied predicate's body, braces included.
func predicateBodyText(vpr string) map[string]string {
	src := reComment.ReplaceAllString(vpr, "")
	out := map[string]string{}
	for _, m := range rePredHead.FindAllStringSubmatchIndex(src, -1) {
		at := closeParen(src, m[1])
		open := strings.IndexAny(src[at:], "{\n")
		if open < 0 || src[at+open] != '{' {
			continue // abstract: known only by its name
		}
		i, nest := at+open+1, 1
		for ; i < len(src) && nest > 0; i++ {
			switch src[i] {
			case '{':
				nest++
			case '}':
				nest--
			}
		}
		out[src[m[2]:m[3]]] = src[at+open : i]
	}
	return out
}

// locKeys names what a location can alias, whatever variable spells it:
// a field by its name (any object of the type may be passed back in), a
// predicate by its name and, transitively, by every field in its body.
func locKeys(loc string, preds map[string][]string, seen map[string]bool) []string {
	if strings.HasPrefix(loc, quantPrefix) {
		if f := quantElemField(loc); f != "" {
			return []string{"field " + f}
		}
		return []string{"quant " + loc}
	}
	// `globals().glob_x` is a field of a call, not a predicate instance.
	m := rePredInst.FindStringSubmatch(loc)
	if m == nil || !strings.HasSuffix(loc, ")") {
		if i := strings.LastIndex(loc, "."); i >= 0 {
			loc = loc[i+1:]
		}
		return []string{"field " + loc}
	}
	out := []string{"pred " + m[1]}
	if seen[m[1]] {
		return out
	}
	seen[m[1]] = true
	for _, h := range preds[m[1]] {
		out = append(out, locKeys(accLocation(h), preds, seen)...)
	}
	return out
}

// reachableKeys is reachableFromOutside by alias key rather than spelling.
func reachableKeys(outside map[string]bool, preds map[string][]string) map[string]bool {
	out := map[string]bool{}
	for loc := range outside {
		for _, k := range locKeys(loc, preds, map[string]bool{}) {
			out[k] = true
		}
	}
	return out
}

// reentrantState is, per method, the permissions a dynamic call inside
// it could reach by calling back into this package. Those are what the
// next pass havocs at the call site.
func (t *translator) reentrantState(vpr string) (map[string][]string, []string) {
	methods := reentrancyScan(vpr)
	outside := t.reachableFromOutside(methods)
	preds := predicateBodies(vpr)

	// A latch the realm declares and upholds rules re-entry out, so a
	// function that sets it keeps what it knows across a dynamic
	// call. A latch it declares and does NOT uphold is refused: the
	// claim would otherwise be the one thing standing between a
	// reader and a false proof.
	var guardErrs []string
	var latchPremises []string
	kept := map[string]map[string]bool{} // method -> locations its latch protects
	latchedGuards := map[string][]string{}
	for _, l := range t.latchChecks(methods, outside, preds) {
		if !l.upheld() {
			guardErrs = append(guardErrs, fmt.Sprintf(
				"0: `noreentry %s` is not upheld: %s", l.guard, l.why()))
			continue
		}
		for _, gno := range l.unverified {
			p := fmt.Sprintf("noreentry %s: exported entry %s relies on `requires !%s` without a runtime guard (`if %s { panic(...) }`); an adversarial re-entering callee is not bound by comments",
				l.guard, gno, l.guard, l.guard)
			if !slices.Contains(latchPremises, p) {
				latchPremises = append(latchPremises, p)
			}
		}
		for name := range l.latched {
			if kept[name] == nil {
				kept[name] = map[string]bool{}
			}
			for _, loc := range l.protects {
				kept[name][loc] = true
			}
			if !slices.Contains(latchedGuards[name], l.guard) {
				latchedGuards[name] = append(latchedGuards[name], l.guard)
			}
		}
	}
	for name := range latchedGuards {
		sort.Strings(latchedGuards[name])
	}

	out := map[string][]string{}
	for name, f := range methods {
		dynamic := false
		for _, c := range f.called {
			if t.dynamic[c] {
				dynamic = true
				break
			}
		}
		if !dynamic {
			continue
		}
		var reach []string
		for _, h := range f.held {
			// Through ANY exported door, including this method itself:
			// nothing stops the callee calling the function it is
			// already inside -- on this object or on any alias of it.
			loc := accLocation(h)
			if kept[name][loc] || t.immutableSliceHeader(loc) || t.immutableStructField(loc) || t.initOnlyObject(loc) {
				continue
			}
			reach = append(reach, emitHeld(h, loc))
		}
		// what left the realm with a /p/ or unnamed type: any holder writes it
		for _, loc := range t.ewHeld(f.held) {
			if !kept[name][loc] && !t.immutableSliceHeader(loc) && !t.immutableStructField(loc) {
				reach = append(reach, spelledHeld(f.held, loc))
			}
		}
		// every held term, reachable from outside or not: the opaque-call
		// forget takes all of them (A4)
		var all []string
		for _, h := range f.held {
			all = append(all, emitHeld(h, accLocation(h)))
		}
		if len(all) > 0 {
			out[heldAllKey(name)] = uniq(all)
		}
		if len(reach) > 0 {
			out[name] = uniq(reach)
			// a predicate's share, as the contract holds it: with several,
			// Silicon splits a constant over aliased instances, not perm()
			for _, loc := range out[name] {
				if sh := heldShare(accTerms(strings.Join(f.pre, "\n")), loc); sh != "" && rePredInst.MatchString(loc) {
					out[shareKey(name, loc)] = []string{sh}
				}
			}
		}
	}
	for name, gs := range latchedGuards {
		out[latchKey(name)] = gs
	}
	if len(latchPremises) > 0 {
		sort.Strings(latchPremises)
		out[latchPremiseKey] = latchPremises
	}
	return out, guardErrs
}

const latchPremiseKey = "\x00lprem"

func isPreludePtrField(f string) bool {
	return f == "ptr_Int" || f == "ptr_Bool" || f == "ptr_Str" || f == "ptr_Ref"
}

func isPreludeElemField(f string) bool {
	return f == "elem_Int" || f == "elem_Bool" || f == "elem_Str" || f == "elem_Ref"
}

func latchKey(method string) string { return "\x00latch " + method }

func shareKey(method, loc string) string { return "\x00share " + method + " " + loc }

// heldAllKey keys, in reentrantHavoc, every location method's contract holds.
func heldAllKey(method string) string { return "\x00held " + method }

// heldShare sums the shares a contract's acc terms hold of loc, as a
// Viper permission; "" when one is not a constant fraction.
func heldShare(held []string, loc string) string {
	num, den := 0, 1
	for _, h := range held {
		if accLocation(h) != loc {
			continue
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(h, "acc("), ")")
		n, d := 1, 1
		if i := strings.LastIndex(inner, ", "); i >= 0 && inner[:i] == loc {
			a, b, ok := strings.Cut(strings.TrimSpace(inner[i+2:]), "/")
			x, err1 := strconv.Atoi(a)
			y, err2 := strconv.Atoi(b)
			if !ok || err1 != nil || err2 != nil || y == 0 {
				return ""
			}
			n, d = x, y
		}
		num, den = num*d+n*den, den*d
	}
	if num == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d", num, den)
}

// latchChecks checks every declared latch against the emitted Viper.
func (t *translator) latchChecks(methods map[string]reentrantFn, outside map[string]bool, preds map[string][]string) []latchCheck {
	var out []latchCheck
	for _, g := range t.guards {
		out = append(out, t.guardHolds(g, methods, outside, preds))
	}
	return out
}

// latchReport is the LATCH line per declared latch, upheld or not.
func (t *translator) latchReport(vpr string) []string {
	methods := reentrancyScan(vpr)
	var out []string
	for _, l := range t.latchChecks(methods, t.reachableFromOutside(methods), predicateBodies(vpr)) {
		out = append(out, l.line())
	}
	return out
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// immutableSliceHeader reports whether loc is one of the four slice-header
// cells of an unexported, never-written, never-addressed package-level slice
// variable (emitted as glob_<name>() rather than globals().glob_<name>).
// In Go/Gno a slice header is a value stored in the variable itself: copying
// the slice or writing its elements cannot alter the variable's own header,
// and no external package can assign an unexported variable.
func (t *translator) immutableSliceHeader(loc string) bool {
	if t.pkgRefused || !sliceHeaderLoc(loc) || !strings.HasPrefix(loc, "glob_") {
		return false
	}
	base, _, ok := strings.Cut(loc, ".")
	if !ok || !strings.HasSuffix(base, "()") {
		return false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(base, "glob_"), "()")
	if name == "" || token.IsExported(name) {
		return false
	}
	_, written := t.globals[name]
	return !written
}

// scanStructFieldWrites records every local struct field (by Viper field name
// `Key_field`) that any statement in the package writes, takes the address of,
// calls a pointer-receiver method on, or overwrites via whole-struct assignment.
// Fields absent from t.writtenFields that are unexported scalar/pointer fields
// of a struct declared in this package are immutable after allocation.
func (t *translator) scanStructFieldWrites(files []*gnolang.FileNode, tis []*typeIndex) {
	if t.writtenFields == nil {
		t.writtenFields = map[string]bool{}
	}
	if t.writtenShapes == nil {
		t.writtenShapes = map[string]bool{}
	}
	for i, fn := range files {
		if i >= len(tis) || tis[i] == nil || tis[i].pkg == nil {
			continue
		}
		ti := tis[i]
		oldTi := t.ti
		t.ti = ti
		markWhole := func(typ types.Type) {
			if typ == nil {
				return
			}
			if p, ok := typ.Underlying().(*types.Pointer); ok {
				typ = p.Elem()
			}
			st, ok := typ.Underlying().(*types.Struct)
			if !ok {
				return
			}
			shape := identityTypeString(st)
			for j := 0; j < st.NumFields(); j++ {
				t.writtenShapes[shape+"\x00"+st.Field(j).Name()] = true
			}
			named, ok := types.Unalias(typ).(*types.Named)
			if !ok || named.Obj().Pkg() != ti.pkg {
				return
			}
			key := t.heapOwner(t.structKeyOf(named))
			if key == "" {
				return
			}
			for j := 0; j < st.NumFields(); j++ {
				t.writtenFields[key+"_"+st.Field(j).Name()] = true
			}
		}
		markExpr := func(e gnolang.Expr) {
			if e == nil {
				return
			}
			if sel, ok := e.(*gnolang.SelectorExpr); ok {
				if base := ti.at(sel.X.GetSpan()); base != nil {
					if p, ok := base.Underlying().(*types.Pointer); ok {
						base = p.Elem()
					}
					if st, ok := base.Underlying().(*types.Struct); ok {
						t.writtenShapes[identityTypeString(st)+"\x00"+string(sel.Sel)] = true
					}
					if named, ok := types.Unalias(base).(*types.Named); ok && named.Obj().Pkg() == ti.pkg {
						if key := t.heapOwner(t.structKeyOf(named)); key != "" {
							t.writtenFields[key+"_"+string(sel.Sel)] = true
						}
					}
				}
			}
			markWhole(ti.at(e.GetSpan()))
		}
		gnolang.Transcribe(fn, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				if x.Op != gnolang.DEFINE {
					for _, l := range x.Lhs {
						markExpr(l)
					}
				}
			case *gnolang.IncDecStmt:
				markExpr(x.X)
			case *gnolang.RangeStmt:
				if x.Op == gnolang.ASSIGN {
					markExpr(x.Key)
					markExpr(x.Value)
				}
			case *gnolang.RefExpr:
				if _, isLit := x.X.(*gnolang.CompositeLitExpr); !isLit {
					markExpr(x.X)
				}
			case *gnolang.SelectorExpr:
				if t.pointerReceiver(x) {
					if xTyp := ti.at(x.X.GetSpan()); xTyp != nil {
						if _, isPtr := xTyp.Underlying().(*types.Pointer); !isPtr {
							markExpr(x.X)
						}
					}
				}
			case *gnolang.CallExpr, *gnolang.SliceExpr: // copy, append and a[:] reach elements, which have no address here
			case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr: // a value read
			default:
				unlisted(n, kWrites|kLeads) // only what writes a field or keeps its address
			}
			return n, gnolang.TRANS_CONTINUE
		})
		t.ti = oldTi
	}
}

// externallyAddressableStruct reports whether external callers can obtain a
// typed pointer `*name` (or construct `pkg.Name{}`) and overwrite the whole
// struct via `*b = pkg.Name{}` or `*b1 = *b2`, mutating even unexported fields.
func (t *translator) externallyAddressableStruct(name string) bool {
	if name == "" || token.IsExported(name) {
		return true
	}
	if t.ti == nil || t.ti.pkg == nil {
		return true
	}
	target, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok {
		return true
	}
	var exposes func(typ types.Type, seen map[types.Type]bool) bool
	exposes = func(typ types.Type, seen map[types.Type]bool) bool {
		if typ == nil {
			return false
		}
		typ = types.Unalias(typ)
		if seen[typ] {
			return false
		}
		seen[typ] = true
		switch u := typ.(type) {
		case *types.Pointer:
			if n, ok := types.Unalias(u.Elem()).(*types.Named); ok && n.Obj() == target {
				return true
			}
			return exposes(u.Elem(), seen)
		case *types.Slice:
			return exposes(u.Elem(), seen)
		case *types.Array:
			return exposes(u.Elem(), seen)
		case *types.Chan:
			return exposes(u.Elem(), seen)
		case *types.Map:
			return exposes(u.Key(), seen) || exposes(u.Elem(), seen)
		case *types.Signature:
			for i := 0; i < u.Params().Len(); i++ {
				if exposes(u.Params().At(i).Type(), seen) {
					return true
				}
			}
			for i := 0; i < u.Results().Len(); i++ {
				if exposes(u.Results().At(i).Type(), seen) {
					return true
				}
			}
			return false
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				if f := u.Field(i); (f.Exported() || f.Embedded()) && exposes(f.Type(), seen) {
					return true
				}
			}
			return false
		case *types.Interface:
			for i := 0; i < u.NumMethods(); i++ {
				if m := u.Method(i); m.Exported() && exposes(m.Type(), seen) {
					return true
				}
			}
			return false
		case *types.Named:
			// Once an unexported named type is exposed (e.g. returned by an
			// exported function `GetMid() midUnexported`), external code holds
			// a value of it and can still reach any exported field or exported
			// method on it.
			if exposes(u.Underlying(), seen) {
				return true
			}
			for _, ms := range []*types.MethodSet{types.NewMethodSet(u), types.NewMethodSet(types.NewPointer(u))} {
				for i := 0; i < ms.Len(); i++ {
					m := ms.At(i).Obj()
					if m.Exported() && exposes(m.Type(), seen) {
						return true
					}
				}
			}
			return false
		}
		return false
	}
	scope := t.ti.pkg.Scope()
	for _, sym := range scope.Names() {
		if !token.IsExported(sym) {
			continue
		}
		obj := scope.Lookup(sym)
		switch o := obj.(type) {
		case *types.Var:
			if exposes(o.Type(), map[types.Type]bool{}) {
				return true
			}
		case *types.Func:
			if exposes(o.Type(), map[types.Type]bool{}) {
				return true
			}
		case *types.TypeName:
			if o.IsAlias() {
				if n, ok := types.Unalias(o.Type()).(*types.Named); ok && n.Obj() == target {
					return true
				}
			}
			if exposes(o.Type(), map[types.Type]bool{}) {
				return true
			}
			for _, ms := range []*types.MethodSet{types.NewMethodSet(o.Type()), types.NewMethodSet(types.NewPointer(o.Type()))} {
				for i := 0; i < ms.Len(); i++ {
					m := ms.At(i).Obj()
					if m.Exported() && exposes(m.Type(), map[types.Type]bool{}) {
						return true
					}
				}
			}
		}
	}
	return false
}

// sameShapeStructNames returns all named struct types in this package that have
// the same underlying Go struct shape as st (so a pointer conversion (*B)(pa)
// can alias their heap fields).
func (t *translator) sameShapeStructNames(st *types.Struct) []string {
	if st == nil || t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	want := identityTypeString(st)
	var out []string
	sc := t.ti.pkg.Scope()
	for _, name := range sc.Names() {
		tn, ok := sc.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		if ost, ok := tn.Type().Underlying().(*types.Struct); ok && identityTypeString(ost) == want {
			out = append(out, name)
		}
	}
	return out
}

// immutableStructField reports whether loc is an unexported, never-written,
// never-addressed scalar/pointer field of an unexported, externally
// unaddressable struct declared in this package. No other package can access an
// unexported field or overwrite the struct whole (`*b = T{}`), and nothing here
// writes or addresses the field after construction. An outsider who owns the
// object still can, so it must be one only this package holds (outsidersHold).
func (t *translator) immutableStructField(loc string) bool {
	if t.pkgRefused || len(t.errs) > 0 || t.sibFuncs || t.ti == nil || t.ti.pkg == nil || t.writtenFields == nil {
		return false
	}
	for _, d := range t.dropped {
		if d.fd.Body == nil || len(d.fd.Body) > 0 {
			return false
		}
	}
	if strings.Contains(loc, "(") && !strings.HasPrefix(loc, "globals()") {
		return false
	}
	dot := strings.LastIndex(loc, ".")
	if dot < 0 {
		return false
	}
	seg := loc[dot+1:]
	if t.writtenFields[seg] {
		return false
	}
	for k, fs := range t.fields {
		obj, ok := t.ti.pkg.Scope().Lookup(k).(*types.TypeName)
		if !ok {
			continue
		}
		st, ok := obj.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		shape := identityTypeString(st)
		sibs := t.sameShapeStructNames(st)
		for _, f := range fs {
			if k+"_"+f.name != seg {
				continue
			}
			if t.externallyAddressableStruct(k) {
				return false
			}
			for _, sib := range sibs {
				if t.externallyAddressableStruct(sib) {
					return false
				}
				if t.outsidersHold(sib) && !t.initOnlyObject(loc[:dot]) {
					return false
				}
			}
			if t.writtenShapes[shape+"\x00"+f.name] {
				return false
			}
			if token.IsExported(f.name) || f.goTyp == nil {
				return false
			}
			if t.outsidersHold(k) && !t.initOnlyObject(loc[:dot]) {
				return false
			}
			switch f.goTyp.Underlying().(type) {
			case *types.Struct, *types.Array:
				return false
			}
			return true
		}
	}
	return false
}

// initOnlyObject: loc is a package variable only init sets, so its object was
// built before any outsider could own one.
func (t *translator) initOnlyObject(loc string) bool {
	g, ok := strings.CutPrefix(loc, "globals().glob_")
	if !ok {
		if g, ok = strings.CutPrefix(loc, "glob_"); ok {
			g, ok = strings.CutSuffix(g, "()")
		}
	}
	return ok && !strings.ContainsAny(g, ".(") && t.isInitOnlyGlobal(g)
}

// sliceHeaderLoc: l is one of the four cells a slice header is read through.
func sliceHeaderLoc(l string) bool {
	for _, s := range []string{".slice_arr", ".slice_off", ".slice_len", ".slice_cap"} {
		if strings.HasSuffix(l, s) {
			return true
		}
	}
	return false
}

// havocGlobals follows a call to a same-package assumed function: every
// global this method holds, and what it reaches, is taken back havocked.
func (t *translator) havocGlobals(pre *[]string, indent string) {
	var locs []string
	for _, l := range t.reentrantHavoc[t.inMethod] {
		if strings.Contains(l, "globals()") || strings.Contains(l, "glob_") {
			locs = append(locs, l)
		}
	}
	for _, g := range t.globalNeed[t.inMethod] {
		if loc := globalLoc(g); !slices.Contains(locs, loc) {
			locs = append(locs, loc)
		}
	}
	sort.Strings(locs)
	t.havocLocList(locs, map[string]bool{}, pre, indent, "an assumed same-package call may write any global")
}

// havocReachable is emitted after a dynamic call: the callee may have
// re-entered through an exported function and changed anything that
// function can reach, so the model stops knowing those values.
func (t *translator) havocReachable(callee, orig string, extra []string, pre *[]string, indent string, caps map[string]string, opaque bool) {
	if !t.dynamic[callee] {
		return
	}
	// Whatever share is held, all of it: forgetting part of a share
	// leaves the rest, and the value with it.
	locs := slices.Clone(t.reentrantHavoc[t.inMethod])
	for _, l := range extra {
		if !slices.Contains(locs, l) {
			locs = append(locs, l)
		}
	}
	// A path read through a cell the opaque forget captured is read through
	// the capture, so it is not re-read after that cell was forgotten (R2).
	covered := t.invCovered(callee)
	if t.noInvBack(orig) {
		covered = map[string]bool{} // nothing gives it back: take each location back havocked
	}
	if len(caps) > 0 {
		ps := make([]string, 0, len(caps))
		for p := range caps {
			ps = append(ps, p)
		}
		sort.Slice(ps, func(i, j int) bool { return len(ps[i]) > len(ps[j]) })
		rename := func(s string) string {
			for _, p := range ps {
				s = replacePath(s, p, caps[p])
			}
			return s
		}
		for i, l := range locs {
			locs[i] = rename(l)
		}
		// the covered keys were renamed with them, or the take-back misreads.
		// A captured slice header names the pre-call value; invAfter names the
		// post-call path, so its cells are restored here for the shape inhale.
		renamed := map[string]bool{}
		for k := range covered {
			rk := rename(k)
			if rk != k && !strings.HasPrefix(rk, quantPrefix) && sliceHeaderLoc(rk) {
				continue
			}
			renamed[rk] = true
		}
		covered = renamed
	}
	if t.litDepth > 0 {
		// A literal's body cannot name the enclosing method's parameters:
		// what it holds is package state or its own env.
		locs = slices.DeleteFunc(slices.Clone(locs), func(l string) bool {
			return !strings.Contains(l, "globals()") && !strings.Contains(l, "glob_") && !strings.Contains(l, "fval")
		})
	}
	if t.sibling[callee] || t.assumedSib[orig] {
		// It may write any global, not only what an exported door reaches.
		locs = slices.Clone(locs)
		for _, g := range t.globalNeed[t.inMethod] {
			if loc := globalLoc(g); !slices.Contains(locs, loc) {
				locs = append(locs, loc)
			}
		}
		sort.Strings(locs)
	}
	if !opaque {
		// Non-private locals (e.g. `a := &A{x: 1}; held = a; sort.Sort(d)` or
		// `b := &Box{secret: 42}; Exported = b; cb()`) hold freshly allocated
		// permissions absent from the method's requires, so reentrantState's
		// contract scan does not see them. Walk every non-private local
		// (including addressed cells and closure-allocated locals) recursively
		// through struct pointers, primitive pointers, slices, and maps to
		// havoc any reachable non-immutable heap location -- including direct
		// external writes (`*b = pkg.Box{}`, `b.Val = ...`, `*p = ...`,
		// `s[i] = ...`, `m[k] = ...`).
		addLoc := func(loc string) {
			if loc != "" && !t.immutableStructField(loc) && !slices.Contains(locs, loc) {
				locs = append(locs, loc)
			}
		}
		addWide := func(fk string) {
			if fk == "" || t.immutableStructField("x."+fk) {
				return
			}
			if t.widePending == nil {
				t.widePending = map[string]bool{}
			}
			t.widePending[fk] = true
		}
		var markWideType func(typ types.Type, wseen map[string]bool)
		markWideType = func(typ types.Type, wseen map[string]bool) {
			if typ == nil {
				return
			}
			u := types.Unalias(typ)
			switch uu := u.Underlying().(type) {
			case *types.Pointer:
				if st, ok := uu.Elem().Underlying().(*types.Struct); ok {
					owner := t.heapOwner(t.structKeyOf(uu.Elem()))
					if owner == "" || wseen[owner] {
						return
					}
					wseen[owner] = true
					for idx, f := range t.fields[owner] {
						fk := owner + "_" + f.name
						if !t.immutableStructField("x." + fk) {
							t.heapFieldsFor(owner, st, noSpan)
							addWide(fk)
						}
						ftyp := f.goTyp
						if idx < st.NumFields() && st.Field(idx).Type() != nil {
							ftyp = st.Field(idx).Type()
						}
						markWideType(ftyp, wseen)
					}
					return
				}
				if vt := t.viperOf(uu.Elem()); vt != "" {
					if pf := ptrField(vt); pf != "" && (isPreludePtrField(pf) || t.cellFields[pf] != "") {
						addWide(pf)
					}
				}
				markWideType(uu.Elem(), wseen)
			case *types.Struct:
				for i := 0; i < uu.NumFields(); i++ {
					if isRefCarrying(uu.Field(i).Type()) {
						markWideType(uu.Field(i).Type(), wseen)
					}
				}
			case *types.Array:
				if isRefCarrying(uu.Elem()) {
					markWideType(uu.Elem(), wseen)
				}
			case *types.Slice:
				if ef := t.sliceElem(u); ef != "" && (isPreludeElemField(ef) || t.elemFields[ef] != "") {
					addWide(ef)
				}
				if isRefCarrying(uu.Elem()) {
					markWideType(uu.Elem(), wseen)
				}
			case *types.Map:
				if mf := t.mapField(u); mf != "" && t.mapFields[mf] != "" {
					addWide(mf)
				}
				if isRefCarrying(uu.Elem()) {
					markWideType(uu.Elem(), wseen)
				}
			case *types.Interface:
				for _, owner := range slices.Sorted(maps.Keys(t.fields)) {
					stTyp := t.structType[owner]
					if !uu.Empty() && stTyp != nil &&
						!types.Implements(stTyp, uu) && !types.Implements(types.NewPointer(stTyp), uu) {
						continue
					}
					var st *types.Struct
					if stTyp != nil {
						st, _ = stTyp.Underlying().(*types.Struct)
					}
					for _, f := range t.fields[owner] {
						fk := owner + "_" + f.name
						if !t.immutableStructField("x." + fk) {
							if st != nil {
								t.heapFieldsFor(owner, st, noSpan)
							}
							addWide(fk)
						}
					}
					if stTyp != nil {
						markWideType(types.NewPointer(stTyp), wseen)
					}
				}
				// Both empty interfaces (`any`) and non-empty interfaces may hold
				// named slice/map/pointer implementers; include all prelude cell/elem
				// fields alongside declared custom map/cell/elem fields.
				for _, mf := range t.mapOrder {
					addWide(mf)
				}
				for _, cf := range []string{"ptr_Int", "ptr_Bool", "ptr_Str", "ptr_Ref"} {
					addWide(cf)
				}
				for _, cf := range t.cellOrder {
					if strings.HasPrefix(cf, "ptr_") {
						addWide(cf)
					}
				}
				for _, ef := range []string{"elem_Int", "elem_Bool", "elem_Str", "elem_Ref"} {
					addWide(ef)
				}
				for _, ef := range t.elemOrder {
					addWide(ef)
				}
			}
		}
		var walkLocalHeap func(expr string, typ types.Type, depth int, seen map[string]bool)
		walkLocalHeap = func(expr string, typ types.Type, depth int, seen map[string]bool) {
			if typ == nil {
				return
			}
			if depth > 32 {
				t.errorf(t.havocSpan, "re-entry across deeply nested local heap value (>32 levels) is unsupported")
				return
			}
			u := types.Unalias(typ)
			switch uu := u.Underlying().(type) {
			case *types.Pointer:
				if st, ok := uu.Elem().Underlying().(*types.Struct); ok {
					owner := t.heapOwner(t.structKeyOf(uu.Elem()))
					if owner == "" {
						return
					}
					if seen[owner] {
						// Self-referential struct (e.g. `node.next *node`): havoc every
						// mutable field of this owner type-wide so arbitrary depths
						// (`a.next.V`, `a.next.next.V`, ...) cannot keep stale facts.
						markWideType(uu, map[string]bool{})
						return
					}
					seen[owner] = true
					defer delete(seen, owner)
					for idx, f := range t.fields[owner] {
						fk := owner + "_" + f.name
						loc := expr + "." + fk
						ftyp := f.goTyp
						if idx < st.NumFields() && st.Field(idx).Type() != nil {
							ftyp = st.Field(idx).Type()
						}
						if f.cell != "" {
							// Field whose address is taken lives in its heap cell
							// (`loc.<cell>`), not in the immutable cell-pointer field `loc`.
							t.heapFieldsFor(owner, st, noSpan)
							cellLoc := loc + "." + f.cell
							addLoc(cellLoc)
							if ftyp != nil {
								walkLocalHeap(cellLoc, ftyp, depth+1, seen)
							}
							continue
						}
						t.heapFieldsFor(owner, st, noSpan)
						addLoc(loc)
						if ftyp != nil {
							walkLocalHeap(loc, ftyp, depth+1, seen)
						}
					}
					return
				}
				if vt := t.viperOf(uu.Elem()); vt != "" {
					pf := ptrField(vt)
					loc := expr + "." + pf
					if pf != "" {
						addLoc(loc)
					}
					if _, isPtr := uu.Elem().Underlying().(*types.Pointer); isPtr {
						walkLocalHeap(loc, uu.Elem(), depth+1, seen)
					} else if isSliceType(uu.Elem()) || isMapType(uu.Elem()) {
						walkLocalHeap(loc, uu.Elem(), depth+1, seen)
					} else if _, isIf := uu.Elem().Underlying().(*types.Interface); isIf {
						walkLocalHeap(loc, uu.Elem(), depth+1, seen)
					}
				}
			case *types.Struct:
				// Value struct (ADT `Owner_v`): project each reference-carrying
				// field through its ADT destructor and recurse into reachable heap.
				key := ""
				if vt := t.types[expr]; strings.HasSuffix(vt, "_v") {
					key = strings.TrimSuffix(vt, "_v")
				}
				if key == "" {
					if dot := strings.LastIndex(expr, "."); dot >= 0 {
						if vt := t.types[expr[dot+1:]]; strings.HasSuffix(vt, "_v") {
							key = strings.TrimSuffix(vt, "_v")
						}
					}
				}
				if key == "" {
					if adt := t.adtFor(u); strings.HasSuffix(adt, "_v") {
						key = strings.TrimSuffix(adt, "_v")
					}
				}
				if key == "" {
					return
				}
				for i := 0; i < uu.NumFields(); i++ {
					fld := uu.Field(i)
					if !isRefCarrying(fld.Type()) {
						continue
					}
					proj := expr + "." + destructor(key, fld.Name())
					walkLocalHeap(proj, fld.Type(), depth+1, seen)
				}
			case *types.Array:
				// Fixed-size array (`Seq[T]`): recurse into elements when they carry
				// references (e.g. `[1]*Box`, `[2]Wrap`).
				if !isRefCarrying(uu.Elem()) {
					return
				}
				n := uu.Len()
				if n <= 16 {
					for i := int64(0); i < n; i++ {
						walkLocalHeap(fmt.Sprintf("%s[%d]", expr, i), uu.Elem(), depth+1, seen)
					}
				} else {
					t.errorf(t.havocSpan, "re-entry across a local array of %d reference-carrying elements is unsupported", n)
				}
			case *types.Slice:
				if ef := t.sliceElem(u); ef != "" {
					if q := t.sliceArgElem(expr, u, true); q != "" {
						// Guard nested slice bases (e.g. `w.Wrap_s` or `s_c.ptr_Ref`)
						// so the else-arm exhale is well-formed when the parent is null
						// or unframed.
						if strings.Contains(expr, ".") {
							parts := splitTopDot(expr)
							var conds []string
							seenC := map[string]bool{}
							guardLocExpr(expr, isHeapFieldAccess(expr), false, &conds, seenC)
							if len(conds) > 0 && len(parts) > 0 {
								inner := strings.TrimPrefix(q, quantPrefix)
								q = quantPrefix + "(" + strings.Join(conds, " && ") + " ==> " + inner + ")"
							}
						}
						if !slices.Contains(locs, q) {
							locs = append(locs, q)
						}
					}
				}
				if isRefCarrying(uu.Elem()) {
					markWideType(uu.Elem(), map[string]bool{})
				}
			case *types.Map:
				if mf := t.mapField(u); mf != "" {
					addLoc(expr + "." + mf)
				}
				if isRefCarrying(uu.Elem()) {
					markWideType(uu.Elem(), map[string]bool{})
				}
			case *types.Interface:
				markWideType(uu, map[string]bool{})
			}
		}
		t.refuseUntypedLocals()
		for _, n := range slices.Sorted(maps.Keys(t.localGo)) {
			if objs := t.localObj[n]; len(objs) > 0 {
				allPriv := true
				for _, o := range objs {
					if !t.private[o] {
						allPriv = false
						break
					}
				}
				if allPriv {
					continue
				}
			}
			if key, ok := t.boxedStruct[n]; ok {
				base := t.cellName(n)
				if loc, ok := t.boxCell[n]; ok {
					base = loc
				}
				if st := t.structType[key]; st != nil && (t.locals[base] || strings.Contains(base, ".")) {
					walkLocalHeap(base, types.NewPointer(st), 0, map[string]bool{})
				}
				continue
			}
			if pf, ok := t.boxed[n]; ok {
				cell := t.cellName(n)
				if t.locals[cell] {
					cellLoc := cell + "." + pf
					addLoc(cellLoc)
					for _, typ := range t.typesThatFit(t.localGo[n], t.captureType(cellLoc)) {
						walkLocalHeap(cellLoc, typ, 0, map[string]bool{})
					}
				}
				continue
			}
			if _, ok := t.boxedArr[n]; ok {
				hdr := t.cellName(n)
				if loc, captured := t.arrCell[n]; captured {
					hdr = loc
				}
				if t.locals[hdr] || strings.Contains(hdr, ".") {
					for _, typ := range t.localGo[n] {
						if arr, ok := nonNil(typ).Underlying().(*types.Array); ok {
							walkLocalHeap(hdr, types.NewSlice(arr.Elem()), 0, map[string]bool{})
						}
					}
				}
				continue
			}
			v := ident(n)
			if r, ok := t.rename[n]; ok {
				v = r
			}
			if !t.locals[v] {
				continue
			}
			for _, typ := range t.typesThatFit(t.localGo[n], t.types[v]) {
				if !isRefCarrying(typ) {
					continue
				}
				walkLocalHeap(v, typ, 0, map[string]bool{})
			}
		}
	}
	// What the invariant grants is given back by invAfter's inhale of it;
	// taking it back here as well would hold it twice, a contradiction.
	why := "a call through an interface can re-enter and change this"
	if t.assumedSib[orig] {
		why = "an assumed same-package call may write any global"
	}
	if !opaque && len(t.widePending) > 0 {
		if t.loopQuant > 0 {
			t.widePending = nil
			t.errorf(t.havocSpan, "an opaque call inside a loop with a quantified invariant: this is unsupported")
		} else {
			// A predicate on a field, Tree(x.f), is given up while x.f can
			// still be read, and taken back once every field is forgotten.
			preds, rest := splitPreds(locs)
			held := t.givePreds(preds, pre, indent, why)
			t.emitWideForget(pre, indent, why)
			t.havocLocList(rest, covered, pre, indent, why)
			takePreds(preds, held, covered, pre, indent)
			return
		}
	}
	if opaque {
		// The opaque forget takes every field of these. One the invariant gives
		// back must still be given up here, or it would be held twice.
		locs = slices.DeleteFunc(slices.Clone(locs), func(l string) bool { return t.keptCells[l] && !covered[l] })
	}
	t.havocLocList(locs, covered, pre, indent, why)
}

// refuseUntypedLocals: the walk at re-entry goes by recorded Go types, so a
// reference held in a local with none would keep its facts across the call.
func (t *translator) refuseUntypedLocals() {
	for _, n := range t.opaqueNames() {
		if _, tmp := t.refTemps[n]; tmp || n == "_" || len(t.localGo[n]) > 0 || t.declaredResultGo(n) != nil {
			continue
		}
		if base, ok := trimDerived(n, "_c"); ok && len(t.localGo[base]) > 0 {
			continue // the cell of a boxed local, walked under the local's name
		}
		if vt := t.types[ident(n)]; vt == "Ref" || strings.HasSuffix(vt, "_v") || strings.HasPrefix(vt, "Seq[") && vt != "Seq[Int]" {
			t.errorf(t.havocSpan, "a call that may re-enter could write through %s, whose Go type is unknown, which is unsupported", n)
		}
	}
}

// globalCellRef: l is the field holding an addressed global's cell. Only init
// holds it whole (globalTermsFor gives every other method half, so Silicon
// rejects a write), so no call changes it; forgetting it strands the value.
func (t *translator) globalCellRef(l string) bool {
	if !strings.HasPrefix(l, "globals().glob_") {
		return false
	}
	for g, cell := range t.globalCell { // keyed by Gno name; the field is mangled
		if cell != "" && globalLoc(g) == l {
			return true
		}
	}
	return false
}

// havocLocList forgets and re-assumes the given locations: each is exhaled
// then inhaled back over an arbitrary value, so the model stops knowing it.
// covered marks locations the invariant already grants back, so they are not
// re-inhaled here. forget/quant-prefixed slice and map terms are exhaled and
// inhaled whole; a nested location is handled by havocNested. why is the
// comment on each emitted line.
func (t *translator) havocLocList(locs []string, covered map[string]bool, pre *[]string, indent, why string) {
	// Grant terms are dropped: an unexhaled inhale would hold a cell twice.
	locs = slices.DeleteFunc(slices.Clone(locs), func(l string) bool {
		return strings.HasPrefix(l, grantPrefix) || t.globalCellRef(l)
	})
	var arrLen map[string]int64
	locs = slices.DeleteFunc(slices.Clone(locs), func(l string) bool {
		if !strings.HasPrefix(l, arrayLenPrefix) {
			return false
		}
		rest := strings.TrimPrefix(l, arrayLenPrefix)
		if nStr, expr, ok := strings.Cut(rest, ":"); ok {
			if n, err := strconv.ParseInt(nStr, 10, 64); err == nil {
				if arrLen == nil {
					arrLen = map[string]int64{}
				}
				arrLen[expr] = n
			}
		}
		return true
	})
	var keep []string
	locs = slices.DeleteFunc(slices.Clone(locs), func(l string) bool {
		if strings.HasPrefix(l, keepPrefix) {
			keep = append(keep, strings.TrimPrefix(l, keepPrefix))
			return true
		}
		return false
	})
	var quant []string
	var quantBack []bool
	locs = slices.DeleteFunc(slices.Clone(locs), func(l string) bool {
		if strings.HasPrefix(l, quantPrefix) {
			quant = append(quant, strings.TrimPrefix(l, quantPrefix))
			quantBack = append(quantBack, !covered[accLocation(l)])
			return true
		}
		return false
	})
	// A quantified element forget takes what the function holds, not full
	// permission: the cells are frozen first, so the take-back is the same set.
	quantEx := make([]string, len(quant))
	quantIn := make([]string, len(quant))
	// A predicate on a field, Tree(x.f), is read through x.f: it too is
	// given up before the fields and taken back after them.
	preds, locs := splitPreds(locs)
	// The deep reach is forgotten then taken straight back, before the elements
	// it reads through are re-aimed, so the caller keeps its own top-level
	// structure (the element or map value) with unknown values.
	for _, k := range keep {
		*pre = append(*pre, indent+"exhale "+k+" // "+why)
		*pre = append(*pre, indent+"inhale "+k+" // "+why)
	}
	for i, q := range quant {
		snap, ex, in, label, g, ok := t.freezeQuant(pre, indent, q)
		if ok {
			// The guarded arm takes the snapshot amount; the other keeps the
			// full term, whose exhale fails safe when the header is not held
			// (a caller holding arr/off/len but not cap must not keep every
			// element value across the call).
			*pre = append(*pre, indent+"if ("+g+") {")
			if snap != "" {
				*pre = append(*pre, indent+"  inhale "+snap)
			}
			*pre = append(*pre, indent+"  label "+label+" // "+why)
			*pre = append(*pre, indent+"  exhale "+ex+" // "+why)
			if quantBack[i] {
				*pre = append(*pre, indent+"  inhale "+in)
			}
			*pre = append(*pre, indent+"} else {")
			*pre = append(*pre, indent+"  exhale "+q+" // "+why)
			if quantBack[i] {
				*pre = append(*pre, indent+"  inhale "+q)
			}
			*pre = append(*pre, indent+"}")
		} else {
			ex, in = q, q
			*pre = append(*pre, indent+"exhale "+ex+" // "+why)
			if quantBack[i] {
				*pre = append(*pre, indent+"inhale "+in)
			}
		}
		quantEx[i], quantIn[i] = ex, in
	}
	held := t.givePreds(preds, pre, indent, why)
	// a slice header taken back is still a slice header
	var shapes, shapeBase []string
	for _, l := range locs {
		if base, ok := strings.CutSuffix(l, ".slice_off"); ok {
			shapeBase = append(shapeBase, base)
			shapes = append(shapes, fmt.Sprintf("%s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap", base, base, base, base))
		}
	}
	defer func() {
		takePreds(preds, held, covered, pre, indent)
		for i, sh := range shapes {
			if covered[shapeBase[i]+".slice_off"] {
				// its header comes back with the invariant: read it after
				t.pendingShapes = append(t.pendingShapes, indent+"inhale "+sh)
				continue
			}
			if b := shapeBase[i]; t.capturedVar[b] {
				// a package variable an earlier call re-aimed: its header may not be held
				sh = fmt.Sprintf("perm(%s.slice_off) > none && perm(%s.slice_len) > none && perm(%s.slice_cap) > none ==> %s", b, b, b, sh)
			}
			*pre = append(*pre, indent+"inhale "+sh)
		}
		_ = quantIn
	}()
	defer func() { *pre = append(*pre, t.globalLenFacts(locs, covered, indent)...) }()
	if nestedLocs(locs) || hasADTOrIndexLoc(locs) {
		t.havocNested(locs, arrLen, covered, pre, indent, why)
		return
	}
	for _, loc := range locs {
		p := t.escapeDerived(fmt.Sprintf("held%d", t.tmp))
		t.tmp++
		*pre = append(*pre, indent+"var "+p+": Perm", indent+p+" := perm("+loc+")")
		*pre = append(*pre, indent+"exhale acc("+loc+", "+p+") // "+why)
		if !covered[loc] {
			*pre = append(*pre, indent+"inhale acc("+loc+", "+p+")")
			if n, ok := arrLen[loc]; ok {
				*pre = append(*pre, fmt.Sprintf("%sinhale |%s| == %d // %s", indent, loc, n, why))
			}
		}
	}
}

// globalLenFacts keeps what a write cannot change: the length of each package
// array in locs, which its type fixes. A share not held cannot be read.
func (t *translator) globalLenFacts(locs []string, covered map[string]bool, indent string) []string {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	var out []string
	for _, g := range slices.Sorted(maps.Keys(t.globals)) {
		loc := globalLoc(g)
		v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var)
		if !ok || covered[loc] || !slices.Contains(locs, loc) || !strings.HasPrefix(t.globals[g], "Seq[") {
			continue
		}
		if n := arrayLen(v.Type()); n >= 0 {
			out = append(out, fmt.Sprintf("%sinhale perm(%s) > none ==> |%s| == %d", indent, loc, loc, n))
		}
	}
	return out
}

// splitPreds takes the predicate instances out of locs.
func splitPreds(locs []string) (preds, rest []string) {
	for _, l := range locs {
		if rePredInst.MatchString(l) && strings.HasSuffix(l, ")") && !strings.HasPrefix(l, "globals()") {
			preds = append(preds, l)
		} else {
			rest = append(rest, l)
		}
	}
	return preds, rest
}

// givePreds gives up what is held of each predicate, one at a time: two
// instances may be one (a predicate may be held twice over), and the second
// then reads what the first left. It returns the variables holding the shares.
func (t *translator) givePreds(preds []string, pre *[]string, indent, why string) []string {
	var held []string
	for _, l := range preds {
		p := t.escapeDerived(fmt.Sprintf("held%d", t.tmp))
		t.tmp++
		held = append(held, p)
		amount := "perm(" + l + ")"
		if sh := t.reentrantHavoc[shareKey(t.inMethod, l)]; len(sh) == 1 && len(preds) > 1 {
			amount = sh[0]
		}
		*pre = append(*pre, indent+"var "+p+": Perm", indent+p+" := "+amount,
			indent+"exhale acc("+l+", "+p+") // "+why)
	}
	return held
}

func takePreds(preds, held []string, covered map[string]bool, pre *[]string, indent string) {
	for i, l := range preds {
		if !covered[l] {
			*pre = append(*pre, indent+"if ("+held[i]+" > none) { inhale acc("+l+", "+held[i]+") }")
		}
	}
}

// pathReadable: what must hold for every step of path to be read, and with end
// for its value to be non-null too. A step out of a struct value (an ADT
// destructor) holds no ticket, and the value it is read from is never null.
func (t *translator) pathReadable(path string, end bool) []string {
	parts := splitTopDot(path)
	value := func(i int) bool { return i+1 < len(parts) && t.adtDestructor(strings.Join(parts[:i+2], ".")) }
	var conds []string
	cur := parts[0]
	if i := strings.IndexByte(cur, '('); i > 0 && strings.Contains(cur[i:], ".") {
		// a value taken out of an interface: the cell that holds it is read first
		conds = t.pathReadable(cur[i+1:len(cur)-1], false)
	}
	if cur != "globals()" && !value(0) && (end || len(parts) > 1) {
		conds = append(conds, cur+" != null")
	}
	for i := 1; i < len(parts); i++ {
		cur += "." + parts[i]
		if !t.adtDestructor(cur) {
			conds = append(conds, "perm("+cur+") > none")
		}
		if !value(i) && (end || i+1 < len(parts)) {
			conds = append(conds, cur+" != null")
		}
	}
	return conds
}

// freezeQuant captures the slice header a quantified forget ranges over, so
// the exhale and its take-back name the same cells; it returns the exhaled and
// inhaled texts and a fresh label. ok is false for a term whose range is not
// one slice header (a map, or a nested quantifier): it is emitted as today.
func (t *translator) freezeQuant(pre *[]string, indent, term string) (snap, ex, in, label, g string, ok bool) {
	// A snapshot inside any loop crashes or hangs the prover, whatever
	// permission the function or loop carries. Refuse the forget, always and
	// before any parse: no shape of the term makes a snapshot safe there.
	if t.loopQuant > 0 {
		t.errorf(t.havocSpan, "an opaque call inside a loop with a quantified invariant: this is unsupported")
		return "", "", "", "", "", false
	}
	at := strings.Index(term, "(forall ")
	if at < 0 || strings.Count(term, "forall ") != 1 {
		return "", "", "", "", "", false
	}
	after := term[at+len("(forall "):]
	colon := strings.Index(after, ": Int :: ")
	if colon <= 0 {
		return "", "", "", "", "", false
	}
	v := after[:colon]
	body := after[colon+len(": Int :: "):]
	arrow := strings.Index(body, " ==> ")
	if arrow < 0 {
		return "", "", "", "", "", false
	}
	sa := strings.Index(body, ".slice_arr,")
	if sa < 0 {
		return "", "", "", "", "", false
	}
	open := strings.LastIndex(body[:sa], "aloc(")
	if open < 0 {
		return "", "", "", "", "", false
	}
	base := body[open+len("aloc(") : sa]
	if base == "" || strings.Contains(base, "aloc(") || strings.ContainsAny(base, "[]{},") ||
		regexp.MustCompile(`\b`+regexp.QuoteMeta(v)+`\b`).MatchString(base) ||
		!strings.Contains(body[:arrow], base+".slice_") {
		return "", "", "", "", "", false
	}
	// A relative index (aloc(A, OFFSET + q)) is what makes the snapshot
	// fragile: inside a loop invariant that itself carries a quantified
	// element permission it crashes the prover, and with an explicit amount
	// it cannot take the held amount at all. Refuse both, never crash.
	elemTerm := body[arrow+len(" ==> "):]
	rel, explicit := relativeIndexed(elemTerm, base, v)
	if rel && explicit {
		t.errorf(t.havocSpan, "an opaque call over a quantified permission with a relative index and an explicit amount: this is unsupported")
		return "", "", "", "", "", false
	}
	a := t.freshNamed("opqh", "Ref")
	o := t.freshNamed("opqh", "Int")
	n := t.freshNamed("opqh", "Int")
	c := t.freshNamed("opqh", "Int")
	g = t.freshNamed("opqg", "Bool")
	baseGuard := base + " != null"
	if strings.Contains(base, ".") {
		baseGuard = strings.Join(t.pathReadable(base, true), " && ")
		if baseGuard == "" {
			baseGuard = "true"
		}
	}
	*pre = append(*pre,
		indent+"var "+a+": Ref",
		indent+"var "+o+": Int",
		indent+"var "+n+": Int",
		indent+"var "+c+": Int",
		indent+"var "+g+": Bool",
		indent+"if ("+baseGuard+") {",
		indent+"  if (perm("+base+".slice_arr) > none && perm("+base+".slice_off) > none && perm("+base+".slice_len) > none && perm("+base+".slice_cap) > none) {",
		indent+"    "+g+" := true",
		indent+"    "+a+" := "+base+".slice_arr",
		indent+"    "+o+" := "+base+".slice_off",
		indent+"    "+n+" := "+base+".slice_len",
		indent+"    "+c+" := "+base+".slice_cap",
		indent+"  } else {",
		indent+"    "+g+" := false",
		indent+"    "+a+" := null",
		indent+"    "+o+" := 0",
		indent+"    "+n+" := 0",
		indent+"    "+c+" := 0",
		indent+"  }",
		indent+"} else {",
		indent+"  "+g+" := false",
		indent+"  "+a+" := null",
		indent+"  "+o+" := 0",
		indent+"  "+n+" := 0",
		indent+"  "+c+" := 0",
		indent+"}",
	)
	// A union or struct-value term's own header guard is the capture's guard
	// now: keeping it would ask permission to a local, not the cells the term names.
	guard := "perm(" + base + ".slice_arr) > none && perm(" + base + ".slice_off) > none && perm(" + base + ".slice_len) > none && perm(" + base + ".slice_cap) > none ==> "
	frozen := strings.Replace(term, guard, "", 1)
	anyGuard := sliceAnyHeaderGuard(base) + " ==> "
	frozen = strings.Replace(frozen, anyGuard, "", 1)
	for _, f := range []struct{ field, name string }{
		{"arr", a}, {"off", o}, {"len", n}, {"cap", c},
	} {
		re := regexp.MustCompile(`(^|[^A-Za-z0-9_.])` + regexp.QuoteMeta(base) + `\.slice_` + f.field + `\b`)
		frozen = re.ReplaceAllString(frozen, "${1}"+f.name)
	}
	if !regexp.MustCompile(`^[A-Za-z_]\w*$`).MatchString(base) {
		frozen = regexp.MustCompile(`(^|[^A-Za-z0-9_.])`+regexp.QuoteMeta(base)+` != null`).
			ReplaceAllString(frozen, "${1}"+a+" != null")
	}
	label = fmt.Sprintf("opq_l%d", t.tmp)
	sk := fmt.Sprintf("opqs%d", t.tmp)
	fn := "opqP_" + label
	t.tmp++
	snap, ex, in = snapQuant(frozen, v, sk, fn)
	if snap == "" {
		// An explicit amount is the one the contract hands over: frozen like
		// any other term, but taken as written rather than read from a cell.
		ex, in = frozen, frozen
	} else {
		t.opqPFns = append(t.opqPFns, fn)
		*pre = append(*pre, indent+"var "+sk+": Ref", indent+sk+" := new()")
	}
	return snap, ex, in, label, g, true
}

// snapQuant takes the amount a quantified forget gives up from an
// uninterpreted function of a fresh per-execution token, so the take-back is
// the same amount at the same cells and two executions cannot contradict.
func snapQuant(term, bound, sk, fn string) (snap, ex, in string) {
	reBound := regexp.MustCompile(`\b` + regexp.QuoteMeta(bound) + `\b`)
	var sb, eb strings.Builder
	any := false
	for i := 0; i < len(term); {
		j := strings.Index(term[i:], "acc(")
		if j < 0 {
			sb.WriteString(term[i:])
			eb.WriteString(term[i:])
			break
		}
		j += i
		sb.WriteString(term[i:j])
		eb.WriteString(term[i:j])
		open := j + len("acc(")
		shut := closeParen(term, open)
		if shut <= open {
			sb.WriteString(term[j:])
			eb.WriteString(term[j:])
			break
		}
		args := term[open : shut-1]
		loc, amount := args, ""
		if k := topComma(args); k >= 0 {
			loc, amount = args[:k], strings.TrimSpace(args[k+1:])
		}
		if !reBound.MatchString(loc) || amount != "" {
			// Not under the quantifier (a plain cell), or an explicit amount
			// the term already knows: left exactly as it is written.
			sb.WriteString(term[j:shut])
			eb.WriteString(term[j:shut])
			i = shut
			continue
		}
		// The index identifies the cell within one term (one array, one
		// field), and unlike the cell ref it keeps the amount a plain Int.
		key, ok := alocIndex(loc)
		if !ok {
			sb.WriteString(term[j:shut])
			eb.WriteString(term[j:shut])
			i = shut
			continue
		}
		if any {
			// Two cells under one key would assume their amounts are equal:
			// keep the whole term as written (full amount, fails safely).
			return "", "", ""
		}
		amount = fn + "(" + sk + ", " + key + ")"
		eb.WriteString("acc(" + loc + ", " + amount + ")")
		sb.WriteString(amount + " == perm(" + loc + ")")
		any = true
		i = shut
	}
	if !any {
		return "", "", ""
	}
	return sb.String(), eb.String(), eb.String()
}

// alocIndex is the index argument of a location that is one array cell's
// field, aloc(a, i).f: the key a forget's snapshot is stored under.
func alocIndex(loc string) (string, bool) {
	open := len("aloc(")
	if !strings.HasPrefix(loc, "aloc(") {
		return "", false
	}
	shut := closeParen(loc, open)
	if shut <= open || shut > len(loc) {
		return "", false
	}
	args := loc[open : shut-1]
	k := topComma(args)
	if k < 0 {
		return "", false
	}
	idx := strings.TrimSpace(args[k+1:])
	return idx, idx != ""
}

// relativeIndexed reports a quantified element permission written over a
// relative index, aloc(A, O + q), and whether its amount is explicit. Those
// are the terms the held-amount snapshot cannot take without a second domain
// function, which crashes the prover here.
func relativeIndexed(acc, base, v string) (rel, explicit bool) {
	at := strings.Index(acc, "acc(")
	if at < 0 {
		return false, false
	}
	open := at + len("acc(")
	shut := closeParen(acc, open)
	if shut <= open || shut > len(acc) {
		return false, false
	}
	inner := acc[open : shut-1]
	if k := topComma(inner); k >= 0 {
		inner, explicit = inner[:k], true
	}
	return alocRelative("acc("+inner+")", base, v), explicit
}

// alocArgs is the text between aloc( and its closing parenthesis.
func alocArgs(loc string) (string, bool) {
	open := len("aloc(")
	shut := closeParen(loc, open)
	if shut <= open || shut > len(loc) {
		return "", false
	}
	return loc[open : shut-1], true
}

// alocRelative reports aloc(A, O + q) or aloc(A, q + O), whatever the
// spacing and however the operands are parenthesized.
func alocRelative(acc, base, v string) bool {
	loc := accLocation(acc)
	args, ok := alocArgs(loc)
	if !ok {
		return false
	}
	k := topComma(args)
	if k < 0 || strings.TrimSpace(args[:k]) != base+".slice_arr" {
		return false
	}
	return relativeSum(indexOperand(args[k+1:]), base+".slice_off", v)
}

func relativeSum(idx, off, v string) bool {
	depth := 0
	for i, r := range idx {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '+':
			if depth != 0 {
				continue
			}
			l, r := indexOperand(idx[:i]), indexOperand(idx[i+1:])
			return (l == off && r == v) || (l == v && r == off)
		}
	}
	return false
}

// indexOperand drops outer parentheses and whitespace from one side of a sum.
func indexOperand(s string) string {
	s = strings.TrimSpace(s)
	for len(s) >= 2 && s[0] == '(' && closeParen(s, 1) == len(s) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// topComma is the index of the first comma outside every bracket, or -1.
func topComma(s string) int {
	depth := 0
	for i, r := range s {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// nestedLocs: some location is read through another (x.f and x.f.g).
func nestedLocs(locs []string) bool {
	for _, a := range locs {
		for _, b := range locs {
			if strings.HasPrefix(b, a+".") || strings.HasPrefix(b, a+"[") {
				return true
			}
		}
	}
	return false
}

func hasADTOrIndexLoc(locs []string) bool {
	for _, l := range locs {
		if strings.Contains(l, "[") || strings.Contains(l, "_v_") {
			return true
		}
	}
	return false
}

// splitTopDot splits s on '.' at parenthesis/bracket depth 0.
func splitTopDot(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case '.':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

// splitTopComma splits s on ',' at parenthesis/bracket depth 0.
func splitTopComma(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	return parts
}

// parseIndexedSeg splits `head[i][j]` into head and top-level index strings.
func parseIndexedSeg(seg string) (string, []string) {
	first := -1
	pdepth := 0
	for i := 0; i < len(seg); i++ {
		switch seg[i] {
		case '(':
			pdepth++
		case ')':
			if pdepth > 0 {
				pdepth--
			}
		case '[':
			if pdepth == 0 {
				first = i
			}
		}
		if first >= 0 {
			break
		}
	}
	if first < 0 || !strings.HasSuffix(seg, "]") {
		return seg, nil
	}
	head := seg[:first]
	var idxs []string
	i := first
	for i < len(seg) && seg[i] == '[' {
		depth := 0
		end := -1
		for j := i; j < len(seg); j++ {
			switch seg[j] {
			case '[', '(':
				depth++
			case ']', ')':
				depth--
				if depth == 0 && seg[j] == ']' {
					end = j
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return seg, nil
		}
		idxs = append(idxs, seg[i+1:end])
		i = end + 1
	}
	if i != len(seg) {
		return seg, nil
	}
	return head, idxs
}

// isHeapFieldAccess reports whether expr's outermost depth-0 access is a heap field
// (not an ADT `_v_` destructor and not an index).
func isHeapFieldAccess(expr string) bool {
	parts := splitTopDot(expr)
	if len(parts) < 2 {
		return false
	}
	last := parts[len(parts)-1]
	return !strings.Contains(last, "_v_") && !strings.Contains(last, "[")
}

// guardLocExpr appends well-formedness guards for expr (intermediate perm > none,
// Ref != null before heap-field deref, and Seq index bounds) to conds.
func guardLocExpr(expr string, needPerm, needNonNull bool, conds *[]string, seen map[string]bool) {
	add := func(c string) {
		if c != "" && !seen[c] {
			seen[c] = true
			*conds = append(*conds, c)
		}
	}
	parts := splitTopDot(expr)
	var cur strings.Builder
	for idx, seg := range parts {
		if idx > 0 {
			cur.WriteByte('.')
		}
		// Check for a top-level call head such as `unbox_T(inner)` or `aloc(a, i)`.
		if idx == 0 && strings.HasSuffix(seg, ")") {
			if lp := strings.IndexByte(seg, '('); lp > 0 {
				inner := strings.TrimSpace(seg[lp+1 : len(seg)-1])
				if inner != "" {
					for _, arg := range splitTopComma(inner) {
						if strings.ContainsAny(arg, ".[") {
							guardLocExpr(arg, isHeapFieldAccess(arg), false, conds, seen)
						}
					}
				}
				cur.WriteString(seg)
				if seg != "globals()" && !strings.HasPrefix(seg, "aloc(") && !strings.HasSuffix(seg, "()") {
					if idx+1 < len(parts) {
						nextHead, _ := parseIndexedSeg(parts[idx+1])
						if !strings.Contains(nextHead, "_v_") {
							add(seg + " != null")
						}
					}
				}
				continue
			}
		}
		head, idxs := parseIndexedSeg(seg)
		if len(idxs) > 0 {
			base := cur.String() + head
			if idx > 0 && !strings.Contains(head, "_v_") {
				add("perm(" + base + ") > none")
			}
			for _, idxStr := range idxs {
				add("0 <= " + idxStr + " && " + idxStr + " < |" + base + "|")
				base = base + "[" + idxStr + "]"
			}
			cur.WriteString(seg)
			if idx+1 < len(parts) {
				nextHead, _ := parseIndexedSeg(parts[idx+1])
				if !strings.Contains(nextHead, "_v_") {
					add(cur.String() + " != null")
				}
			}
			continue
		}
		cur.WriteString(seg)
		if idx == 0 {
			if seg != "globals()" && !strings.HasSuffix(seg, "()") {
				if idx+1 < len(parts) {
					nextHead, _ := parseIndexedSeg(parts[idx+1])
					if !strings.Contains(nextHead, "_v_") {
						add(seg + " != null")
					}
				}
			}
		} else {
			if !strings.Contains(seg, "_v_") && (idx < len(parts)-1 || needPerm) {
				add("perm(" + cur.String() + ") > none")
			}
			if idx+1 < len(parts) {
				nextHead, _ := parseIndexedSeg(parts[idx+1])
				if !strings.Contains(nextHead, "_v_") {
					add(cur.String() + " != null")
				}
			}
		}
	}
	if needNonNull {
		add(expr + " != null")
	}
}

// locSafetyGuard builds well-formedness guards for a nested/ADT/indexed heap
// location (e.g. `o.outerVal_in.Wrap_v_B.Box_V`, `w.Wrap_v_B.Box_V`, or
// `arr[0].Box_V`): ensures intermediate heap fields have perm > none, Seq indices
// are in bounds, and the final receiver is non-null.
func locSafetyGuard(loc string) string {
	parts := splitTopDot(loc)
	if len(parts) < 2 {
		return ""
	}
	recv := strings.Join(parts[:len(parts)-1], ".")
	if recv == "globals()" || isIdent(recv) {
		return ""
	}
	var conds []string
	seen := map[string]bool{}
	guardLocExpr(recv, isHeapFieldAccess(recv), true, &conds, seen)
	return strings.Join(conds, " && ")
}

// valueReceiver: loc is a field of a reference read out of a struct value, with
// no heap read on the way, and its guard only says that reference is not null.
func (t *translator) valueReceiver(loc, guard string) bool {
	parts := splitTopDot(loc)
	recv := strings.Join(parts[:len(parts)-1], ".")
	if guard != recv+" != null" || !reValueRoot.MatchString(parts[0]) {
		return false
	}
	for i := 2; i < len(parts); i++ {
		if !t.adtDestructor(strings.Join(parts[:i], ".")) {
			return false
		}
	}
	return len(parts) > 2
}

var reValueRoot = regexp.MustCompile(`^(unbox_\w+\(\w+\)|\w+)$`)

// mayShareCell marks each place whose cell a later place may also name (the
// same field of another base): the later one is given up first, so what is left
// to give up must be read then. Not when an invariant gives one of them back:
// the other would take the shared cell back a second time.
func mayShareCell(locs []string, covered map[string]bool) []bool {
	out := make([]bool, len(locs))
	field := func(l string) string { return l[strings.LastIndexByte(l, '.')+1:] }
	given := map[string]bool{}
	for _, l := range locs {
		given[field(l)] = given[field(l)] || covered[l]
	}
	seen := map[string]bool{}
	for i := len(locs) - 1; i >= 0; i-- {
		f := field(locs[i])
		out[i] = seen[f] && !given[f]
		seen[f] = true
	}
	return out
}

// havocNested forgets locations read through one another: every share is
// read while all are held, the deepest is given up first, and each is
// taken back outermost first, so x.f.g is the field of x.f's new value.
// One whose parent is not held is not even read: x.f could not be.
func (t *translator) havocNested(locs []string, arrLen map[string]int64, covered map[string]bool, pre *[]string, indent, why string) {
	held := make([]string, len(locs))
	guard := make([]string, len(locs))
	late := mayShareCell(locs, covered)
	readOf := make([]string, len(locs))
	parent := make([]bool, len(locs))
	for i, loc := range locs {
		held[i] = t.escapeDerived(fmt.Sprintf("held%d", t.tmp))
		t.tmp++
		*pre = append(*pre, indent+"var "+held[i]+": Perm")
		for j := i - 1; j >= 0; j-- {
			if strings.HasPrefix(loc, locs[j]+".") || strings.HasPrefix(loc, locs[j]+"[") {
				guard[i] = held[j] + " > none"
				parent[j] = true
				break
			}
		}
		if strings.Contains(loc, "[") || strings.Contains(loc, "_v_") {
			if sg := locSafetyGuard(loc); sg != "" {
				if guard[i] == "" {
					guard[i] = sg
				} else {
					guard[i] = guard[i] + " && " + sg
				}
			}
		}
		read := "perm(" + loc + ")"
		if guard[i] != "" {
			read = "(" + guard[i] + " ? " + read + " : none)"
		}
		readOf[i] = read
		*pre = append(*pre, indent+held[i]+" := "+read)
	}
	// What a guard above asks of a parent is what was held at the start; what
	// is given up and taken back may be less.
	amount := slices.Clone(held)
	for i, loc := range locs {
		if guard[i] != "" && t.valueReceiver(loc, guard[i]) {
			guard[i] = "" // a null receiver held nothing: no share moves, no branch
		}
	}
	wrap := func(i int, stmt string) string {
		if guard[i] == "" {
			return indent + stmt
		}
		return indent + "if (" + guard[i] + ") {\n" + indent + "  " + stmt + "\n" + indent + "}"
	}
	for i := len(locs) - 1; i >= 0; i-- {
		if late[i] {
			if parent[i] {
				amount[i] = t.escapeDerived(held[i] + "_left")
				*pre = append(*pre, indent+"var "+amount[i]+": Perm")
			}
			*pre = append(*pre, indent+amount[i]+" := "+readOf[i])
		}
		*pre = append(*pre, wrap(i, "exhale acc("+locs[i]+", "+amount[i]+") // "+why))
	}
	// A re-inhaled array field's element cells need the array's length, which
	// an arbitrary value of the field's type still has.
	bases := slices.Sorted(maps.Keys(arrLen))
	seenLen := map[string]bool{}
	for i, loc := range locs {
		if !covered[loc] {
			for _, base := range bases {
				if seenLen[base] || !strings.HasPrefix(loc, base+"[") {
					continue
				}
				*pre = append(*pre, indent+fmt.Sprintf("inhale |%s| == %d // %s", base, arrLen[base], why))
				seenLen[base] = true
			}
			// Guard only nested locations whose parent permission may be none;
			// top-level locations already exhaled unguarded above, and
			// inhale acc(x.f, none) is a no-op without forking symbolic execution.
			if guard[i] == "" {
				*pre = append(*pre, indent+"inhale acc("+loc+", "+amount[i]+")")
			} else {
				*pre = append(*pre, indent+"if ("+guard[i]+") { inhale acc("+loc+", "+amount[i]+") }")
			}
			if n, ok := arrLen[loc]; ok {
				*pre = append(*pre, wrap(i, fmt.Sprintf("inhale |%s| == %d", loc, n)))
			}
		}
	}
}

// noInvBack: after a call to callee the invariant is not assumed again. A
// sibling file's function owes no invariant of this file, and any dynamic
// call (value, interface, callback) may run one once sibling code can be
// reached indirectly: a value, a method, or any exported function (T256).
func (t *translator) noInvBack(callee string) bool {
	return t.invHanded || t.sibling[callee] || t.assumedSib[callee] || t.sibFuncs || t.ownKeepsNoInv(callee)
}

var reLastField = regexp.MustCompile(`.*\.([A-Za-z_]\w*)`)
var rePredName = regexp.MustCompile(`^(?:acc\()?([A-Za-z_]\w*)\(`)

// handsInvariant: a library call with no contract is handed memory of a kind
// the invariant reads. It owes nothing: no entry has to run for it to write there.
func (t *translator) handsInvariant(callee string, call *gnolang.CallExpr) bool {
	if t.libWritesRule(call) {
		return true
	}
	locs := t.argLocs[call]
	if len(locs) == 0 || !(t.noContract[callee] || t.mutatesArgs[callee]) {
		return false
	}
	inv := strings.Join(t.invAtCall(), " && ")
	return slices.ContainsFunc(locs, func(l string) bool {
		if m := rePredName.FindStringSubmatch(l); m != nil && m[1] != "globals" && m[1] != "aloc" && reWord(m[1]).MatchString(inv) {
			return true
		}
		m := reLastField.FindStringSubmatch(l)
		return m != nil && regexp.MustCompile(`\.`+m[1]+`\b`).MatchString(inv)
	})
}

// libWritesRule: library code that call runs may write what a rule of this
// package reads, by an argument, its receiver, or what either keeps hidden. No
// entry runs for that write, so nothing gives the rule back (FP-263).
func (t *translator) libWritesRule(call *gnolang.CallExpr) bool {
	if t.pt == nil || t.ti == nil || len(t.invariants) == 0 && len(t.tinv.invs) == 0 {
		return false
	}
	rule := t.ruleObjects()
	return len(rule) > 0 && t.libMayWrite(call, rule)
}

// libMayWrite: library code that call runs may write an object of rule, by an
// argument, its receiver, or what either keeps hidden.
func (t *translator) libMayWrite(call *gnolang.CallExpr, rule map[string]bool) bool {
	// writes: from objs the code may reach a rule's object of the kinds k. Of no
	// object known, it may be any.
	writes := func(objs []string, typ types.Type, k *writeKinds) bool {
		if typ != nil && (!holdsRef(typ) || isRealmValueType(typ)) || k.none() { // the VM makes every realm value
			return false
		}
		if len(objs) == 0 {
			objs = sortedKeys(rule)
		}
		return slices.ContainsFunc(t.pt.leadTo(objs), func(o string) bool {
			_, code := typeUnder(t.pt.objs[o].typ).(*types.Signature) // what it captured is an object of its own
			return rule[o] && !code && k.hitsObject(t.pt.objs[o].typ)
		})
	}
	not := func(objs []string, skip func(o string) bool) ([]string, bool) {
		left := slices.DeleteFunc(slices.Clone(objs), skip)
		return left, len(objs) > 0 && len(left) == 0
	}
	args := func(kinds func(i int) *writeKinds) bool {
		if inner, isig := t.multiArg(call); inner != nil {
			for i := range isig.Results().Len() {
				if writes(t.launderCallResultObjects(inner, i), isig.Results().At(i).Type(), kinds(i)) {
					return true
				}
			}
			return false
		}
		for i, a := range call.Args {
			if writes(t.launderObjects(a), t.ti.at(a.GetSpan()), kinds(i)) {
				return true
			}
		}
		return false
	}
	sel, isSel := call.Func.(*gnolang.SelectorExpr)
	fn := t.calleeFunc(call)
	if fn == nil { // a function value: a library may have made it
		if t.bagRule(call, rule) {
			return true
		}
		made, ours := not(t.launderObjects(call.Func), func(o string) bool { return isExt(o) || t.pt.isFn(o) && t.pt.mvRecv[o] == "" })
		return !ours && (writes(made, nil, nil) || args(func(int) *writeKinds { return nil }))
	}
	sig := fn.Type().(*types.Signature)
	fns := []*types.Func{fn}
	if sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		fns = nil
		for _, m := range t.libMethods(fn) {
			fns = append(fns, m.fn)
		}
	} else if lib, _ := t.libCallSite(call); !lib {
		return false
	}
	byExpr := isSel && sig.Recv() != nil && t.ti.denotesType(sel.X.GetSpan())
	var on []string // what the method runs on, embedded fields passed
	if sig.Recv() != nil && !byExpr {
		on = t.launderObjects(sel.X)
		for _, e := range t.ti.embedPath(sel.GetSpan(), string(sel.Sel)) {
			on = t.launderFieldObjects(on, e.Name())
		}
		if types.IsInterface(sig.Recv().Type()) {
			on = t.promotedOn(on, fn)
		}
	}
	for _, f := range fns {
		if sig.Recv() != nil && !byExpr {
			recv, ours := not(on, func(o string) bool { return isExt(o) || t.pt.ownTyped(o) })
			if !ours && writes(recv, nil, t.writeKindsVia(f, -1, false, whole)) {
				return true
			}
		}
		if args(func(i int) *writeKinds {
			if byExpr {
				i--
			}
			return t.writeKindsVia(f, i, false, whole)
		}) {
			return true
		}
	}
	return t.bagRule(call, rule)
}

// ruleObjects are the objects the package's rules read, and all that one of
// another package's type leads to: what a rule says of it may look inside.
func (t *translator) ruleObjects() map[string]bool {
	if t.ruleObjs != nil {
		return t.ruleObjs
	}
	t.ruleObjs = map[string]bool{}
	for _, inv := range t.invariants {
		maps.Copy(t.ruleObjs, t.objectsRead(inv, nil))
	}
	for _, inv := range t.tinv.invs {
		maps.Copy(t.ruleObjs, t.objectsReadOf(inv))
	}
	return t.ruleObjs
}

// objectsRead is ruleObjects of one clause; bound says what object, as "@o", a
// name of the clause stands for.
func (t *translator) objectsRead(clause string, bound map[string]string) map[string]bool {
	out := map[string]bool{}
	for _, c := range t.clauseObjects(clause, bound) {
		for _, o := range t.pt.objectsAt(c.path) {
			out[o] = true
			if !t.pt.ownTyped(o) {
				for _, in := range t.pt.leadTo([]string{o}) {
					out[in] = true
				}
			}
		}
	}
	return out
}

// objectsReadOf is what a rule about a type reads, of all its objects.
func (t *translator) objectsReadOf(inv typeInv) map[string]bool {
	out := map[string]bool{}
	for _, o := range sortedKeys(t.pt.objs) {
		if typ := t.pt.objs[o].typ; typ != nil && strings.TrimPrefix(t.typeNameOf(typ), "*") == inv.typ {
			maps.Copy(out, t.objectsRead(inv.clause, map[string]string{inv.binder: "@" + o}))
		}
	}
	return out
}

// writesRuleObject: what fd is handed (its name) by which it may write an
// object rule reads (how the rule calls it).
func (t *translator) writesRuleObject(fd *gnolang.FuncDecl, rule string) (via, obj string) {
	f := t.funcObject(fd)
	if f == nil || t.pt == nil {
		return "", ""
	}
	sig := f.Type().(*types.Signature)
	reads := t.clauseObjects(rule, nil)
	by := func(v *types.Var, i int) bool {
		k := t.writeKindsVia(f, i, true, everything)
		for _, r := range reads {
			for _, o := range t.pt.objectsAt(r.path) {
				if k.hitsObject(t.pt.objs[o].typ) {
					via, obj = cmp.Or(v.Name(), "an unnamed parameter"), r.spelled
					return true
				}
			}
		}
		return false
	}
	if r := sig.Recv(); r != nil && by(r, -1) {
		return via, obj
	}
	for i := range sig.Params().Len() {
		if by(sig.Params().At(i), i) {
			break
		}
	}
	return via, obj
}

// ownKeepsNoInv: an own private body that does not promise the invariant
// back may have broken it itself, so nothing gives it back after the call.
func (t *translator) ownKeepsNoInv(callee string) bool {
	fd := t.ptFuncs[callee]
	if fd == nil || t.isEntryDecl(fd) {
		return false
	}
	return !(t.invReq[callee] && t.invKeep[callee])
}

// invCovered is what invAfter's inhale of the invariant will grant after a
// call to callee: its acc terms, by location, as held terms name them.
func (t *translator) invCovered(callee string) map[string]bool {
	out := map[string]bool{}
	if t.noInvBack(callee) || t.lifting > 0 && (len(t.litDyn) == 0 || t.litDyn[len(t.litDyn)-1] < 0) {
		return out
	}
	for _, h := range heldTerms(strings.Join(t.invAtCall(), " && ")) {
		out[accLocation(h)] = true
	}
	return out
}

// dynamicHavocs is what a run and a certificate say about it: where a
// call through an interface made the model forget state, and what it
// forgot. This is no longer a caveat -- the proof already accounts for
// it -- but it is the difference between a postcondition that survived
// a re-entrant callee and one that was never tested by one.
func (t *translator) dynamicHavocs(vpr string) []string {
	var out []string
	state, _ := t.reentrantState(vpr)
	methods := reentrancyScan(vpr)
	for name, locs := range state {
		if strings.HasPrefix(name, "\x00") {
			continue
		}
		gno := t.gnoNames[name]
		if gno == "" {
			gno = name
		}
		if hooks := t.ifaceCallees(methods[name].called); len(hooks) > 0 {
			gno += " at " + strings.Join(hooks, ", ")
		}
		var terms []string
		objects := false
		for _, l := range locs {
			// An objects tree is forgotten by its own stub, with its invariants.
			if t.objectsLoc(l) || t.ownObjectLoc(name, l) {
				objects = true
				continue
			}
			if q, ok := strings.CutPrefix(l, quantPrefix); ok {
				if m := regexp.MustCompile(`aloc\(([^,]+)\.slice_arr`).FindStringSubmatch(q); m != nil {
					l = "each element of " + m[1]
				}
				terms = append(terms, l)
				continue
			}
			terms = append(terms, "acc("+l+")")
		}
		if objects {
			terms = append(terms, "each tree of *"+t.tinv.objT+" and its objects, by havoc_<tree> (only the tree's invariants survive)")
		}
		out = append(out, gno+": "+strings.Join(terms, ", "))
	}
	if len(t.sibling) > 0 {
		out = append(out, "calls to sibling-file functions re-enter: "+strings.Join(slices.Sorted(maps.Keys(t.sibling)), ", "))
	}
	for p, site := range t.escInto {
		if p == everyPkg {
			out = append(out, "calls into every imported package re-enter: any may hold "+site)
			continue
		}
		out = append(out, "calls into "+p+" re-enter: it holds "+site)
	}
	sort.Strings(out)
	return out
}

// ---------- functions that escape ----------

// A function whose value leaves for a place with no contract -- an
// imported router, a map of handlers, a result -- can be called by anyone
// holding it, so it is proved as an exported entry is: it assumes and owes
// the package invariant and the type invariants of its *T slots. Every
// dynamic call site asserts those invariants before the call and assumes
// them after, which is what makes the entries' assumption sound.

// ownFuncValue is the Viper name of the package function x names, or "".
// Declared in a sibling file the measure does not translate, it is proved
// as an entry there (escapesElsewhere): here it is only a value.
func (t *translator) ownFuncValue(x *gnolang.NameExpr) string {
	name := ident(string(x.Name))
	if t.locals[string(x.Name)] || t.pure[name] || t.ti == nil {
		return ""
	}
	// A local renamed off a package function is the local, not the
	// function: its value has no static target even though the name matches.
	if _, renamed := t.rename[string(x.Name)]; renamed {
		return ""
	}
	if _, ok := nonNil(t.ti.at(x.GetSpan())).(*types.Signature); !ok {
		return ""
	}
	// A same-package sibling body is walked by opaqueReach, so its writes are
	// recorded and it is a static target; a foreign-package function's are not.
	f := t.ti.externFuncAt(x.GetSpan(), string(x.Name))
	if f != nil && f.Pkg() != t.ti.pkg || f == nil && !t.declared[name] {
		return ""
	}
	return name
}

// ownMethodValue is the Viper name of the method x.M names, when this
// package declares it on a named, non-interface receiver, or "".
func (t *translator) ownMethodValue(x *gnolang.SelectorExpr, m *types.Func) string {
	if len(t.ti.embedPath(x.GetSpan(), string(x.Sel))) > 0 {
		return ""
	}
	return t.ownMethod(m)
}

// ownMethod is ownMethodValue however the method is reached, a promotion
// through an embedded field included.
func (t *translator) ownMethod(m *types.Func) string {
	sig, _ := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || types.IsInterface(sig.Recv().Type()) || m.Pkg() != t.ti.pkg {
		return ""
	}
	name := methodName(t.typeNameOf(sig.Recv().Type()), m.Name())
	if t.pure[name] {
		return ""
	}
	return name
}

// valueMethod is the method x.M or T.M names, nil when it names none.
func (t *translator) valueMethod(x *gnolang.SelectorExpr) *types.Func {
	if t.ti.isPackage(x.X.GetSpan()) {
		return nil
	}
	if m := t.ti.methodOf(x.GetSpan(), string(x.Sel)); m != nil {
		return m
	}
	if typ := t.ti.at(x.X.GetSpan()); typ != nil && t.ti.denotesType(x.X.GetSpan()) {
		o, _, _ := types.LookupFieldOrMethod(typ, true, t.ti.pkg, string(x.Sel))
		m, _ := o.(*types.Func)
		return m
	}
	return nil
}

// leaves notes that g's value reaches code that may call it at any time.
func (t *translator) leaves(g string) {
	t.escapes[g] = true
	t.ti.codeIndexOf().valued[g] = true
}

// noteHiddenCalls marks as entries the methods this package runs through an
// unexported method of an interface: that call names none of them, so only a
// proof of each at its declaration keeps the invariant.
func (t *translator) noteHiddenCalls() {
	if t.ti == nil || t.ti.goInfo == nil {
		return
	}
	seen := map[*types.Func]bool{}
	for _, f := range t.ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fn, ok := t.ti.objectOf(sel.Sel).(*types.Func)
			if !ok || seen[fn] || fn.Exported() || fn.Pkg() != t.ti.pkg {
				return true
			}
			seen[fn] = true
			if r := fn.Type().(*types.Signature).Recv(); r == nil || !types.IsInterface(r.Type()) {
				return true
			}
			for _, m := range t.ti.codeIndexOf().methodsFor(fn) {
				if m.fn != nil {
					if name := t.ownMethod(m.fn); name != "" {
						t.escapes[name] = true
					}
				}
			}
			return true
		})
	}
}

// noteElsewhere marks as entries the functions sibling files use as values.
func (t *translator) noteElsewhere(tis []*typeIndex) {
	run := map[string]bool{} // these files record what they hand out themselves
	for _, ti := range tis {
		if ti != nil {
			run[ti.self] = true
		}
	}
	for _, ti := range tis {
		if ti == nil {
			continue
		}
		for p, site := range ti.escapedInto {
			if _, seen := t.escInto[p]; !seen {
				t.escInto[p] = site
			}
		}
		for f, files := range ti.escapesElsewhere {
			name := ident(f.Name())
			if sig, _ := f.Type().(*types.Signature); sig != nil && sig.Recv() != nil {
				name = methodName(t.typeNameOf(sig.Recv().Type()), f.Name())
			}
			t.leaves(name)
			for file := range files {
				if !run[file] {
					t.ti.codeIndexOf().handed[name] = true
				}
			}
		}
	}
}

// inInit: the method being translated is one of the package's init functions.
func (t *translator) inInit() bool {
	for _, n := range t.initNames {
		if n == t.inMethod {
			return true
		}
	}
	return false
}

// escape is g's value leaving for an uncontracted place: g joins the
// entries, and the value is a fresh closure that promises nothing.
func (t *translator) escape(g string, at gnolang.Expr, pre *[]string, indent string) string {
	if len(t.invariants) > 0 && t.inInit() {
		t.errorf(at.GetSpan(), "using %s as a value in init is unsupported: the package invariant is owed only at init's exit, "+
			"and a function that escapes before it may be called with it broken", t.displayOf(g))
		return "0"
	}
	if t.declared[g] {
		t.leaves(g)
		t.ti.codeIndexOf().handed[g] = true
	}
	return t.namedClosure(pre, indent)
}

// displayOf is g's Gno name where one is known.
func (t *translator) displayOf(g string) string {
	if n := t.gnoNames[g]; n != "" {
		return n
	}
	return g
}

// isEntry: code outside the package can call the method named m, because
// it is exported or its value escapes.
func (t *translator) isEntry(m string) bool {
	return exported(t.gnoNames[m]) || t.escapes[m]
}

// isEntryDecl is isEntry for a declaration, before its Gno name is noted.
func (t *translator) isEntryDecl(fd *gnolang.FuncDecl) bool {
	return exported(gnoDisplayName(fd)) || t.escapes[t.declName(fd)]
}

// findInitEscapes records the package functions a package-level variable's
// initializer holds as values (`var handlers = map[string]func(){"a": a}`),
// which no body translation reaches. Handed to a call there, with an
// invariant declared, the value may run before init establishes it.
func (t *translator) findInitEscapes(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || vd.Const {
				continue
			}
			for _, v := range vd.Values {
				gnolang.Transcribe(v, func(ns []gnolang.Node, ftype gnolang.TransField, _ int,
					n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if stage != gnolang.TRANS_ENTER || ftype == gnolang.TRANS_CALL_FUNC || ftype == gnolang.TRANS_SELECTOR_X {
						return n, gnolang.TRANS_CONTINUE
					}
					g := ""
					switch x := n.(type) {
					case *gnolang.FuncLitExpr:
						if len(t.invariants) > 0 || len(t.entryRules) > 0 || len(t.tinv.invs) > 0 {
							t.errorf(x.GetSpan(), "a function literal in a package-level variable initializer is unsupported under a package invariant or rule: lift it into a named function or assign it in init()")
							return n, gnolang.TRANS_SKIP
						}
					case *gnolang.NameExpr:
						g = t.ownFuncValue(x)
						if g == "" && t.globalFuncValue(x) {
							g = "the function value in " + string(x.Name) // may hold one of ours
						}
					case *gnolang.SelectorExpr:
						if m := t.valueMethod(x); m != nil {
							g = t.ownMethod(m)
						}
					case *gnolang.CallExpr, *gnolang.IndexExpr, *gnolang.SliceExpr, *gnolang.StarExpr, *gnolang.RefExpr,
						*gnolang.TypeAssertExpr, *gnolang.CompositeLitExpr:
						// a function gets in there by its name or as a literal, and that is asked where it stands
					default:
						unlisted(n, kValue) // only what is a function of ours
					}
					if g == "" {
						return n, gnolang.TRANS_CONTINUE
					}
					for _, a := range ns {
						if _, call := a.(*gnolang.CallExpr); call && (len(t.invariants) > 0 || len(t.entryRules) > 0 || len(t.tinv.invs) > 0) {
							t.errorf(n.(gnolang.Expr).GetSpan(), "passing %s to a call in a package-level initializer is unsupported: "+
								"the package invariant is not yet established, and the callee may call it", g)
							return n, gnolang.TRANS_CONTINUE
						}
					}
					if !strings.HasPrefix(g, "the function value in ") {
						t.leaves(g)
						t.ti.codeIndexOf().handed[g] = true
					}
					return n, gnolang.TRANS_CONTINUE
				})
			}
		}
	}
}

// globalFuncValue: x names a package-level variable of function type.
func (t *translator) globalFuncValue(x *gnolang.NameExpr) bool {
	if t.ti == nil || !t.ti.isGlobal(x.GetSpan()) {
		return false
	}
	typ := t.ti.at(x.GetSpan())
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Signature)
	return ok
}

// passesOwnFunc: call hands one of this package's functions to a callee of
// another package, which may run it before returning.
func (t *translator) passesOwnFunc(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti == nil {
		return false
	}
	if !t.ti.isPackage(sel.X.GetSpan()) {
		m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
		if m == nil || m.Pkg() == t.ti.pkg {
			return false
		}
	}
	for _, a := range call.Args {
		switch v := a.(type) {
		case *gnolang.NameExpr:
			if t.ownFuncValue(v) != "" || t.fnAlias[string(v.Name)] != "" {
				return true
			}
		case *gnolang.SelectorExpr:
			if m := t.valueMethod(v); m != nil && t.ownMethod(m) != "" {
				return true
			}
		case *gnolang.FuncLitExpr: // a tree's walk proves it itself, escapesInto counts the rest
		case *gnolang.CallExpr, *gnolang.IndexExpr, *gnolang.SliceExpr, *gnolang.StarExpr, *gnolang.RefExpr,
			*gnolang.TypeAssertExpr, *gnolang.CompositeLitExpr: // may hold one of ours
			if _, fn := nonNil(t.ti.at(v.GetSpan())).(*types.Signature); fn {
				return true
			}
		default:
			unlisted(v, kValue) // only what is a function of ours
		}
	}
	return false
}

// invAtCall is what a re-entered entry assumes and the call site owes. A
// lifted literal has no slot of the method's, so it states only the package
// invariant: the receiver's clause names a name nothing there declares (T355).
func (t *translator) invAtCall() []string {
	if t.callInv == nil && t.invFd != nil {
		t.callInv = []string{}
		for _, inv := range t.invariants {
			out := t.packageClause("requires "+t.renameBoundK(inv, t.invFd), t.invScope, t.invFd)
			if r, ok := strings.CutPrefix(strings.TrimSpace(out), "requires "); ok {
				t.callInv = append(t.callInv, strings.TrimSpace(r))
			} else {
				t.errorf(t.invFd.GetSpan(), "unsupported in %s: the invariant `%s` at a call that may re-enter, because it does not translate there",
					gnoDisplayName(t.invFd), inv)
			}
		}
		t.callInvPkg = append([]string(nil), t.callInv...)
		t.callInv = append(t.callInv, t.callTypeInv...)
	}
	if t.lifting > 0 {
		return t.callInvPkg
	}
	return t.callInv
}

// reentryOwes marks the assert, so an error there names its method.
const reentryOwes = "a call that may re-enter owes the invariant"

// invBefore asserts the invariants before a call that may re-enter: the
// entry it re-enters through assumes them.
func (t *translator) invBefore(name string, call *gnolang.CallExpr, args []string, pre *[]string, indent string) {
	if n := len(t.litCon); n > 0 && t.litCon[n-1] != "" {
		c := t.litCon[n-1]
		if t.litCallees[c] == nil {
			t.litCallees[c] = map[string]bool{}
		}
		t.litCallees[c][name] = true
	}
	isCallbackContract := strings.HasSuffix(name, "_call") && t.contracts[strings.TrimSuffix(name, "_call")]
	directReentry := t.dynamic[name] ||
		(t.opaqueCall(name) && !t.isPrimitiveUfmtCall(name, call)) ||
		t.reenterCalls[call] || t.passesOwnFunc(call) || t.callsIntoFor(name, call) != "" ||
		(t.reContract[strings.TrimSuffix(name, "_call")] && strings.HasSuffix(name, "_call")) ||
		isCallbackContract
	emitLatchAssert := func() {
		if !directReentry {
			return
		}
		m := t.methodForGlobals()
		calleeLatches := t.reentrantHavoc[latchKey(name)]
		for _, g := range t.reentrantHavoc[latchKey(m)] {
			if slices.Contains(calleeLatches, g) {
				continue
			}
			*pre = append(*pre, fmt.Sprintf("%sassert %s // noreentry latch must be held across dynamic call", indent, globalLoc(g)))
		}
	}
	if !t.reenters(name, call) {
		emitLatchAssert()
		return
	}
	t.dynCallers[t.inMethod] = true
	if t.lifting > 0 {
		if len(t.litDyn) == 0 {
			return
		}
		if t.litDyn[len(t.litDyn)-1] < 0 {
			// Checked against a contract: the call through it owes the invariant.
			t.litReenter[t.litCon[len(t.litCon)-1]] = true
			return
		}
		t.litDyn[len(t.litDyn)-1] = 1
	}
	emitLatchAssert()
	for _, c := range t.invAtCall() {
		*pre = append(*pre, fmt.Sprintf("%sassert %s // %s", indent, c, reentryOwes))
	}
	for _, c := range t.invArgsAtCall(call, args) {
		*pre = append(*pre, fmt.Sprintf("%sassert %s // %s", indent, c, reentryOwes))
	}
}

// invTypeArg names the invariant type of a T or *T, or "".
func (t *translator) invTypeArg(typ types.Type) string {
	if typ == nil || t.ti == nil || t.ti.pkg == nil {
		return ""
	}
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj().Pkg() != t.ti.pkg {
		return ""
	}
	for _, inv := range t.tinv.invs {
		if inv.typ == n.Obj().Name() {
			return inv.typ
		}
	}
	return ""
}

// invReach names an invariant type typ reaches through a container or a
// field: the model cannot enumerate those, so the call site cannot owe them.
func (t *translator) invReach(typ types.Type, seen map[types.Type]bool) string {
	if typ == nil || seen[typ] {
		return ""
	}
	seen[typ] = true
	if name := t.invTypeArg(typ); name != "" {
		return name
	}
	switch u := typ.(type) {
	case *types.Pointer:
		return t.invReach(u.Elem(), seen)
	case *types.Named:
		return t.invReach(u.Underlying(), seen)
	case *types.Alias:
		return t.invReach(types.Unalias(u), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if n := t.invReach(u.Field(i).Type(), seen); n != "" {
				return n
			}
		}
	case *types.Map:
		if n := t.invReach(u.Key(), seen); n != "" {
			return n
		}
		return t.invReach(u.Elem(), seen)
	case *types.Slice:
		return t.invReach(u.Elem(), seen)
	case *types.Array:
		return t.invReach(u.Elem(), seen)
	}
	return ""
}

// invHolders are the package's types whose T or *T could sit in a value of
// interface type iface and reach an invariant type: what it may hold.
func (t *translator) invHolders(iface *types.Interface) []types.Type {
	var out []types.Type
	scope := t.ti.pkg.Scope()
	for _, nm := range scope.Names() {
		tn, ok := scope.Lookup(nm).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		n, ok := tn.Type().(*types.Named)
		if !ok || types.IsInterface(n) || n.TypeParams().Len() > 0 || t.invReach(n, map[types.Type]bool{}) == "" {
			continue
		}
		for _, c := range []types.Type{types.NewPointer(n), n} {
			if types.Implements(c, iface) {
				out = append(out, c)
			}
		}
	}
	return out
}

// invArgsAtCall: the invariant owed on every T or *T (and value field) that
// the call's arguments or interface operand hand unknown code; an interface
// owes it per held type under its tag; an unbounded reach is refused.
func (t *translator) invArgsAtCall(call *gnolang.CallExpr, args []string) []string {
	if len(t.tinv.invs) == 0 {
		return nil
	}
	// argExprs is taken before a variadic pack replaces the tail with one
	// slice: the packed slice is not what the call hands the callee.
	actual := t.argExprs[call]
	if actual == nil {
		actual = args
	}
	n := len(call.Args)
	if inner, isig := t.multiArg(call); inner != nil {
		n = isig.Results().Len()
	}
	off := len(actual) - n // 1 when the receiver leads
	if off < 0 {
		return nil
	}
	sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func))
	seen := map[string]bool{}
	for _, c := range t.invAtCall() {
		seen[c] = true
	}
	var out []string
	refused := false
	// owe asserts name's clauses on root.path, root being term of type typ.
	owe := func(typ types.Type, term, path, name, guard string, span gnolang.Span) {
		for _, inv := range t.tinv.invs {
			if inv.typ != name {
				continue
			}
			// Translate the clause once under a fresh name standing for the
			// root, then rename it to the emitted term.
			ph := fmt.Sprintf("invArg%d", len(seen))
			sc := &specScope{names: map[string]types.Type{}, pkg: t.ti.pkg}
			if t.invScope != nil {
				sc.names, sc.pkg = maps.Clone(t.invScope.names), t.invScope.pkg
			}
			sc.names[ph] = typ
			src, ok := readPromise(inv.clause).renamed(inv.binder, ph)
			if !ok { // not Go: its tokens still tell a name from quoted text (FP-199)
				src = renameBare(inv.clause, inv.binder, ph)
			}
			raw := t.packageClause("requires "+renameBare(src, ph, ph+path), sc, t.invFd, ph)
			c, ok := strings.CutPrefix(strings.TrimSpace(raw), "requires ")
			if !ok || strings.TrimSpace(c) == "" {
				t.errorf(span, "unsupported: the invariant of %s cannot be stated on %s%s at a call that may re-enter", name, typ, path)
				refused = true
				return
			}
			c = regexp.MustCompile(`\b`+ph+`\b`).ReplaceAllString(strings.TrimSpace(c), term)
			if _, ptr := typ.(*types.Pointer); ptr && t.nopanicOn() && guard == "" {
				c = "(" + term + " != null ==> (" + c + "))"
			}
			if guard != "" {
				c = "(" + guard + " ==> (" + c + "))"
			}
			if seen[c] {
				continue
			}
			seen[c] = true
			out = append(out, c)
		}
	}
	// reach owes every invariant on root and its value fields; it names the
	// invariant type of an unbounded reach, or "".
	var reach func(root, cur types.Type, term, path, guard string, span gnolang.Span) string
	reach = func(root, cur types.Type, term, path, guard string, span gnolang.Span) string {
		if p, ok := cur.(*types.Pointer); ok {
			if path != "" {
				return t.invReach(cur, map[types.Type]bool{})
			}
			cur = p.Elem()
		}
		name := t.invTypeArg(cur)
		if name != "" {
			owe(root, term, path, name, guard, span)
		}
		st, ok := cur.Underlying().(*types.Struct)
		if !ok {
			if name != "" {
				return ""
			}
			return t.invReach(cur, map[types.Type]bool{})
		}
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if r := reach(root, f.Type(), term, path+"."+f.Name(), guard, span); r != "" {
				return r
			}
		}
		return ""
	}
	check := func(typ types.Type, term string, span gnolang.Span) {
		if typ == nil || refused {
			return
		}
		iface, isIface := typ.Underlying().(*types.Interface)
		if !isIface {
			if r := reach(typ, typ, term, "", "", span); r != "" {
				t.errorf(span, "unsupported: the argument of type %s reaches a %s, whose reach through a container or a field cannot be bounded at a call that may re-enter", typ, r)
				refused = true
			}
			return
		}
		for _, h := range t.invHolders(iface) {
			n := h
			if p, ok := h.(*types.Pointer); ok {
				n = p.Elem()
			}
			key := t.namedKey(n.(*types.Named))
			root, hterm, tag := h, term, t.tagOf("*"+structTag(key))
			if _, ptr := h.(*types.Pointer); !ptr {
				if _, st := n.Underlying().(*types.Struct); !st {
					t.errorf(span, "unsupported: a %s held in the %s operand reaches an invariant that cannot be checked at a call that may re-enter", n, typ)
					refused = true
					return
				}
				t.boxDomain(key, adtName(key))
				hterm, tag = "unbox_"+key+"("+term+")", t.tagOf(structTag(key))
			}
			guard := fmt.Sprintf("typeOf(%s) == %d", term, tag)
			if r := reach(root, root, hterm, "", guard, span); r != "" {
				t.errorf(span, "unsupported: the %s operand may hold a %s that reaches a %s, whose reach cannot be bounded at a call that may re-enter", typ, h, r)
				refused = true
				return
			}
		}
	}
	// The operand of an interface method call is a receiver the unknown
	// code gets, as much as an argument.
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && off == 1 {
		if xt := t.ti.at(sel.X.GetSpan()); xt != nil && types.IsInterface(xt) {
			check(xt, actual[0], sel.X.GetSpan())
		}
	}
	for i := 0; i < n && off+i < len(actual); i++ {
		var a gnolang.Expr
		if i < len(call.Args) {
			a = call.Args[i]
		}
		var typ types.Type
		if a != nil {
			typ = t.ti.at(a.GetSpan())
		}
		if sig != nil && sig.Params().Len() > 0 {
			j := i
			if j >= sig.Params().Len() {
				j = sig.Params().Len() - 1
			}
			pt := sig.Params().At(j).Type()
			if sig.Variadic() && j == sig.Params().Len()-1 {
				elem := pt
				if sl, ok := pt.Underlying().(*types.Slice); ok {
					elem = sl.Elem()
				}
				if call.Varg {
					// A spread hands one slice, so no per-element assert can
					// be made on it here: never skip the check.
					if name := t.invTypeArg(elem); name != "" {
						t.errorf(call.Args[i].GetSpan(), "unsupported: the spread argument of type %s carries a %s, whose invariant cannot be checked at a call that may re-enter", typ, name)
						return out
					}
					if name := t.invReach(elem, map[types.Type]bool{}); name != "" {
						t.errorf(call.Args[i].GetSpan(), "unsupported: the spread argument of type %s reaches a %s, whose reach cannot be bounded at a call that may re-enter", typ, name)
						return out
					}
					if _, ok := elem.Underlying().(*types.Interface); ok {
						t.errorf(call.Args[i].GetSpan(), "unsupported: the spread argument of type %s hands a slice of %s whose contents cannot be bounded at a call that may re-enter", typ, elem)
						return out
					}
				} else {
					typ = elem
				}
			} else {
				typ = pt
			}
		}
		// An interface parameter hands the argument's own static type: that is
		// the type an invariant could be broken on.
		if typ != nil {
			if _, ok := typ.Underlying().(*types.Interface); ok && a != nil {
				if at := t.ti.at(a.GetSpan()); at != nil {
					typ = at
				}
			}
		}
		span := call.GetSpan()
		if a != nil {
			span = a.GetSpan()
		}
		check(typ, actual[off+i], span)
	}
	return out
}

// invAfter assumes them again once the havoc is done: every entry owes them.
func (t *translator) invAfter(pre *[]string, indent string) {
	if t.lifting > 0 && (len(t.litDyn) == 0 || t.litDyn[len(t.litDyn)-1] < 0) {
		return
	}
	for _, c := range t.invAtCall() {
		*pre = append(*pre, fmt.Sprintf("%sinhale %s // every entry re-establishes it", indent, c))
	}
}

// invRequirers are the unexported functions that assume the invariant
// without owing it: each reaches a call that may re-enter, or an entry,
// directly or through another of them. Their callers establish it. init is
// left out: nothing establishes the invariant before it runs.
func (t *translator) invRequirers(touches map[string][]string) map[string]bool {
	out := map[string]bool{}
	if len(t.invariants) == 0 {
		return out
	}
	// Where a function value of ours was made an interface, a helper touching
	// a global the invariant names keeps the invariant, as it did when its
	// library calls were doors back in: its callers hold it or owe it.
	inv := t.invariantGlobals()
	if _, every := t.escInto[everyPkg]; !every {
		inv = nil
	}
	isInit := map[string]bool{}
	for _, n := range t.initNames {
		isInit[n] = true
	}
	can := func(m string) bool { return !t.isEntry(m) && !isInit[m] && !out[m] }
	for m := range t.dynCallers {
		if can(m) {
			out[m] = true
		}
	}
	for m, gs := range touches {
		for _, g := range inv {
			if slices.Contains(gs, g) && can(m) && !strings.HasPrefix(m, "lit") {
				out[m] = true
			}
		}
	}
	for m, callees := range t.globalCalls {
		for c := range t.reContract {
			if callees[c+"_call"] && can(m) {
				out[m] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for caller, callees := range t.globalCalls {
			if !can(caller) {
				continue
			}
			for callee := range callees {
				if t.isEntry(callee) || out[callee] {
					out[caller], changed = true, true
					break
				}
			}
		}
	}
	return out
}

// callsInto is the imported package a call goes into, when one of this
// package's function values escaped into it: that package may run the
// value now, so the call may re-enter. "" otherwise.
func (t *translator) callsInto(call *gnolang.CallExpr) string {
	return t.callsIntoFor("", call)
}

// callsIntoFor is callsInto for the callee name. Exempt from the every-package
// rule: an assumed contract into a non-realm package whose arguments are basic
// values or pointers to this package's structs (no function, no interface).
func (t *translator) callsIntoFor(name string, call *gnolang.CallExpr) string {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti == nil {
		return ""
	}
	var f *types.Func
	if t.ti.isPackage(sel.X.GetSpan()) {
		f = t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel))
	} else {
		f = t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	}
	if f == nil || f.Pkg() == nil || f.Pkg() == t.ti.pkg {
		return ""
	}
	if t.realmReentry(f.Pkg().Path(), call) {
		return f.Pkg().Path()
	}
	if _, ok := t.escInto[f.Pkg().Path()]; ok {
		return f.Pkg().Path()
	}
	if _, ok := t.escInto[everyPkg]; ok {
		if name != "" && (t.assumedLib[name] || t.assumedVariadic[strings.TrimRight(strings.TrimRight(name, "0123456789"), "_")]) && !isRealmPath(f.Pkg().Path()) && t.inertArgs(call) {
			return ""
		}
		return f.Pkg().Path()
	}
	return ""
}

// realmReentry: the three-realm rule (gnoprove-realms.md §3). A third realm that
// imports us can leave code in any realm we call, so every static call into a
// /r/ package re-enters; skipped in code known not to be a realm, and in init
// (no realm imports us yet) unless we left code in a realm, which any other may reach.
func (t *translator) realmReentry(pkg string, call *gnolang.CallExpr) bool {
	if own := t.ownPath(); !isRealmPath(pkg) || own != "" && !isRealmPath(own) || t.inInit() && !t.leftCodeInRealm() {
		return false
	}
	_, every := t.escInto[everyPkg] // already printed as "every imported package"
	if _, seen := t.escInto[pkg]; !seen && !every {
		t.escInto[pkg] = fmt.Sprintf("whatever code a third realm left there (a realm; first called at line %d)", call.GetSpan().Pos.Line)
	}
	return true
}

// funcCarries reports whether typ holds a function type anywhere: a bare
// signature, or one inside a pointer, slice, array, map, channel or struct.
func (t *translator) funcCarries(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	if seen == nil {
		seen = map[types.Type]bool{}
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Pointer:
		return t.funcCarries(u.Elem(), seen)
	case *types.Slice:
		return t.funcCarries(u.Elem(), seen)
	case *types.Array:
		return t.funcCarries(u.Elem(), seen)
	case *types.Map:
		return t.funcCarries(u.Key(), seen) || t.funcCarries(u.Elem(), seen)
	case *types.Chan:
		return t.funcCarries(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if t.funcCarries(u.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.Interface:
		return true // any may hold a function, so it never has a static target
	}
	return false
}

// staticFuncValue: e is a function value whose body this translation walks
// and whose body makes no opaque call: a literal, a package function, or a
// method value. A body with an opaque call has an unbounded write set, so the
// value is not a static target (F6/F6b/F7).
func (t *translator) staticFuncValue(e gnolang.Expr) bool {
	switch x := e.(type) {
	case *gnolang.FuncLitExpr:
		return !t.opaqueBody(t.litKey(x))
	case *gnolang.NameExpr:
		if l := t.litAlias[string(x.Name)]; l != nil {
			return !t.opaqueBody(t.litKey(l))
		}
		n := t.ownFuncValue(x)
		if n == "" {
			n = t.fnAlias[string(x.Name)]
		}
		return n != "" && t.ownBodies[n] && !t.opaqueBody(n)
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			return false
		}
		if m := t.ti.methodOf(x.GetSpan(), string(x.Sel)); m != nil {
			n := t.ownMethodValue(x, m)
			return n != "" && t.ownBodies[n] && !t.opaqueBody(n)
		}
	default:
		unlisted(x, 0) // false: the caller refuses it
	}
	return false
}

// opaqueBody: the value's body makes a call whose write set is unbounded --
// a function value or an interface method -- so it is not a static target.
// A contract-less callee taking no function value is not one (F6/F6b/F7).
func (t *translator) opaqueBody(key string) bool {
	why := t.opaqueSet[key]
	return strings.Contains(why, "(a function value)") || strings.Contains(why, "(an interface method)")
}

// refuseDynamicFuncArgs refuses a function value with no static target handed
// to a contract-less library call or to a function value: its captures are
// unknown, so no forget can name what the callee may run. A realm callee is
// exempt: its reentry model already forgets what the value could reach.
func (t *translator) refuseDynamicFuncArgs(call *gnolang.CallExpr, name string) bool {
	if len(call.Args) == 0 || !(t.noContract[name] || t.sibling[name] || t.assumedSib[name] ||
		strings.HasPrefix(name, "fnvalue_") || t.localIface[name]) {
		return false
	}
	for _, a := range call.Args {
		typ := t.ti.at(a.GetSpan())
		// A realm token is not a function value, though its interface type
		// carries one: passing cur to an interface method is not a hand-off.
		if isRealmType(typ) || isRuntimeRealmType(typ) {
			continue
		}
		if !t.funcCarries(typ, nil) {
			continue
		}
		// Only a bare function value whose body this translation walks is a
		// safe hand-off: every other carrier (struct, pointer, slice, map,
		// interface, &H{F:f}) reaches a function the forget cannot name.
		if _, bare := nonNil(typ).(*types.Signature); bare && t.staticFuncValue(a) {
			continue
		}
		t.errorf(a.GetSpan(), "passing %s to %s is unsupported: it is a function value with no static target, "+
			"so the callee may run what the forget cannot name", exprSrc(a), callText(call.Func))
		return true
	}
	return false
}

// inertArgs: no argument of call can carry a function value back out: each is
// a basic value (of a type with no methods of ours) or a pointer to a struct
// this package declares whose fields are such values. A library could call
// back through anything else (a func, an interface, a method of ours).
func (t *translator) inertArgs(call *gnolang.CallExpr) bool {
	for _, a := range call.Args {
		typ := t.ti.at(a.GetSpan())
		if r, ok := a.(*gnolang.RefExpr); ok && typ == nil {
			if x := t.ti.at(r.X.GetSpan()); x != nil {
				typ = types.NewPointer(x)
			}
		}
		if typ == nil || !t.inertType(typ, map[types.Type]bool{}) {
			return false
		}
	}
	return true
}

func (t *translator) inertType(typ types.Type, seen map[types.Type]bool) bool {
	if seen[typ] {
		return true
	}
	seen[typ] = true
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj().Pkg() == t.ti.pkg {
		if _, isStruct := n.Underlying().(*types.Struct); !isStruct && n.NumMethods() > 0 {
			return false
		}
	}
	if isRealmType(typ) || isRuntimeRealmType(typ) {
		return true
	}
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return true
	case *types.Pointer:
		n, ok := types.Unalias(u.Elem()).(*types.Named)
		if !ok || n.Obj().Pkg() != t.ti.pkg {
			return false
		}
		st, ok := n.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		for i := 0; i < st.NumFields(); i++ {
			if f := st.Field(i).Type(); !t.inertField(f, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// inertField: a field of an inert struct, a basic or a pointer to another.
func (t *translator) inertField(f types.Type, seen map[types.Type]bool) bool {
	if _, ok := f.Underlying().(*types.Basic); ok {
		return true
	}
	if _, ok := f.Underlying().(*types.Pointer); ok {
		return t.inertType(f, seen)
	}
	return false
}

// refuseFuncIface refuses a function value made an interface: the value is
// a closure with no type tag, so asserting it back has nothing to test.
func (t *translator) refuseFuncIface(e gnolang.Expr) bool {
	if t.ti == nil || !t.ti.ok {
		return false
	}
	sp := e.GetSpan()
	if !t.ti.funcIface[[4]int{sp.Pos.Line, sp.Pos.Column, sp.End.Line, sp.End.Column}] {
		return false
	}
	t.errorf(sp, "converting a function value to an interface is unsupported: a closure carries no type tag, so asserting it back has nothing to test")
	return true
}

// reenters: call may come back into this package.
func (t *translator) reenters(name string, call *gnolang.CallExpr) bool {
	return t.dynamic[name] || t.reenterCalls[call] || t.passesOwnFunc(call) || t.callsIntoFor(name, call) != "" ||
		t.invReq[name] || t.opaqueCall(name) ||
		t.reContract[strings.TrimSuffix(name, "_call")] && strings.HasSuffix(name, "_call")
}

// reenteringContracts are the contracts some value fitted to them re-enters
// through: a literal with a re-entering call, or a function reaching one.
// Every call through such a contract is a re-entering call.
func (t *translator) reenteringContracts() map[string]bool {
	out := map[string]bool{}
	for c := range t.litReenter {
		out[c] = true
	}
	// Any callback contract accepted by an exported or escaping function, or
	// stored in an exported global/struct slot, can be supplied by external
	// code that re-enters through exported entries or directly mutates
	// caller-visible heap state (exported fields, exported structs, pointers,
	// slices, maps) even in packages with zero globals or invariants.
	for fn, params := range t.paramContract {
		if t.isEntry(fn) || t.escapes[fn] {
			for _, c := range params {
				out[c] = true
			}
		}
	}
	for g, c := range t.slotGlobals {
		if token.IsExported(g) {
			out[c] = true
		}
	}
	for sf, c := range t.slotFields {
		// Either part may hold underscores: one exported ending is enough.
		for i := range sf {
			if sf[i] == '_' && token.IsExported(sf[i+1:]) {
				out[c] = true
			}
		}
	}
	// reach: methods reaching a re-entering call, through own calls and
	// calls through contracts already found re-entering; to a fixed point,
	// so a contract fitted by a body calling through another one is too.
	reach := map[string]bool{}
	for m := range t.dynCallers {
		reach[m] = true
	}
	hits := func(callees map[string]bool) bool {
		for c := range callees {
			if reach[c] || strings.HasSuffix(c, "_call") && out[strings.TrimSuffix(c, "_call")] {
				return true
			}
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for m, callees := range t.globalCalls {
			if !reach[m] && hits(callees) {
				reach[m], changed = true, true
			}
		}
		for c, callees := range t.litCallees {
			if !out[c] && hits(callees) {
				out[c], changed = true, true
			}
		}
		for _, f := range t.fits {
			if !out[f.contract] && reach[f.fn] {
				out[f.contract], changed = true, true
			}
		}
	}
	return out
}

// litInvClauses are what an uncontracted literal with a re-entering call
// assumes and gives back: a read share of the invariant's globals, and it.
func (t *translator) litInvClauses() []string { return t.litInvClausesShare(", 1/2") }

// litInvClausesShare is litInvClauses with the cells at share (", 1/2", or "" for all).
func (t *translator) litInvClausesShare(share string) []string {
	inv := t.invAtCall()
	if len(t.invariants) == 0 || len(inv) == 0 {
		return nil
	}
	var acc []string
	for _, g := range t.invariantGlobals() {
		acc = append(acc, "acc("+globalLoc(g)+share+")")
	}
	var out []string
	if len(acc) > 0 {
		all := strings.Join(acc, " && ")
		out = append(out, "requires "+all, "ensures  "+all)
	}
	for _, c := range inv[:min(len(inv), len(t.invariants))] {
		out = append(out, "requires "+c, "ensures  "+c)
	}
	return out
}

// invKeepers are the invariant requirers that write none of its globals,
// through every callee except an entry, which owes the invariant itself.
func (t *translator) invKeepers() map[string]bool {
	inv := t.invariantGlobals()
	out := map[string]bool{}
	for m := range t.invReq {
		seen, stack, keeps := map[string]bool{m: true}, []string{m}, true
		for len(stack) > 0 && keeps {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, g := range inv {
				keeps = keeps && !t.globalWrite[c][g]
			}
			for callee := range t.globalCalls[c] {
				if !seen[callee] && !t.isEntry(callee) {
					seen[callee] = true
					stack = append(stack, callee)
				}
			}
		}
		out[m] = keeps
	}
	return out
}

// ifaceCallees names, as Iface.Method, the dynamic calls among called that
// go through an interface this package declares: the hooks that re-enter.
func (t *translator) ifaceCallees(called []string) []string {
	var out []string
	for _, c := range called {
		if !t.dynamic[c] || t.ti == nil || t.ti.pkg == nil {
			continue
		}
		for _, name := range t.ti.pkg.Scope().Names() {
			tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName)
			m, mine := strings.CutPrefix(c, dblUnderscore(name)+"_")
			if h := name + "." + m; ok && mine && types.IsInterface(tn.Type()) && !slices.Contains(out, h) {
				out = append(out, h)
			}
		}
	}
	sort.Strings(out)
	return out
}

// leftCodeInRealm: a function value of ours escaped into a realm package, or
// into an interface (any package may hold it).
func (t *translator) leftCodeInRealm() bool {
	for p := range t.escInto {
		if p == everyPkg || isRealmPath(p) {
			return true
		}
	}
	return false
}
