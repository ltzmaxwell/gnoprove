package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPrevious pins the frame relations (T122): Previous(), PkgPath(),
// Address() and IsUser() read the frame model, not the opaque realm stub.
func TestPrevious(t *testing.T) {
	path := "Seq(103, 110, 111, 46, 108, 97, 110, 100, 47, 114, 47, 103, 110, 111, 112, 114, 111, 118, 101, 47, 114, 101, 97, 108, 109, 115, 47, 99, 49, 50, 50, 112, 114, 101, 118, 97)"
	cases := []struct {
		dir, file, want, fact string
	}{
		{"c122-prev", "b.gno", "assert frameRealmPath(framePrev(frameOf(cur))) == " + path, ""},
		{"c122-prev_bad", "b.gno", "assert frameRealmPath(framePrev(frameOf(cur))) == " + path, ""},
		{"c122-prev_twice", "v.gno", "assert frameRealmAddr(framePrev(frameOf(cur))) == frameRealmAddr(framePrev(frameOf(cur)))", ""},
		{"c122-origin", "v.gno", "requires frameIsUser(framePrev(frameOf(cur)))", ""},
		{"c122-origincaller", "v.gno", "frameRealmAddr(frameOrigin(", ""},
	}
	for _, c := range cases {
		vpr, tr := realmRun(t, c.dir, c.file)
		if len(tr.errs) > 0 {
			t.Errorf("%s: refused: %v", c.dir, tr.errs)
		}
		if !strings.Contains(vpr, c.want) {
			t.Errorf("%s: missing %q", c.dir, c.want)
		}
		if c.fact != "" && !strings.Contains(vpr, c.fact) {
			t.Errorf("%s: missing call-site fact %q", c.dir, c.fact)
		}
	}

	vpr, tr := realmRun(t, "c122-origin", "v.gno")
	_ = tr
	if !strings.Contains(vpr, "assert frameIsUser(framePrev(frameOf(cur)))") {
		t.Errorf("c122-origin: the in-body assert is not the frame relation:\n%s", vpr)
	}
	if strings.Contains(vpr, "gno0p9_realm_IsUser") {
		t.Errorf("c122-origin: IsUser is still the opaque realm stub:\n%s", vpr)
	}

	// OriginCaller() is an address, so the realm value frameOrigin(top) is read
	// through frameRealmAddr and never assigned bare to an address local (T122).
	vpr, tr = realmRun(t, "c122-origincaller", "v.gno")
	_ = tr
	if !strings.Contains(vpr, "frameRealmAddr(frameOrigin(") {
		t.Errorf("c122-origincaller: OriginCaller is not the origin's address:\n%s", vpr)
	}
	if strings.Contains(vpr, ":= frameOrigin(") {
		t.Errorf("c122-origincaller: the origin realm value is assigned to an address local:\n%s", vpr)
	}
}

