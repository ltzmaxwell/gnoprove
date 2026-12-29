package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR13_Part3_RealmsStampsLaunderFrozen(t *testing.T) {
	t.Run("C07_borrowed_p_receiver_checks_caller_owned_arg_against_recv_realm", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"lib.gno": `// PKGPATH: gno.land/p/test/r13borrowlib
package r13borrowlib

type Box struct {
	V int
}

type Wrap struct {
	B *Box
}

// @ requires owns(dst.V)
// @ ensures owns(dst.V)
func (b *Box) WriteArg(dst *Box, x int) {
	dst.V = x
}

func (b *Box) WriteWrap(w Wrap, x int) {
	w.B.V = x
}

func (b *Box) ReadOnly(dst *Box) int {
	return dst.V
}
`,
			"victim.gno": `// PKGPATH: gno.land/r/test/r13borrowvictim
package r13borrowvictim

import lib "gno.land/p/test/r13borrowlib"

var Held = &lib.Box{V: 1}

func Get() *lib.Box { return Held }
`,
			"caller.gno": `// PKGPATH: gno.land/r/test/r13borrowcaller
package r13borrowcaller

import (
	lib "gno.land/p/test/r13borrowlib"
	victim "gno.land/r/test/r13borrowvictim"
)

var Own = &lib.Box{V: 2}

func AttackBorrowOwn(cur realm) {
	v := victim.Get()
	v.WriteArg(Own, 99)
}

func AttackBorrowWrap(cur realm) {
	v := victim.Get()
	w := lib.Wrap{B: Own}
	v.WriteWrap(w, 99)
}

func SafeReadOnly(cur realm) int {
	v := victim.Get()
	return v.ReadOnly(Own)
}
`,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "caller.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals:\n%s", strings.Join(tr.refusals(), "\n"))
		}
		if !strings.Contains(vpr, "assert rlm(globals().glob_Own) == (v != null ? rlm(v) : 1)") {
			t.Fatalf("expected borrowed-receiver rlm check for Own in AttackBorrowOwn:\n%s", vpr)
		}
		if !strings.Contains(vpr, "== (v != null ? rlm(v) : 1)") {
			t.Fatalf("expected borrowed-receiver rlm check for Wrap.B in AttackBorrowWrap:\n%s", vpr)
		}
		// Count writes-through checks: AttackBorrowOwn + AttackBorrowWrap only (SafeReadOnly must NOT emit one).
		if strings.Count(vpr, "write check: a /p/ call may write its argument") != 2 {
			t.Fatalf("expected exactly 2 write checks (WriteArg and WriteWrap, not ReadOnly):\n%s", vpr)
		}
	})

	t.Run("C08_persist_realm_alias_helper_range_and_nonempty_iface", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"plib.gno": `// PKGPATH: gno.land/p/test/r13wraprealm
package r13wraprealm

type HasPath interface {
	PkgPath() string
}

type OtherIface interface {
	CustomOnly() int
}

func Wrap(_ int, r realm) HasPath {
	return r
}

func WrapOther(_ int, r realm) OtherIface {
	return nil
}
`,
			"v.gno": `// PKGPATH: gno.land/r/test/r13persist
package r13persist

import plib "gno.land/p/test/r13wraprealm"

type Box struct {
	V any
}

var (
	savedBox   Box
	savedAny   any
	savedIface plib.HasPath
	savedOther plib.OtherIface
)

func helperAlias(x any) {
	p := &savedBox
	p.V = x
}

func PersistAliasHelper(cur realm) {
	helperAlias(cur)
}

func PersistRangeDirect(cur realm) {
	tmp := []any{cur}
	for _, savedAny = range tmp {
	}
}

func PersistRangeIndirect(cur realm) {
	tmp := []any{cur}
	for _, v := range tmp {
		savedAny = v
	}
}

func PersistNonEmptyIface(cur realm) {
	savedIface = plib.Wrap(0, cur)
}

// Positive control: realm does not implement OtherIface.
func SafeOtherIface(cur realm) {
	savedOther = plib.WrapOther(0, cur)
}
`,
		})
		_, tr, err := translatePackage([]string{filepath.Join(dir, "v.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		for _, want := range []string{"helperAlias", "savedAny", "savedIface"} {
			if !strings.Contains(refs, want) {
				t.Fatalf("expected refusal mentioning %s:\n%s", want, refs)
			}
		}
		if len(tr.refusals()) != 4 {
			t.Fatalf("expected exactly 4 persistence refusals (not SafeOtherIface), got %d:\n%s", len(tr.refusals()), refs)
		}
		if strings.Contains(refs, "savedOther") {
			t.Fatalf("unexpected refusal on non-realm-implemented interface savedOther:\n%s", refs)
		}
	})

	t.Run("C09_frozen_p_promoted_wrap_iife_and_direct_cross_write", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"pb.gno": `// PKGPATH: gno.land/p/test/r13frozenb
package r13frozenb

type Box struct {
	V int
}

var GlobalB = &Box{V: 1}
`,
			"pa.gno": `// PKGPATH: gno.land/p/test/r13frozena
package r13frozena

import pb "gno.land/p/test/r13frozenb"

type Inner struct {
	V int
}

type EmbedVal struct {
	*Inner
	Local int
}

var GlobalEmbed = EmbedVal{Inner: &Inner{V: 1}}

func (e EmbedVal) MutPromoted() { e.V = 99 }
func (e EmbedVal) SafeLocal()   { e.Local = 5 }

type Box struct {
	V int
}

var GlobalBox = &Box{V: 1}

type wrap struct {
	x *Box
}

func (b *Box) MutWrap()      { w := wrap{x: b}; w.x.V = 99 }
func (b *Box) MutIIFE()      { (func(p *Box) { p.V = 99 })(b) }
func (b *Box) MutLocalClos() { fn := func(p *Box) { p.V = 99 }; fn(b) }
func DirectCrossWrite()      { pb.GlobalB.V = 99 }
func AliasCrossWrite()       { q := pb.GlobalB; q.V = 99 }
`,
			"v.gno": `// PKGPATH: gno.land/r/test/r13frozenattack
package r13frozenattack

import pa "gno.land/p/test/r13frozena"

func CallPromoted(cur realm)   { pa.GlobalEmbed.MutPromoted() }
func CallMutWrap(cur realm)    { pa.GlobalBox.MutWrap() }
func CallMutIIFE(cur realm)    { pa.GlobalBox.MutIIFE() }
func CallMutClos(cur realm)    { pa.GlobalBox.MutLocalClos() }
func CallCrossWrite(cur realm) { pa.DirectCrossWrite() }
func CallAliasCross(cur realm) { pa.AliasCrossWrite() }
func CallSafeLocal(cur realm)  { pa.GlobalEmbed.SafeLocal() }
`,
		})
		_, tr, err := translatePackage([]string{filepath.Join(dir, "v.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		for _, want := range []string{
			"MutPromoted",
			"MutWrap",
			"MutIIFE",
			"MutLocalClos",
			"DirectCrossWrite",
			"AliasCrossWrite",
		} {
			if !strings.Contains(refs, want) || !strings.Contains(refs, "writes the frozen state") {
				t.Fatalf("expected frozen refusal mentioning %s:\n%s", want, refs)
			}
		}
		if strings.Contains(refs, "SafeLocal") {
			t.Fatalf("unexpected frozen refusal on value-copy direct field write SafeLocal:\n%s", refs)
		}
	})

	t.Run("C10_launder_struct_multi_twoarg_and_closure_field", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"plib.gno": `// PKGPATH: gno.land/p/test/r13launder
package r13launder

type Victim struct {
	Field int64
}

type wrap struct {
	x *Victim
}

func pair(v *Victim) (int, *Victim) { return 0, v }
func pick(_ int, v *Victim) *Victim { return v }

func TamperStruct(o *Victim, s int64)       { w := wrap{x: o}; w.x.Field = s }
func TamperMulti(o *Victim, s int64)        { _, p := pair(o); p.Field = s }
func TamperTwoArg(o *Victim, s int64)       { p := pick(0, o); p.Field = s }
func TamperClosureField(o *Victim, s int64) { h := struct{ f func() }{f: func() { o.Field = s }}; h.f() }
func TamperClosureSlice(o *Victim, s int64) { fs := []func(){func() { o.Field = s }}; fs[0]() }
`,
			"victim.gno": `// PKGPATH: gno.land/r/test/r13laundervictim
package r13laundervictim

import plib "gno.land/p/test/r13launder"

var held = &plib.Victim{}

func Ledger() *plib.Victim { return held }
`,
			"attacker.gno": `// PKGPATH: gno.land/r/test/r13launderattacker
package r13launderattacker

import (
	plib "gno.land/p/test/r13launder"
	victim "gno.land/r/test/r13laundervictim"
)

func AttackStruct(cur realm)       { p := victim.Ledger(); plib.TamperStruct(p, int64(7)) }
func AttackMulti(cur realm)        { p := victim.Ledger(); plib.TamperMulti(p, int64(7)) }
func AttackTwoArg(cur realm)       { p := victim.Ledger(); plib.TamperTwoArg(p, int64(7)) }
func AttackClosureField(cur realm) { p := victim.Ledger(); plib.TamperClosureField(p, int64(7)) }
func AttackClosureSlice(cur realm) { p := victim.Ledger(); plib.TamperClosureSlice(p, int64(7)) }
`,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "attacker.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals:\n%s", strings.Join(tr.refusals(), "\n"))
		}
		if got := strings.Count(vpr, "assert rlm(p) == 1"); got != 5 {
			t.Fatalf("expected 5 write-laundering stamp assertions, got %d:\n%s", got, vpr)
		}
	})

	t.Run("C11_foreignWriteCall_ptr_alias_callee_alias_and_helper", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"other.gno": `// PKGPATH: gno.land/r/test/r13fwother
package r13fwother

type Box struct {
	V int
}

func (b *Box) Set(cur realm, n int)         { b.V = n }
func SetAlias(cur realm, b *Box, n int)     { q := b; q.V = n }
func setHelper(b *Box, n int)               { b.V = n }
func SetHelper(cur realm, b *Box, n int)    { setHelper(b, n) }
func NewBox() *Box                          { return &Box{} }
`,
			"caller.gno": `// PKGPATH: gno.land/r/test/r13fwcaller
package r13fwcaller

import other "gno.land/r/test/r13fwother"

var g other.Box

func AttackPtrAlias(cur realm)  { p := &g; p.Set(cross(cur), 7) }
func AttackSetAlias(cur realm)  { other.SetAlias(cross(cur), &g, 7) }
func AttackSetHelper(cur realm) { other.SetHelper(cross(cur), &g, 7) }
func SafeRemoteBox(cur realm)   { b := other.NewBox(); b.Set(cross(cur), 7) }
`,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "caller.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals:\n%s", strings.Join(tr.refusals(), "\n"))
		}
		for _, want := range []string{
			"inferred: owned(Box) of Set, which this call may run",
			"inferred: owned(Box) of SetAlias, which this call may run",
			"inferred: owned(Box) of SetHelper, which this call may run",
		} {
			if !strings.Contains(vpr, want) {
				t.Fatalf("expected foreignWriteCall assertion %q:\n%s", want, vpr)
			}
		}
		if got := strings.Count(vpr, "inferred: owned(Box)"); got != 3 {
			t.Fatalf("expected exactly 3 foreignWriteCall assertions (not SafeRemoteBox), got %d:\n%s", got, vpr)
		}
	})
}
