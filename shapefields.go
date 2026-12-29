package main

import (
	"fmt"
	"go/types"
	"regexp"
	"sort"
	"strings"
)

// shapeFields is one struct's heap fields: its Go shape (field names and
// types as conversion compares them, tags ignored) and each declared field.
type shapeFields struct {
	shape string
	decls []string // "name: ViperType", in order
}

func (t *translator) noteFieldShape(owner string, st *types.Struct, decls []string) {
	if owner == "" || st == nil || st.NumFields() == 0 || len(decls) != st.NumFields() {
		return
	}
	if t.fieldShapes == nil {
		t.fieldShapes = map[string]shapeFields{}
	}
	t.fieldShapes[owner] = shapeFields{identityTypeString(st), decls}
}

var reFieldRef = regexp.MustCompile(`[A-Za-z0-9_$]+`)

// shapeUnifyKey is the equivalence key unifyShapeFields uses for owner: two
// same-shape structs share heap fields iff their keys agree on every field's
// Viper declaration and fieldMeta (slot contract, boxing, heapArray, etc.).
func (t *translator) shapeUnifyKey(owner string) string {
	sf, ok := t.fieldShapes[owner]
	if !ok {
		return ""
	}
	k := sf.shape
	for _, d := range sf.decls {
		k += "\x00" + d + "\x00" + t.fieldMeta(owner+"_"+strings.SplitN(d, ":", 2)[0])
	}
	return k
}

// unifyShapeFields gives structs of one shape one set of heap fields, so a
// write through (*B)(pa) reaches pa's fields (T298); a same-shape class whose
// field types or fieldMeta differ keeps its own fields.
func (t *translator) unifyShapeFields(all string) string {
	groups := map[string][]string{}
	for owner := range t.fieldShapes {
		k := t.shapeUnifyKey(owner)
		groups[k] = append(groups[k], owner)
	}
	rename := map[string]string{}
	for _, owners := range groups {
		if len(owners) < 2 {
			continue
		}
		sort.Strings(owners)
		for _, o := range owners[1:] {
			for _, d := range t.fieldShapes[o].decls {
				f, _, _ := strings.Cut(d, ":")
				rename[o+"_"+f] = owners[0] + "_" + f
			}
		}
	}
	t.fieldRename = rename
	if len(rename) == 0 {
		return all
	}
	lines := strings.Split(all, "\n")
	out := lines[:0]
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "field "); ok {
			if name, _, ok := strings.Cut(rest, ":"); ok && rename[name] != "" {
				continue // the canonical owner declares it
			}
		}
		out = append(out, renameFieldRefs(line, rename))
	}
	oneTicket(out)
	return strings.Join(out, "\n")
}

var reHeld = regexp.MustCompile(`^(\s*held\d+ := )(.*perm\(.*)$`)

// oneTicket: two fields that became one hold one ticket. A forget that reads
// both shares before giving either up would give the same ticket up twice, so
// the second share it reads in one run of lines is none.
func oneTicket(lines []string) {
	seen := map[string]bool{}
	for i, l := range lines {
		m := reHeld.FindStringSubmatch(l)
		if m == nil {
			clear(seen)
			continue
		}
		if seen[m[2]] {
			lines[i] = m[1] + "none"
		}
		seen[m[2]] = true
	}
}

// fieldMeta is what the model attaches to one Owner_field beyond its type:
// two fields merge only when it agrees (a slot contract differs: no merge).
func (t *translator) fieldMeta(key string) string {
	return fmt.Sprintf("%s|%v|%s|%s|%d", t.slotFields[key], t.refField[key], t.refStruct[key], t.cellField[key], t.heapArray[key])
}

// renameFieldRefs renames a field where Viper names one: after a dot, or in
// a new(...) list; any other token of that spelling is left alone.
func renameFieldRefs(line string, rename map[string]string) string {
	idx := reFieldRef.FindAllStringIndex(line, -1)
	var b strings.Builder
	last := 0
	for _, m := range idx {
		to := rename[line[m[0]:m[1]]]
		if to == "" {
			continue
		}
		before := line[:m[0]]
		inNew := strings.LastIndex(before, "new(") > strings.LastIndex(before, ")")
		if !strings.HasSuffix(before, ".") && !inNew {
			continue
		}
		b.WriteString(line[last:m[0]])
		b.WriteString(to)
		last = m[1]
	}
	if last == 0 {
		return line
	}
	b.WriteString(line[last:])
	return b.String()
}
