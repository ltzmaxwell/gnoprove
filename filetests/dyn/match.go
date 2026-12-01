package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// resolver maps a static EXPOSED witness back into the VM object graph: the
// head name is a package variable, and the field and index steps walk from it.
type resolver struct {
	w     *walkGraph
	names map[string]map[string]gno.TypedValue
}

func (r *resolver) resolve(e entry) ([]gno.TypedValue, bool) {
	by, ok := r.names[e.realm]
	if !ok {
		return nil, false
	}
	tv, ok := by[e.name]
	if !ok {
		return nil, false
	}
	cur := []gno.TypedValue{tv}
	for _, s := range pathSteps(e.head, e.name) {
		var next []gno.TypedValue
		for _, t := range cur {
			next = append(next, r.applyStep(t, s)...)
		}
		cur = next
		if len(cur) == 0 {
			return nil, true
		}
	}
	return cur, true
}

func pathSteps(head, name string) []string {
	var out []string
	i := len(name)
	for i < len(head) {
		if head[i] == 46 {
			j := i + 1
			for j < len(head) && head[j] != 46 && head[j] != 91 {
				j++
			}
			out = append(out, head[i:j])
			i = j
			continue
		}
		if head[i] == 91 {
			j := strings.IndexByte(head[i:], 93)
			if j < 0 {
				break
			}
			out = append(out, head[i:i+j+1])
			i += j + 1
			continue
		}
		break
	}
	return out
}

func unwrapHeap(tv gno.TypedValue) gno.TypedValue {
	for i := 0; i < 8; i++ {
		hi, ok := tv.V.(*gno.HeapItemValue)
		if !ok {
			break
		}
		tv = hi.Value
	}
	return tv
}

func (r *resolver) applyStep(tv gno.TypedValue, s string) []gno.TypedValue {
	tv = unwrapHeap(tv)
	// Go dereferences pointers for field and index selection; static
	// witnesses spell the source path, so a package variable `*box` is read
	// as `.S` directly.
	if pv, ok := tv.V.(gno.PointerValue); ok {
		if pv.TV == nil || pv.TV.V == nil {
			return nil
		}
		if s == "[*]" {
			return []gno.TypedValue{*pv.TV}
		}
		return r.applyStep(*pv.TV, s)
	}
	if pv, ok := tv.V.(*gno.PointerValue); ok {
		if pv == nil || pv.TV == nil || pv.TV.V == nil {
			return nil
		}
		if s == "[*]" {
			return []gno.TypedValue{*pv.TV}
		}
		return r.applyStep(*pv.TV, s)
	}
	if strings.HasPrefix(s, ".") {
		f := s[1:]
		sv, ok := tv.V.(*gno.StructValue)
		if !ok {
			return nil
		}
		names := structFields(tv.T)
		for i, n := range names {
			if n == f {
				return []gno.TypedValue{sv.Fields[i]}
			}
		}
		if idx, err := strconv.Atoi(f); err == nil && idx >= 0 && idx < len(sv.Fields) {
			return []gno.TypedValue{sv.Fields[idx]}
		}
		return nil
	}
	if !strings.HasPrefix(s, "[") {
		return nil
	}
	key := strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	switch v := tv.V.(type) {
	case gno.RefValue:
		if o := r.w.obj(v.ObjectID); o != nil {
			if debug {
				fmt.Fprintf(os.Stderr, "DEBUG ref %s: object %T\n", s, o)
			}
			return []gno.TypedValue{{V: o}}
		}
	case *gno.SliceValue:
		if o := r.w.baseObject(v.Base); o != nil {
			return elementTVs(gno.TypedValue{V: o}, key)
		}
	case *gno.ArrayValue:
		return elementTVs(tv, key)
	case *gno.MapValue:
		var out []gno.TypedValue
		if v.List != nil {
			for it := v.List.Head; it != nil; it = it.Next {
				out = append(out, it.Value)
			}
		}
		return out
	}
	return nil
}

func (r *resolver) pointee(pv *gno.PointerValue) []gno.TypedValue {
	if pv.TV != nil && pv.TV.V != nil {
		return []gno.TypedValue{*pv.TV}
	}
	if o := r.w.baseObject(pv.Base); o != nil {
		return []gno.TypedValue{{V: o}}
	}
	return nil
}

func elementTVs(tv gno.TypedValue, key string) []gno.TypedValue {
	if av, ok := tv.V.(*gno.ArrayValue); ok {
		if key == "*" {
			return append([]gno.TypedValue(nil), av.List...)
		}
		if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(av.List) {
			return []gno.TypedValue{av.List[i]}
		}
	}
	return nil
}

