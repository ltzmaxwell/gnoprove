package main

import (
	"fmt"
	"go/types"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// autoFrame enables automatic default permission framing for pointer receivers,
// struct-pointer parameters, and slice parameters of functions whose contracts
// do not already specify explicit acc(...) permissions. This lets users run
// -check-overflow or functional postconditions on unannotated Gno packages
// without manually writing separation-logic permission boilerplate.
var autoFrame bool

// autoFrameClauses synthesizes default nil-guarded `requires` / `ensures`
// field and slice-header/element permissions for fd when -auto-frame is active
// and neither author nor existing contract clauses already grant permissions on
// that parameter.
func (t *translator) autoFrameClauses(fd *gnolang.FuncDecl, author, existing []string) []string {
	if !autoFrame {
		return nil
	}
	// If the author wrote explicit acc(...) permissions, respect their framing.
	for _, c := range author {
		if strings.Contains(c, "acc(") {
			return nil
		}
	}
	// Track fields already granted in existing clauses (e.g. pointerFacts or type invariants)
	// so we never double-grant permission to the same location.
	hasGrant := func(loc string) bool {
		needle := "acc(" + loc
		for _, c := range existing {
			if strings.Contains(c, needle) {
				return true
			}
		}
		return false
	}

	var formals []gnolang.FieldTypeExpr
	if fd.IsMethod && fd.Recv.Name != "" && fd.Recv.Name != "_" {
		formals = append(formals, fd.Recv)
	}
	for _, p := range fd.Type.Params {
		if p.Name != "" && p.Name != "_" {
			formals = append(formals, p)
		}
	}

	sliceGrant := func(guard, expr string, typ types.Type) []string {
		hdr := fmt.Sprintf("acc(%s.slice_arr) && acc(%s.slice_off) && acc(%s.slice_len) && acc(%s.slice_cap) && %s.slice_len >= 0 && %s.slice_off >= 0 && %s.slice_len <= %s.slice_cap",
			expr, expr, expr, expr, expr, expr, expr, expr)
		clauses := []string{
			fmt.Sprintf("requires %s ==> %s", guard, hdr),
			fmt.Sprintf("ensures  %s ==> %s", guard, hdr),
		}
		if ef := t.sliceElem(typ); ef != "" {
			q1 := t.havocBound('q')
			q2 := t.havocBound('q')
			clauses = append(clauses,
				fmt.Sprintf("requires %s ==> (forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(aloc(%s.slice_arr, %s).%s))",
					guard, q1, expr, q1, expr, q1, q1, expr, expr, expr, q1, ef),
				fmt.Sprintf("ensures  %s ==> (forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(aloc(%s.slice_arr, %s).%s))",
					guard, q2, expr, q2, expr, q2, q2, expr, expr, expr, q2, ef),
			)
		}
		return clauses
	}

	var out []string
	recorded := map[string]bool{}
	noteAutoFrame := func(pn string) {
		if t.safety || recorded[pn] {
			return
		}
		recorded[pn] = true
		t.premises = append(t.premises, fmt.Sprintf("auto-frame: %s for %s", pn, gnoDisplayName(fd)))
	}
	for _, f := range formals {
		pn := ident(string(f.Name))
		if pn == "" {
			continue
		}
		before := len(out)
		// Case 1: pointer to a non-struct scalar/named type (e.g. *seqid.ID receiver).
		if field := t.pointeeField(f.Type); field != "" {
			loc := pn + "." + field
			if !hasGrant(loc) {
				out = append(out,
					fmt.Sprintf("requires %s != null ==> acc(%s)", pn, loc),
					fmt.Sprintf("ensures  %s != null ==> acc(%s)", pn, loc),
				)
				noteAutoFrame(pn)
			}
			continue
		}
		gt := t.ti.at(f.Type.GetSpan())
		if gt == nil {
			continue
		}
		// Case 2: pointer to a local declared struct (*S).
		if ptr, ok := gt.Underlying().(*types.Pointer); ok {
			sname := t.structKeyOf(ptr.Elem())
			if sname != "" && t.structs[sname] && len(t.fields[sname]) > 0 {
				for _, sf := range t.fields[sname] {
					loc := fmt.Sprintf("%s.%s_%s", pn, sname, sf.name)
					if hasGrant(loc) {
						continue
					}
					out = append(out,
						fmt.Sprintf("requires %s != null ==> acc(%s)", pn, loc),
						fmt.Sprintf("ensures  %s != null ==> acc(%s)", pn, loc),
					)
					if sf.goTyp != nil && isSliceType(sf.goTyp) {
						// In gnoprove's Viper encoding, every valid Gno slice (including a nil slice
						// with slice_len == 0) is a non-null header Ref.
						out = append(out,
							fmt.Sprintf("requires %s != null ==> %s != null", pn, loc),
							fmt.Sprintf("ensures  %s != null ==> %s != null", pn, loc),
						)
						out = append(out, sliceGrant(fmt.Sprintf("%s != null", pn), loc, sf.goTyp)...)
					}
				}
			}
			if len(out) > before {
				noteAutoFrame(pn)
			}
			continue
		}
		// Case 3: slice parameter ([]T).
		if isSliceType(gt) && !hasGrant(pn+".slice_arr") {
			out = append(out, fmt.Sprintf("requires %s != null", pn))
			out = append(out, sliceGrant(pn+" != null", pn, gt)...)
			noteAutoFrame(pn)
		}
	}
	return out
}