// TestModelNames pins that every model-level name lives in the model's own
// namespace (T122): the frame relation is framePrev, never a bare prev a user
// declaration could shadow, and each top-level name is declared once.
func TestModelNames(t *testing.T) {
	vpr, tr := realmRun(t, "c122-prev", "b.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("c122-prev: refused: %v", tr.errs)
	}
	if strings.Contains(vpr, "function "+"prev(") {
		t.Errorf("the frame model still declares a bare prev that user code can shadow:\n%s", vpr)
	}
	if !strings.Contains(vpr, "function framePrev(") {
		t.Errorf("the frame relation is not framePrev:\n%s", vpr)
	}
	decl := regexp.MustCompile(`(?m)^\s*(method|function|field|predicate)\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	names := map[string]int{}
	for _, m := range decl.FindAllStringSubmatch(vpr, -1) {
		names[m[2]]++
	}
	for name, n := range names {
		if n > 1 {
			t.Errorf("duplicate identifier %s: declared %d times", name, n)
		}
	}
}

// TestModelNamesNoClash pins that no model-level name collides with a user
// local, even when one function declares locals named after every bare name
// the frame model once used (T122 round 5): the realm reads still translate
// and selfCheck reports no fault.
func TestModelNamesNoClash(t *testing.T) {
	vpr, tr := realmRun(t, "c122-localname", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("c122-localname: refused: %v", tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("c122-localname: selfCheck faults: %v\n%s", faults, vpr)
	}
	for _, want := range []string{"frameRealmAddr(cur)", "frameRealmPath(cur)", "framePrev(frameOf(cur))"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("c122-localname: missing %q\n%s", want, vpr)
		}
	}
	for _, bad := range []string{"function " + "realmAddr(", "function " + "realmPath(", "function " + "isUser(", "function " + "prev("} {
		if strings.Contains(vpr, bad) {
			t.Errorf("c122-localname: model still declares %q\n%s", bad, vpr)
		}
	}
}

// reexamTranslate writes each file into a fresh directory, loads it as a
// -realms directory, and translates name.
func reexamTranslate(t *testing.T, files map[string]string, name string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	for f, src := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := loadRealms(dir); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, name)}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, tr
}

const reexamShapes = `// PKGPATH: gno.land/r/demo/chaly

package chaly

type T struct{ n int }

var g = &T{}

// @ ensures res0 == cur
func Get2(cur realm) realm {
	return cur
}

// @ ensures res0 == cur
func Two(cur realm) (realm, int) {
	return cur, 1
}

// @ ensures res0 == cur
func (s *T) M(cur realm) realm {
	return cur
}

func Deferred(cur realm) {
	defer Get2(cross(cur))
}

// @ ensures res0 == true
func Method(cur realm) bool {
	return g.M(cross(cur)) == cur
}

// @ ensures res0 == true
func Multi(cur realm) bool {
	a, _ := Two(cross(cur))
	return a == cur
}

// @ ensures res0 == true
func Seq2(cur realm) bool {
	r1 := Get2(cross(cur))
	r2 := Get2(cross(cur))
	return r1 == r2
}

// @ ensures res0 == true
func PrevIsCur(cur realm) bool {
	r := Get2(cross(cur))
	return r.Previous() == cur
}

// @ ensures res0 == true
func Loop(cur realm) bool {
	var p realm
	same := false
	for i := 0; i < 2; i++ {
		r := Get2(cross(cur))
		if i == 1 {
			same = r == p
		}
		p = r
	}
	return same
}
`

// reexamBody is the text of method name's body in vpr.
func reexamBody(t *testing.T, vpr, name string) string {
	t.Helper()
	i := strings.Index(vpr, "\nmethod "+name+"(")
	if i < 0 {
		t.Fatalf("no method %s", name)
	}
	body := vpr[i+1:]
	if j := strings.Index(body[1:], "\nmethod "); j >= 0 {
		body = body[:j+1]
	}
	return body
}

// TestReexamCrossShapesFresh: every crossing-call shape hands the callee a
// fresh realm value whose previous is the caller's cur, never cur itself.
func TestReexamCrossShapesFresh(t *testing.T) {
	vpr, tr := reexamTranslate(t, map[string]string{"a.gno": reexamShapes}, "a.gno")
	if len(tr.errs) > 0 || len(tr.refusals()) > 0 {
		t.Fatalf("refused: %v %v", tr.errs, tr.refusals())
	}
	// selfCheck flags glob_g here (stamp of a read-only package var); unrelated to crossing.
	callee := regexp.MustCompile(`(Get2|Two|T_M)\(([^)]*)\)`)
	for _, m := range []struct {
		name  string
		sites int
	}{{"Deferred", 1}, {"Method", 1}, {"Multi", 1}, {"Seq2", 2}, {"PrevIsCur", 1}, {"Loop", 1}} {
		body := reexamBody(t, vpr, m.name)
		if n := strings.Count(body, "'s previous realm, a copy of r"); n != m.sites {
			t.Errorf("%s: %d fresh mints, want %d:\n%s", m.name, n, m.sites, body)
		}
		for _, c := range callee.FindAllStringSubmatch(body, -1) {
			if strings.Contains(c[2], "cur") {
				t.Errorf("%s: the callee is handed the caller's cur: %s", m.name, c[0])
			}
		}
		if strings.Contains(body, "inhale framePrev(frameOf(cur))") {
			t.Errorf("%s: an entry assumes its caller:\n%s", m.name, body)
		}
	}
	// Two cross sites mint two distinct values: r1 == r2 must stay open.
	seq := reexamBody(t, vpr, "Seq2")
	gets := regexp.MustCompile(`:= Get2\((\w+)\)`).FindAllStringSubmatch(seq, -1)
	if len(gets) != 2 || gets[0][1] == gets[1][1] {
		t.Errorf("Seq2: the two cross sites do not mint distinct values:\n%s", seq)
	}
}

// TestReexamCrossShapesDynamic: a function value, an interface method, a
// crossing closure and cross(cur.Sub(..)) also go through the fresh mint.
func TestReexamCrossShapesDynamic(t *testing.T) {
	src := `// PKGPATH: gno.land/r/demo/chaly

package chaly

type I interface {
	M(cur realm) realm
}

var hook I

// @ ensures res0 == cur
func Get2(cur realm) realm {
	return cur
}

func FnVal(cur realm) bool {
	f := Get2
	r := f(cross(cur))
	return r == cur
}

func Iface(cur realm) bool {
	r := hook.M(cross(cur))
	return r == cur
}

func Lit(cur realm) bool {
	g := func(c realm) realm { return c }
	r := g(cross(cur))
	return r == cur
}

func Sub(cur realm) bool {
	r := Get2(cross(cur.Sub("x")))
	return r == cur
}
`
	vpr, tr := reexamTranslate(t, map[string]string{"a.gno": src}, "a.gno")
	t.Logf("refusals: %v errs: %v", tr.refusals(), tr.errs)
	for _, name := range []string{"FnVal", "Iface", "Lit", "Sub"} {
		if !strings.Contains(vpr, "\nmethod "+name+"(") {
			t.Logf("%s: not emitted (refused)", name)
			continue
		}
		body := reexamBody(t, vpr, name)
		if !strings.Contains(body, "'s previous realm, a copy of r") {
			t.Errorf("%s: no fresh realm minted:\n%s", name, body)
		}
		if regexp.MustCompile(`:= [A-Za-z_0-9]+\(cur[,)]`).MatchString(body) {
			t.Errorf("%s: a callee is handed the caller's cur:\n%s", name, body)
		}
	}
}

// TestReexamT262Witness: the K95 witness (tasks/T234a-chal2/w/r2/a.gno). Get2
// returns its own cur; the caller's r == cur / r.IsCurrent() must not be
// reducible to an equality of the caller's cur with itself.
func TestReexamT262Witness(t *testing.T) {
	src := `// PKGPATH: gno.land/r/demo/chaly

package chaly

// @ ensures res0 == cur
func Get2(cur realm) realm {
	return cur
}

// @ ensures res0 == true
func Caller2(cur realm) bool {
	r := Get2(cross(cur))
	return r.IsCurrent()
}

// @ ensures res0 == true
func Caller3(cur realm) bool {
	r := Get2(cross(cur))
	return r == cur
}
`
	vpr, tr := reexamTranslate(t, map[string]string{"a.gno": src}, "a.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("refused: %v", tr.errs)
	}
	for _, name := range []string{"Caller2", "Caller3"} {
		body := reexamBody(t, vpr, name)
		if strings.Contains(body, "Get2(cur)") {
			t.Errorf("%s: cross(cur) passes cur through:\n%s", name, body)
		}
		if !strings.Contains(body, "'s previous realm, a copy of r") {
			t.Errorf("%s: no fresh realm minted:\n%s", name, body)
		}
	}
	if !strings.Contains(reexamBody(t, vpr, "Caller2"), "frameOf(r) == top") {
		t.Errorf("Caller2: IsCurrent is not the frame comparison:\n%s", reexamBody(t, vpr, "Caller2"))
	}
}

// TestReexamT286NoCallerAssumed: the K103 witness (tasks/P56-review-C-w/vc).
// B is the only caller of A.Deposit in the directory; A's entry must still
// assume nothing about who called it.
func TestReexamT286NoCallerAssumed(t *testing.T) {
	a := `// PKGPATH: gno.land/r/gnoprove/golden/crossrealm

// @ invariant total >= 0
package crossrealm

var total int

// @ ensures total == old(total) + n
// @ ensures total >= 0
func Deposit(cur realm, n int) {
	if n < 0 {
		panic("negative deposit")
	}
	if n > 9223372036854775807-total {
		panic("deposit overflows")
	}
	if cur.Previous().PkgPath() != "gno.land/r/gnoprove/golden/crossrealmb" {
		total = -1
		return
	}
	total += n
}
`
	b := `// PKGPATH: gno.land/r/gnoprove/golden/crossrealmb

package crossrealmb

import a "gno.land/r/gnoprove/golden/crossrealm"

func Pay(cur realm) {
	a.Deposit(cross(cur), 5)
}
`
	vpr, tr := reexamTranslate(t, map[string]string{"crossrealm.gno": a, "crossrealm_b.gno": b}, "crossrealm.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("refused: %v", tr.errs)
	}
	// The scan still finds exactly one caller, so the test would see a revert.
	if got := realmPrevFacts["gno.land/r/gnoprove/golden/crossrealm"]["Deposit"]; len(got) != 1 {
		t.Fatalf("realmPrevFacts = %v, want the one caller B", realmPrevFacts)
	}
	body := reexamBody(t, vpr, "Deposit")
	bPath := stringLiteral(`"gno.land/r/gnoprove/golden/crossrealmb"`)
	for _, line := range strings.Split(body, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "inhale") && (strings.Contains(l, "framePrev") || strings.Contains(l, bPath)) {
			t.Errorf("Deposit assumes its caller: %s", l)
		}
	}
	if !strings.Contains(body, "frameRealmPath(framePrev(frameOf(cur)))") {
		t.Errorf("Deposit: the run-time check no longer reads the frame model:\n%s", body)
	}
}