func (r *resolver) coverage(tvs []gno.TypedValue) map[gno.ObjectID]bool {
	out := map[gno.ObjectID]bool{}
	for _, tv := range tvs {
		r.w.walk(tv, "", func(o gno.Object, oid gno.ObjectID, path string) {
			out[r.w.unitOf(o)] = true
		})
	}
	return out
}

func normWitness(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 91 {
			j := strings.IndexByte(s[i:], 93)
			if j < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString("[*]")
			i += j + 1
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// pathCovers is the walker-path fallback for entries whose head names a local
// the resolver cannot reach: the holder path and the entry must share a prefix.
func (r *resolver) pathCovers(info exposedUnit, entries []entry) bool {
	dp := strings.TrimPrefix(info.holder, info.holderRe+":")
	for _, e := range entries {
		if e.realm != info.holderRe || e.name != witnessName(dp) {
			continue
		}
		a, b := normWitness(e.head), normWitness(dp)
		if strings.HasPrefix(b, a) || strings.HasPrefix(a, b) {
			return true
		}
	}
	return false
}

func fmtTV(tv gno.TypedValue) string {
	if o, ok := tv.V.(gno.Object); ok {
		return o.GetObjectID().String()
	}
	return fmt.Sprintf("%T", tv.V)
}

func declNamesDir(dir string) []gno.Name {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []gno.Name
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".gno") || isZFile(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, declNames(b)...)
	}
	return out
}

// declNames is the fallback for a filetest package whose block source is not
// loaded: top-level declarations in order, matching the block value order.
func declNames(src []byte) []gno.Name {
	var out []gno.Name
	grouped := false
	for _, ln := range strings.Split(string(src), "\n") {
		trim := strings.TrimSpace(ln)
		if trim == "" || strings.HasPrefix(trim, "//") {
			continue
		}
		indented := len(ln) > 0 && (ln[0] == 32 || ln[0] == 9)
		if grouped {
			if trim == ")" {
				grouped = false
				continue
			}
			out = append(out, specNames(trim)...)
			continue
		}
		if indented {
			continue
		}
		switch {
		case strings.HasPrefix(trim, "var ("), strings.HasPrefix(trim, "const ("), strings.HasPrefix(trim, "type ("):
			grouped = true
		case strings.HasPrefix(trim, "var "):
			out = append(out, specNames(trim[4:])...)
		case strings.HasPrefix(trim, "const "):
			out = append(out, specNames(trim[6:])...)
		case strings.HasPrefix(trim, "type "):
			out = append(out, specNames(trim[5:])...)
		case strings.HasPrefix(trim, "func "):
			rest := trim[5:]
			if strings.HasPrefix(rest, "(") {
				continue
			}
			if i := strings.IndexAny(rest, "( "); i > 0 {
				out = append(out, gno.Name(rest[:i]))
			}
		}
	}
	return out
}

func specNames(spec string) []gno.Name {
	if i := strings.Index(spec, "="); i >= 0 {
		spec = spec[:i]
	}
	var out []gno.Name
	for _, part := range strings.Split(spec, ",") {
		f := strings.Fields(part)
		if len(f) > 0 && f[0] != "(" && f[0] != ")" {
			out = append(out, gno.Name(f[0]))
		}
	}
	return out
}

func refusalLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, "unsupported:") || strings.Contains(l, "error") || strings.Contains(l, "not found") {
			return l
		}
	}
	return s
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, 10); i >= 0 {
		s = s[:i]
	}
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

