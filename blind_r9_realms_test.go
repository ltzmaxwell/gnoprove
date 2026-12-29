package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR9_Part2_RealmsAndStamps(t *testing.T) {
	t.Run("C06_p_nopanic_slice_and_map_writes_assert_not_assume", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/p/audit/r9c06
package r9c06

var frozen = []int{1, 2}
var frozenMap = map[string]int{"a": 1}

// @ nopanic
// @ requires ownsAll(frozen)
func CopyFrozen() int {
	src := []int{99}
	return copy(frozen, src)
}

// @ nopanic
// @ requires ownsAll(dst)
func AppendParam(dst []int) []int {
	return append(dst, 1)
}

// @ nopanic
// @ requires ownsMap(frozenMap)
func DeleteFrozen() {
	delete(frozenMap, "a")
}

// @ requires ownsAll(dst)
func NonNopanicCopy(dst []int) int {
	src := []int{99}
	return copy(dst, src)
}
`
		p := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("unexpected translate error: err=%v errs=%v", err, tr.errs)
		}
		// CopyFrozen, AppendParam, DeleteFrozen must emit assert under nopanic.
		for _, fn := range []string{"method CopyFrozen(", "method AppendParam(", "method DeleteFrozen("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("missing %s in vpr", fn)
			}
			end := strings.Index(vpr[idx+len(fn):], "\nmethod ")
			body := vpr[idx:]
			if end > 0 {
				body = vpr[idx : idx+len(fn)+end]
			}
			if !strings.Contains(body, "assert (") || !strings.Contains(body, "nopanic: realm write") {
				t.Fatalf("%s must emit assert under // @ nopanic:\n%s", fn, body)
			}
			if strings.Contains(body, "assume (") && strings.Contains(body, "==> rlm(") {
				t.Fatalf("%s must not downgrade realm write check to assume:\n%s", fn, body)
			}
		}
		// Non-nopanic /p/ function keeps assume.
		idx := strings.Index(vpr, "method NonNopanicCopy(")
		if idx < 0 {
			t.Fatal("missing NonNopanicCopy")
		}
		if !strings.Contains(vpr[idx:], "assume (") {
			t.Fatalf("NonNopanicCopy should keep assume in /p/ without nopanic:\n%s", vpr[idx:])
		}
	})

	t.Run("C07_refuse_persist_realm_across_multireturn_helpers_copy_and_closures", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{
				name: "multi_return_helper",
				src: `// PKGPATH: gno.land/r/audit/r9c07a
package r9c07a
var saved any
func wrap(cur realm) (any, int) { return cur, 1 }
func Persist(cur realm) { saved, _ = wrap(cur) }
`,
			},
			{
				name: "single_return_helper",
				src: `// PKGPATH: gno.land/r/audit/r9c07b
package r9c07b
var saved any
func wrap(cur realm) any { return cur }
func Persist(cur realm) { saved = wrap(cur) }
`,
			},
			{
				name: "struct_field_taint",
				src: `// PKGPATH: gno.land/r/audit/r9c07c
package r9c07c
type H struct { R any }
var saved any
func Persist(cur realm) {
	h := H{R: cur}
	saved = h.R
}
`,
			},
			{
				name: "copy_into_pkg_slice",
				src: `// PKGPATH: gno.land/r/audit/r9c07d
package r9c07d
var saved []any
func Persist(cur realm) {
	local := []any{cur}
	copy(saved, local)
}
`,
			},
			{
				name: "helper_persists_non_realm_param",
				src: `// PKGPATH: gno.land/r/audit/r9c07e
package r9c07e
var saved any
func save(r any) { saved = r }
func Persist(cur realm) { save(cur) }
`,
			},
			{
				name: "escaping_closure_captures_tainted_local",
				src: `// PKGPATH: gno.land/r/audit/r9c07f
package r9c07f
var fn func() any
func Persist(cur realm) {
	var a any = cur
	fn = func() any { return a }
}
`,
			},
			{
				name: "local_helper_returns_realm_wrapped_in_error",
				src: `// PKGPATH: gno.land/r/audit/r9c07g
package r9c07g
type badErr struct { r realm }
func (badErr) Error() string { return "bad" }
var saved error
func wrapErr(cur realm) error { return badErr{r: cur} }
func Persist(cur realm) { saved = wrapErr(cur) }
`,
			},
			{
				name: "local_helper_named_return_realm",
				src: `// PKGPATH: gno.land/r/audit/r9c07h
package r9c07h
var saved any
func wrapNamed(cur realm) (out any) {
	out = cur
	return
}
func Persist(cur realm) { saved = wrapNamed(cur) }
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "p.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, _ := translatePackage([]string{p}, false)
				joined := strings.Join(tr.errs, "\n")
				if !strings.Contains(joined, "cannot persist realm value") {
					t.Fatalf("expected cannot persist realm value refusal for %s, got errs=%v", tc.name, tr.errs)
				}
			})
		}

		// Positive case: local use of wrap(cur) without persisting must NOT be refused.
		dir := t.TempDir()
		okSrc := `// PKGPATH: gno.land/r/audit/r9c07ok
package r9c07ok
func wrap(cur realm) (any, int) { return cur, 1 }
func UseLocally(cur realm) int {
	a, n := wrap(cur)
	_ = a
	return n
}
`
		p := filepath.Join(dir, "ok.gno")
		if err := os.WriteFile(p, []byte(okSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("local non-persisting realm use should not be refused: err=%v errs=%v", err, tr.errs)
		}
	})

	t.Run("C08_libStamps_blocks_wrapped_any_converted_and_frozen_globals", func(t *testing.T) {
		dir := t.TempDir()
		boxlib := `// PKGPATH: gno.land/p/audit/r9boxlib
package r9boxlib

type Box struct { Val int }
type AliasBox struct { Val int }
type Wrap struct { B *Box }

var Frozen = &Box{Val: 42}
var frozenVal = Box{Val: 7}

func Unwrap(w Wrap) *Box           { return w.B }
func UnwrapAny(x any) *Box         { return x.(*Box) }
func Convert(a *AliasBox) *Box     { return (*Box)(a) }
func ElemAddr(s []Box) *Box        { return &s[0] }
func GetFrozen() *Box              { return Frozen }
func GetFrozenValAddr() *Box       { return &frozenVal }
`
		attacker := `// PKGPATH: gno.land/r/audit/r9attacker
package r9attacker

import "gno.land/p/audit/r9boxlib"

func CallAll(cur realm, b *r9boxlib.Box, a *r9boxlib.AliasBox, s []r9boxlib.Box) {
	_ = r9boxlib.Unwrap(r9boxlib.Wrap{B: b})
	_ = r9boxlib.UnwrapAny(b)
	_ = r9boxlib.Convert(a)
	_ = r9boxlib.ElemAddr(s)
	_ = r9boxlib.GetFrozen()
	_ = r9boxlib.GetFrozenValAddr()
}
`
		if err := os.WriteFile(filepath.Join(dir, "boxlib.gno"), []byte(boxlib), 0o644); err != nil {
			t.Fatal(err)
		}
		attPath := filepath.Join(dir, "attacker.gno")
		if err := os.WriteFile(attPath, []byte(attacker), 0o644); err != nil {
			t.Fatal(err)
		}
		oldRealms := realmFiles
		defer func() { realmFiles = oldRealms }()
		if _, err := loadRealms(dir); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{attPath}, false)
		if err != nil || len(tr.errs) != 1 || !strings.Contains(tr.errs[0], "Convert may run the conversion") {
			t.Fatalf("unexpected translate error: err=%v errs=%v", err, tr.errs)
		}
		if strings.Contains(vpr, "a library allocation") {
			t.Fatalf("libStamps must NOT stamp any of Unwrap/UnwrapAny/Convert/ElemAddr/GetFrozen/GetFrozenValAddr:\n%s", vpr)
		}
	})

	t.Run("C11_appendAll_preserves_dst_stamp_when_src_empty", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/audit/r9c11
package r9c11

// @ requires ownsAll(s)
// @ requires len(s) > 0
func AppendEmpty(cur realm, s []int) []int {
	empty := []int{}
	return append(s, empty...)
}
`
		p := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("unexpected translate error: err=%v errs=%v", err, tr.errs)
		}
		if !strings.Contains(vpr, ".slice_len == 0 ==> rlm(") || !strings.Contains(vpr, ") == rlm(s)") {
			t.Fatalf("appendAll must preserve rlm(dst) when src is empty:\n%s", vpr)
		}
	})
}
