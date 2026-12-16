package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupRealmsTempDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := loadRealms(dir); err != nil {
		t.Fatalf("loadRealms(%s): %v", dir, err)
	}
	t.Cleanup(func() {
		realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
		realmPrevFacts = map[string]map[string][]string{}
	})
	return dir
}

func TestBlindR12_Part3_RealmsStampsLaunderFrozen(t *testing.T) {
	t.Run("C04_persist_realm_value_in_map_key", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "persistkey.gno")
		src := `// PKGPATH: gno.land/r/test/persistkey
package persistkey

var (
	savedMap  = map[realm]int{}
	savedMap2 map[realm]int
	savedMap3 map[realm]int
)

// @ nopanic
func PersistViaMapKeyPtr(cur realm, b realm) {
	savedMap[b] = 1
}

// @ nopanic
func PersistViaMapLitKeyPtr(cur realm, b realm) {
	savedMap2 = map[realm]int{b: 1}
}

// @ nopanic
func PersistViaLocalMapTaint(cur realm, b realm) {
	m := map[realm]int{}
	m[b] = 1
	savedMap3 = m
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if len(tr.refusals()) < 3 {
			t.Fatalf("expected 3 refusals for realm map-key persistence, got %d:\n%s", len(tr.refusals()), refs)
		}
		for _, want := range []string{"savedMap[...]", "savedMap2", "savedMap3"} {
			if !strings.Contains(refs, want) || !strings.Contains(refs, "cannot persist realm value") {
				t.Fatalf("expected cannot persist realm value refusal mentioning %s:\n%s", want, refs)
			}
		}
	})

	t.Run("C10_launder_arr_of_struct_and_2d_arr", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"p_box.gno": `// PKGPATH: gno.land/p/test/boxc10
package boxc10

type Box struct {
	Val int
}

type Wrap struct {
	B *Box
}

func TouchWrapArr(a [1]Wrap) {
	a[0].B.Val = 99
}

func TouchArr2D(a [1][1]*Box) {
	a[0][0].Val = 99
}
`,
			"r_victim.gno": `// PKGPATH: gno.land/r/test/victimc10
package victimc10

import "gno.land/p/test/boxc10"

var b = &boxc10.Box{Val: 1}

func GetBox() *boxc10.Box { return b }
`,
			"r_launder.gno": `// PKGPATH: gno.land/r/test/launderc10
package launderc10

import (
	"gno.land/p/test/boxc10"
	"gno.land/r/test/victimc10"
)

func W2a_ArrOfStruct(cur realm) {
	a := [1]boxc10.Wrap{{B: victimc10.GetBox()}}
	boxc10.TouchWrapArr(a)
}

func W2b_Arr2D(cur realm) {
	a := [1][1]*boxc10.Box{{victimc10.GetBox()}}
	boxc10.TouchArr2D(a)
}
`,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "r_launder.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if strings.Count(vpr, "assert (forall q") < 2 {
			t.Fatalf("expected quantified write checks for both [1]Wrap and [1][1]*Box:\n%s", vpr)
		}
		if !strings.Contains(vpr, ".boxc10_Wrap_v_B != null ==> rlm(") {
			t.Fatalf("expected rlm check through Wrap struct element:\n%s", vpr)
		}
		if !strings.Contains(vpr, "][q") || !strings.Contains(vpr, "!= null ==> rlm(") {
			t.Fatalf("expected rlm check through 2D pointer array:\n%s", vpr)
		}
	})

	t.Run("C11_launder_method_shadow_iife_clear", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"p_shadow.gno": `// PKGPATH: gno.land/p/test/shadowc11
package shadowc11

type Box struct{ Val int }

type Dummy struct{}
func (Dummy) Set(b *Box) {}

type Real struct{}
func (Real) Set(b *Box) { b.Val = 1 }

func LaunderShadow(b *Box) {
	var r Real
	r.Set(b)
}

func LaunderIIFE(b *Box) {
	func(y *Box) { y.Val = 1 }(b)
}

func LaunderClear(m map[string]int) {
	clear(m)
}
`,
			"r_victim.gno": `// PKGPATH: gno.land/r/test/victimc11
package victimc11

import "gno.land/p/test/shadowc11"

var b = &shadowc11.Box{Val: 1}
var m = map[string]int{"a": 1}

func GetBox() *shadowc11.Box { return b }
func GetMap() map[string]int { return m }
`,
			"r_attack.gno": `// PKGPATH: gno.land/r/test/attackc11
package attackc11

import (
	"gno.land/p/test/shadowc11"
	"gno.land/r/test/victimc11"
)

func AttackShadow(cur realm) {
	b := victimc11.GetBox()
	shadowc11.LaunderShadow(b)
}

func AttackIIFE(cur realm) {
	b := victimc11.GetBox()
	shadowc11.LaunderIIFE(b)
}

func AttackClear(cur realm) {
	m := victimc11.GetMap()
	shadowc11.LaunderClear(m)
}
`,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "r_attack.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if strings.Count(vpr, "assert rlm(b) == 1") < 2 {
			t.Fatalf("expected rlm(b) == 1 write checks in AttackShadow and AttackIIFE:\n%s", vpr)
		}
		if !strings.Contains(vpr, "assert rlm(m) == 1") {
			t.Fatalf("expected rlm(m) == 1 write check in AttackClear:\n%s", vpr)
		}
	})

	t.Run("C12_frozen_valrecv_cross_p_callrecv_clear", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"p_helper.gno": `// PKGPATH: gno.land/p/test/helperc12
package helperc12

type Box struct{ Val int }

func Mutate(b *Box, n int) {
	b.Val = n
}
`,
			"p_lib.gno": `// PKGPATH: gno.land/p/test/libc12
package libc12

import "gno.land/p/test/helperc12"

type Holder struct{ B *helperc12.Box }

func (h Holder) SetVal(n int) {
	h.B.Val = n
}

var (
	GlobalBox    = &helperc12.Box{Val: 1}
	GlobalHolder = Holder{B: GlobalBox}
	GlobalMap    = map[string]int{"k": 1}
)

func GetGlobalBox() *helperc12.Box { return GlobalBox }

func (b *LocalBox) Set(n int) { b.V = n }
type LocalBox struct{ V int }
var GlobalLocal = &LocalBox{V: 1}
func GetGlobalLocal() *LocalBox { return GlobalLocal }

func IndirectTouch(n int) {
	helperc12.Mutate(GlobalBox, n)
}

func ClearGlobalMap() {
	clear(GlobalMap)
}
`,
			"r_caller.gno": `// PKGPATH: gno.land/r/test/callerc12
package callerc12

import "gno.land/p/test/libc12"

func F2_ValRecv(cur realm) {
	libc12.GlobalHolder.SetVal(42)
}

func F3_CrossP(cur realm) {
	libc12.IndirectTouch(42)
}

func F4_CallRecv(cur realm) {
	libc12.GetGlobalLocal().Set(42)
}

func F4_LocalFromGetter(cur realm) {
	x := libc12.GetGlobalLocal()
	x.Set(42)
}

func F5_Clear(cur realm) {
	libc12.ClearGlobalMap()
}
`,
		})
		_, tr, err := translatePackage([]string{filepath.Join(dir, "r_caller.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if len(tr.refusals()) < 5 {
			t.Fatalf("expected all 5 frozen-p writes (F2, F3, F4x2, F5) to be refused, got %d:\n%s", len(tr.refusals()), refs)
		}
	})

	t.Run("C13_foreign_write_variadic_defer_meth_expr", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"r_fwr.gno": `// PKGPATH: gno.land/r/test/fwrc13
package fwrc13

type Box struct{ N int }

func Write(cur realm, b *Box) { b.N = 1 }
func WriteVar(cur realm, bs ...*Box) {
	if len(bs) > 0 {
		bs[0].N = 1
	}
}
func (b *Box) Set(cur realm) { b.N = 1 }
`,
			"r_fwv.gno": `// PKGPATH: gno.land/r/test/fwvc13
package fwvc13

import "gno.land/r/test/fwrc13"

var g fwrc13.Box

func BypassDefer(cur realm) int {
	defer fwrc13.Write(cross(cur), &g)
	return 1
}

func BypassVariadic(cur realm) int {
	fwrc13.WriteVar(cross(cur), &g)
	return 1
}

func BypassMethodExpr(cur realm) int {
	(*fwrc13.Box).Set(&g, cross(cur))
	return 1
}
`,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "r_fwv.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if strings.Count(vpr, "assert rlm(") < 3 || strings.Count(vpr, "== 2 // inferred: owned(") < 3 {
			t.Fatalf("expected 3 foreign write checks (rlm(...) == 2) across BypassDefer, BypassVariadic, BypassMethodExpr:\n%s", vpr)
		}
	})
}