// runRoot checks every z_*_filetest.gno under root against gnoprove -realms.
func runRoot(rep *report, root, gnoRoot, bin string) {
	scs := discover(root)
	if len(scs) == 0 {
		rep.body = append(rep.body, "== "+root+": no z_*_filetest.gno")
	}
	for _, sc := range scs {
		rep.body = append(rep.body, "== "+sc.name)
		all, conflicts := collectPkgs([]string{sc.root})
		if len(conflicts) > 0 {
			rep.skipped++
			rep.body = append(rep.body, "  SKIPPED: two dirs claim module "+conflicts[0])
			continue
		}
		mods := scenarioMods(sc, all)
		flat, _, err := flattenScenario(sc, mods)
		if err != nil {
			rep.skipped++
			rep.body = append(rep.body, "  SKIPPED: "+firstLine(err.Error()))
			continue
		}
		entries, done, untranslated, raw, serr := staticEntries(bin, flat, gnoRoot)
		if serr != nil && len(entries) == 0 {
			rep.body = append(rep.body, "  static: refused: "+firstLine(refusalLine(raw)))
		}
		if os.Getenv("DYN_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "DEBUG %s err=%v\n%s\n", sc.name, serr, raw)
		}
		vm, err := runScenario(sc, mods, gnoRoot)
		os.RemoveAll(flat)
		if err != nil {
			rep.skipped++
			rep.body = append(rep.body, "  SKIPPED: VM cannot run it: "+firstLine(err.Error()))
			continue
		}
		exp := vm.exposed()
		modSet := map[string]bool{}
		for mod := range mods {
			modSet[mod] = true
		}
		for u, info := range exp {
			if !modSet[info.realm] {
				delete(exp, u)
			}
		}
		var units []string
		for u, info := range exp {
			units = append(units, fmt.Sprintf("  unit %s reachable from %s", vm.w.unitPath(u), info.holder))
		}
		sort.Strings(units)
		rep.body = append(rep.body, units...)
		res := &resolver{w: vm.w, names: vm.names}
		covered := map[gno.ObjectID]bool{}
		resolved, unresolved, over := 0, 0, 0
		var unresolvedLines []string
		var failed []entry
		for _, e := range entries {
			tvs, ok := res.resolve(e)
			if !ok || len(tvs) == 0 {
				failed = append(failed, e)
				if debug {
					by := res.names[e.realm]
					tv, rootOK := by[e.name]
					if rootOK {
						fmt.Fprintf(os.Stderr, "DEBUG unresolved %s %s: root %s type %T value %T\n", e.realm, e.head, e.name, tv.T, tv.V)
					} else {
						fmt.Fprintf(os.Stderr, "DEBUG unresolved %s %s: root %s not in block (names %d)\n", e.realm, e.head, e.name, len(by))
					}
				}
				continue
			}
			cov := res.coverage(tvs)
			hit := false
			for u := range cov {
				covered[u] = true
				if _, x := exp[u]; x {
					hit = true
				}
			}
			if !hit {
				over++
			}
		}
		var misses, untranslatedLines []string
		unchecked, untranslatedCount := 0, 0
		uncoveredByRealm := map[string]bool{}
		for u, info := range exp {
			if covered[u] || res.pathCovers(info, entries) {
				continue
			}
			uncoveredByRealm[info.realm] = true
			if !done[info.realm] {
				if msg, ok := untranslated[info.realm]; ok {
					untranslatedCount++
					untranslatedLines = append(untranslatedLines, fmt.Sprintf("  unchecked (untranslated) %s: %s", info.realm, firstLine(msg)))
					continue
				}
				unchecked++
				continue
			}
			misses = append(misses, fmt.Sprintf("MISS %s %s reachable from %s", info.realm, vm.w.unitPath(u), info.holder))
		}
		for _, e := range failed {
			if uncoveredByRealm[e.realm] {
				unresolved++
				unresolvedLines = append(unresolvedLines, fmt.Sprintf("  unresolved %s %s (%s)", e.realm, e.head, e.reason))
				continue
			}
			// A static witness with no VM object for its realm is an
			// over-approximation: it was never observed dynamically.
			over++
		}
		// Every entry that is not unresolved was checked: it either mapped to
		// a VM object, or was shown to be unobserved (an over-approximation).
		resolved = len(entries) - unresolved
		sort.Strings(misses)
		sort.Strings(untranslatedLines)
		rep.scenarios++
		rep.dynUnits += len(exp)
		rep.staticEntries += len(entries)
		rep.resolved += resolved
		rep.unresolved += unresolved
		rep.over += over
		rep.unchecked += unchecked
		rep.untranslated += untranslatedCount
		rep.misses += len(misses)
		rep.body = append(rep.body, fmt.Sprintf("  dynamic-exposed: %d units", len(exp)))
		rep.body = append(rep.body, fmt.Sprintf("  static-entries: %d (resolved %d, unresolved %d)", len(entries), resolved, unresolved))
		rep.body = append(rep.body, unresolvedLines...)
		rep.body = append(rep.body, fmt.Sprintf("  misses: %d", len(misses)))
		rep.body = append(rep.body, fmt.Sprintf("  unchecked (realm refused): %d", unchecked))
		rep.body = append(rep.body, fmt.Sprintf("  unchecked (untranslated): %d", untranslatedCount))
		rep.body = append(rep.body, fmt.Sprintf("  over-approximation: %d entries never observed dynamically", over))
		rep.body = append(rep.body, misses...)
		rep.body = append(rep.body, untranslatedLines...)
	}
}
