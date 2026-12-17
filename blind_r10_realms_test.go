package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR10_Part2_RealmsAndPersistence(t *testing.T) {
	t.Run("F5_ephemeral_realm_persist_via_alias_helper_copy_append_refused", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{
				name: "local_ptr_alias",
				src: `// PKGPATH: gno.land/r/test/f5a
package f5a
type Box struct { V any }
var globalBox Box
// @ nopanic
func PersistAlias(cur realm) {
	local := &globalBox
	local.V = cur
}
`,
			},
			{
				name: "helper_ptr_param",
				src: `// PKGPATH: gno.land/r/test/f5b
package f5b
type Box struct { V any }
var globalBox Box
func put(b *Box, v any) { b.V = v }
func PersistHelper(cur realm) {
	put(&globalBox, cur)
}
`,
			},
			{
				name: "aliased_slice_copy",
				src: `// PKGPATH: gno.land/r/test/f5c
package f5c
var gs = make([]any, 1)
func PersistCopy(cur realm) {
	dst := gs
	copy(dst, []any{cur})
}
`,
			},
			{
				name: "aliased_slice_append",
				src: `// PKGPATH: gno.land/r/test/f5d
package f5d
var gs = make([]any, 1, 4)
func PersistAppend(cur realm) {
	s := gs[:0]
	_ = append(s, cur)
}
`,
			},
			{
				name: "param_struct_store",
				src: `// PKGPATH: gno.land/r/test/f5e
package f5e
type Box struct { V any }
func PutParam(b *Box, cur realm) {
	b.V = cur
}
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := writeTempGno(t, tc.src)
				_, tr, _ := translatePackage([]string{p}, false)
				if !strings.Contains(strings.Join(tr.errs, "\n"), "cannot persist realm value") {
					t.Fatalf("%s: expected cannot persist realm value refusal, got errs=%v", tc.name, tr.errs)
				}
			})
		}
	})

	t.Run("F6_pkg_immutability_nopanic_refuses_field_index_alias_delete_copy_append", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{
				name: "struct_field",
				src: `// PKGPATH: gno.land/p/test/f6a
package f6a
type S struct { X int }
var g S
// @ nopanic
func BadField() { g.X = 1 }
`,
			},
			{
				name: "slice_index",
				src: `// PKGPATH: gno.land/p/test/f6b
package f6b
var g = []int{1}
// @ nopanic
func BadIdx() { g[0] = 2 }
`,
			},
			{
				name: "ptr_alias_field",
				src: `// PKGPATH: gno.land/p/test/f6c
package f6c
type S struct { X int }
var g S
// @ nopanic
func BadAlias() {
	p := &g
	p.X = 1
}
`,
			},
			{
				name: "map_delete",
				src: `// PKGPATH: gno.land/p/test/f6d
package f6d
var m = map[string]int{"a": 1}
// @ nopanic
func BadDel() { delete(m, "a") }
`,
			},
			{
				name: "slice_copy",
				src: `// PKGPATH: gno.land/p/test/f6e
package f6e
var g = []int{1}
// @ nopanic
func BadCopy() { copy(g, []int{2}) }
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := writeTempGno(t, tc.src)
				vpr, tr, _ := translatePackage([]string{p}, false)
				if len(tr.errs) == 0 && !strings.Contains(vpr, "nopanic: realm write") {
					t.Fatalf("%s: expected /p/ immutability refusal or realm-write assert, got neither:\n%s", tc.name, vpr)
				}
			})
		}
	})

	t.Run("F9_realms_write_laundering_grouped_var_any_and_sort", func(t *testing.T) {
		dir := t.TempDir()
		write := func(name, src string) string {
			p := filepath.Join(dir, name)
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}
		write("mutlib.gno", `// PKGPATH: gno.land/p/test/f9mutlib
package f9mutlib
type Box struct { X int }
func (b *Box) Tag() int { return b.X }
type Tagger interface { Tag() int }
func GroupedWrite(a, b *Box, c int) { b.X = 99 }
func VarAliasWrite(b *Box) {
	var p = b
	p.X = 99
}
func AnyWrite(v any) {
	b := v.(*Box)
	b.X = 99
}
func IfaceWrite(t Tagger) {
	b := t.(*Box)
	b.X = 99
}
`)
		write("victim.gno", `// PKGPATH: gno.land/r/test/f9victim
package f9victim
import "gno.land/p/test/f9mutlib"
var Data = []int{3, 1, 2}
var B = &f9mutlib.Box{X: 1}
func GetData() []int { return Data }
func GetBox() *f9mutlib.Box { return B }
`)
		att := write("attacker.gno", `// PKGPATH: gno.land/r/test/f9attacker
package f9attacker
// @ use "sort/sort"
import (
	"sort"
	"gno.land/p/test/f9mutlib"
	"gno.land/r/test/f9victim"
)
func BadSortContracted(cur realm) {
	sort.Sort(sort.IntSlice(f9victim.GetData()))
}
func BadGroupedParam(cur realm) {
	own := &f9mutlib.Box{X: 0}
	f9mutlib.GroupedWrite(own, f9victim.GetBox(), 99)
}
func BadVarAlias(cur realm) {
	f9mutlib.VarAliasWrite(f9victim.GetBox())
}
func BadAnyWrite(cur realm) {
	f9mutlib.AnyWrite(f9victim.GetBox())
}
`)
		prevFiles, prevSet := realmFiles, realmFileSet
		defer func() { realmFiles, realmFileSet = prevFiles, prevSet }()
		if _, err := loadRealms(dir); err != nil {
			t.Fatalf("loadRealms: %v", err)
		}
		vpr, tr, err := translatePackage([]string{att}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		for _, fn := range []string{"BadSortContracted", "BadGroupedParam", "BadVarAlias", "BadAnyWrite"} {
			idx := strings.Index(vpr, "method "+fn+"(")
			if idx < 0 {
				t.Fatalf("missing method %s", fn)
			}
			end := strings.Index(vpr[idx+1:], "\nmethod ")
			body := vpr[idx:]
			if end > 0 {
				body = vpr[idx : idx+1+end]
			}
			if !strings.Contains(body, "assert rlm(") || !strings.Contains(body, "may write its argument") {
				t.Errorf("%s missing cross-realm write-laundering assert:\n%s", fn, body)
			}
		}
	})
}
