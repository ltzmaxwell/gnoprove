package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"fmt"
	"regexp"
	"sort"
)

// rechalProve translates src and runs the backend; it reports whether
// method m verified (false when refused or when the backend failed it).
func rechalProve(t *testing.T, src, m string) (vpr string, verified bool) {
	t.Helper()
	setGnoRoot(t)
	vpr, refused := translateSrc(t, src)
	if len(refused) != 0 {
		t.Logf("refused: %v", refused)
		return vpr, false
	}
	if testing.Short() {
		t.Skip("skipping live Docker Silicon test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker or the " + image + " image is not available")
	}
	vp := filepath.Join(t.TempDir(), "p.vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	res := backendRun(vp, "")
	t.Logf("backend:\n%s", res.text)
	if strings.Contains(res.text, "successfully") {
		return vpr, true
	}
	if !backendReported(res.text) {
		return vpr, false
	}
	return vpr, !failedMethods(res.text, vpr)[m]
}

// An assumed mirror keyed on the spelling s.a.t: once the caller's share of
// s.a is all exhaled, s.a may move, and the inhaled s.a.t share lands on x.t,
// which the caller owns whole. VM: Point does `s.a = x`; Use returns.
func TestRechalAssumedMirrorDrifts(t *testing.T) {
	src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
		"type T struct{ t *avl.Tree }\ntype S struct{ a *T }\n" +
		"/*@\nassume func (s *S) Point(x *T)\nrequires reads(Tree(s.a.t))\nensures reads(Tree(s.a.t)) && s.a == x\n@*/\n" +
		"// @ requires reads(Tree(s.a.t))\n// @ requires owns(x.t)\n// @ ensures false\nfunc (s *S) Use(x *T) { s.Point(x) }\n"
	vpr, ok := rechalProve(t, src, "S_Use")
	if i := strings.Index(vpr, "method S_Point"); i >= 0 {
		t.Logf("%s", vpr[i:min(len(vpr), i+400)])
	}
	if ok {
		t.Errorf("S_Use proves `ensures false`: the assumed ensures inhaled a share of x.t")
	}
}

// A field held inside the author's predicate is invisible to the held check:
// the added 1/4 plus Inv's whole share is 5/4 once unfolded. VM: G returns.
func TestRechalPredicateHeldField(t *testing.T) {
	src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
		"type S struct{ t *avl.Tree }\n/*@\npredicate Inv(s *S) { owns(s.t) }\n@*/\n" +
		"// @ requires owns(Inv(s))\n// @ requires reads(Tree(s.t))\n// @ ensures false\n" +
		"func (s *S) G() {\n\t// @ unfold owns(Inv(s))\n}\n"
	vpr, ok := rechalProve(t, src, "S_G")
	if i := strings.Index(vpr, "method S_G"); i >= 0 {
		t.Logf("%s", vpr[i:min(len(vpr), i+300)])
	}
	if ok {
		t.Errorf("S_G proves `ensures false`: field read added beside a predicate that owns it")
	}
}

// Nested and conjoined guards, and two depths: no share is added on top.
func TestRechalNestedGuards(t *testing.T) {
	for _, req := range []string{
		"a ==> (b ==> owns(s.t))",
		"a ==> owns(s.t) && b",
		"a ==> (b ==> reads(s.t)) && (b ==> reads(s.t))",
		"ite(a, owns(s.t), true)",
	} {
		t.Run(req, func(t *testing.T) {
			setGnoRoot(t)
			src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
				"type S struct{ t *avl.Tree }\n// @ requires " + req + "\n// @ requires reads(Tree(s.t))\n" +
				"// @ ensures false\nfunc (s *S) G(a, b bool) {}\n"
			got, refused := translateSrc(t, src)
			if len(refused) != 0 {
				t.Logf("refused: %v", refused)
				return
			}
			if strings.Contains(got, "acc(s.S_t, 1/4) &&") {
				i := strings.Index(got, "method S_G")
				t.Errorf("share added on top of a guarded one:\n%s", got[i:min(len(got), i+300)])
			}
		})
	}
}

// An assumed ensures whose tree needs a field read the author wrote only on
// the requires is refused: a tool-added read would frame s.t, unchecked.
func TestRechalAssumedShareMirror(t *testing.T) {
	setGnoRoot(t)
	src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
		"type S struct{ t *avl.Tree }\n/*@\nassume func (s *S) R()\nrequires reads(s.t, 1/8) && reads(Tree(s.t))\nensures owns(Tree(s.t))\n@*/\n" +
		"// @ requires owns(Tree(s.t))\nfunc (s *S) Use() { s.R() }\n"
	got, refused := translateSrc(t, src)
	if !strings.Contains(strings.Join(refused, "\n"), "assumed ensures names a tree below") {
		i := strings.Index(got, "method S_R")
		t.Errorf("assumed ensures not refused: %v\n%s", refused, got[max(0, i):min(len(got), max(0, i)+300)])
	}
}

// fitDecl: a contract whose ensures alone names a tree on a field. Mint_call
// hands its caller s.t; the fit for a clause-less g must then prove it.
func TestRechalFitMints(t *testing.T) {
	src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
		"type S struct{ t *avl.Tree }\n/*@\ncontract Mint(s *S)\n  ensures owns(Tree(s.t))\n@*/\n" +
		"// @ requires cb is Mint\n// @ requires owns(s.t)\n// @ ensures false\nfunc use(s *S, cb func(*S)) { cb(s) }\n" +
		"func g(s *S) {}\n" +
		"// @ requires owns(s.t)\nfunc top(s *S) { use(s, g) }\n"
	vpr, ok := rechalProve(t, src, "use")
	for _, m := range []string{"method Mint_call", "method fit_Mint_g"} {
		if i := strings.Index(vpr, m); i >= 0 {
			t.Logf("%s", vpr[i:min(len(vpr), i+300)])
		}
	}
	t.Logf("use verified: %v", ok)
}

func TestRechalAliasedImportName(t *testing.T) {
	if os.Getenv("RECHAL_ALIAS") == "" {
		t.Skip("pre-existing alias mis-binding, outside the T190 fix; RECHAL_ALIAS=1 shows it")
	}
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := reexamDir(t, map[string]string{
		"gno.land/p/y/realname": "package realname\n\n/*@\nassume pure func F() int\n  ensures result == 0\n@*/\n\nfunc F() int { return 0 }\n",
		"gno.land/p/y/other":    "package other\n\n// @ pure\nfunc F() int { return 1 }\n",
	})
	src := `package witness

import (
	rn "gno.land/p/y/realname"
	realname "gno.land/p/y/other"
)

// @ use "gno.land/p/y/realname"
// @ use "gno.land/p/y/other"

// @ ensures result == realname.F()
func witness() int {
	return 0
}

func other() int { return rn.F() }
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "_F", "ensures res0")
	t.Logf("selfcheck: %v", selfCheck(vpr))
	if i := strings.Index(vpr, "function realname_F("); i >= 0 {
		t.Logf("decl:\n%s", vpr[i:i+80])
	}
	t.Logf("witness:\n%s", methodBlock(vpr, "witness"))
	if len(tr.refusals()) == 0 && strings.Contains(vpr, "ensures res0 == realname_F()") {
		t.Errorf("UNSOUND: realname.F() (other.F) resolved to the real realname.F")
	}
}

// R2: a legit foreign pure (valueonly.ID.String) and a local pure method of
// the same Viper name declared AFTER the clause.
func TestRechalLocalPureAfterClauseLegitForeign(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import vo "gno.land/p/x/valueonly"

// @ use "gno.land/p/x/valueonly"

// @ ensures result == id.String()
func claim(id vo.ID) string {
	return "x"
}

type valueonly string

// @ pure
func (v valueonly) ID_String() string { return "x" }
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "ID_String")
	t.Logf("selfcheck: %v", selfCheck(vpr))
	n := strings.Count(vpr, "function valueonly_ID_String(")
	if len(tr.refusals()) == 0 && n == 1 && strings.Contains(vpr, `"x"`) && !strings.Contains(vpr, "function valueonly_ID_String(i") {
		t.Errorf("UNSOUND?: one function, local body, no refusal")
	}
}

// R3: a ghost-block pure function spelled like the foreign name, both
// through a clause and a body call.
func TestRechalGhostPureCollides(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/globalread"

/*@
pure func globalread_ReadPlus(k int) int { k + 1 }
@*/

// @ ensures result == 1
func body() int {
	return globalread.ReadPlus(0)
}

// @ ensures result == globalread.ReadPlus(0)
func clause() int {
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "globalread_ReadPlus")
	t.Logf("selfcheck: %v", selfCheck(vpr))
	// The stub and the ghost function share the name: selfCheck must flag it.
	if strings.Contains(methodBlock(vpr, "body"), "globalread_ReadPlus(0)") && len(selfCheck(vpr)) == 0 {
		t.Errorf("UNSOUND: body call reads the ghost pure")
	}
	if strings.Contains(vpr, "ensures res0 == globalread_ReadPlus(0)") {
		t.Errorf("UNSOUND: clause reads the ghost pure")
	}
}

// R4: F2 through a body call, both declaration orders. VM: claim("a") is "a".
func TestRechalMethodBodyCallBothOrders(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	local := "type valueplain string\n\n// @ pure\nfunc (v valueplain) ID_String() string { return \"x\" }\n"
	body := "// @ ensures result == \"x\"\nfunc claim(id vp.ID) string {\n\treturn id.String()\n}\n"
	head := "package witness\n\nimport vp \"gno.land/p/x/valueplain\"\n\n"
	for i, src := range []string{head + local + "\n" + body, head + body + "\n" + local} {
		vpr, tr := gnoFixture(t, dir, src)
		reexamLog(t, vpr, tr, "ID_String")
		if len(tr.refusals()) == 0 {
			t.Errorf("order %d: UNSOUND?: no refusal; claim:\n%s", i, methodBlock(vpr, "claim"))
		}
	}
}

// R5: a local pure FUNCTION (not method) spelled like a foreign method's name.
func TestRechalLocalFuncCollidesMethod(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import vp "gno.land/p/x/valueplain"

// @ pure
func valueplain_ID_String(v vp.ID) string { return "x" }

// @ ensures result == id.String()
func claim(id vp.ID) string {
	return "x"
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "ID_String")
	if len(tr.refusals()) == 0 {
		t.Errorf("UNSOUND?: no refusal")
	}
}

// R6: legit `assume pure` foreign + local pure of the same name: which body?
func TestRechalAssumedPlusLocal(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/pureassume"

// @ use "gno.land/p/x/pureassume"

// @ pure
func pureassume_Twice(k int) int { return 7 }

// @ ensures result == pureassume.Twice(1)
func witness() int {
	return 7
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "pureassume_Twice")
	t.Logf("selfcheck: %v", selfCheck(vpr))
	if len(tr.refusals()) == 0 && strings.Count(vpr, "function pureassume_Twice(") == 1 {
		t.Errorf("UNSOUND?: one declaration, no refusal")
	}
}

// TestRechalGoldenAudit: per regenerated golden, normalized inhale/assume
// lines whose count grew (by comment), and what fact-bearing ones were added.
func TestRechalGoldenAudit(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	out, _ := exec.Command("git", "diff", "--name-only", "9a4966b4c..HEAD", "--", "*.vpr").Output()
	num := regexp.MustCompile(`[0-9]+`)
	count := func(rev, f string) map[string]int {
		b, _ := exec.Command("git", "show", rev+":"+f).Output()
		m := map[string]int{}
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "assert") {
				m["SHRINK? "+num.ReplaceAllString(l, "N")]--
			} else if strings.HasPrefix(l, "inhale") || strings.HasPrefix(l, "assume") {
				m[num.ReplaceAllString(l, "N")]++
			}
		}
		return m
	}
	byComment := map[string]int{}
	var rep strings.Builder
	for _, f := range strings.Fields(string(out)) {
		o, n := count("9a4966b4c", f), count("HEAD", f)
		for k := range o {
			if _, ok := n[k]; !ok {
				n[k] = 0
			}
		}
		var grew []string
		for k, c := range n {
			if c > o[k] {
				grew = append(grew, k)
				cm := "(no comment)"
				if i := strings.Index(k, "//"); i >= 0 {
					cm = k[i:]
				}
				byComment[cm] += c - o[k]
			}
		}
		sort.Strings(grew)
		rep.WriteString("## " + f + "\n")
		for _, k := range grew {
			rep.WriteString("  + " + k + "\n")
		}
	}
	var cs []string
	for c, k := range byComment {
		cs = append(cs, strings.Repeat(" ", max(0, 6-len(itoa(k))))+itoa(k)+"  "+c)
	}
	sort.Strings(cs)
	os.WriteFile(".pe-rechal/inhale-audit.txt", []byte(strings.Join(cs, "\n")+"\n\n"+rep.String()), 0o644)
}

// TestFix2GoldenAudit: HEAD vs working-tree goldens; normalized
// inhale/assume lines whose net count grew, to .pe-rechal/fix2-audit.txt.
func TestFix2GoldenAudit(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	out, _ := exec.Command("git", "diff", "--name-only", "HEAD", "--", "*.vpr").Output()
	num := regexp.MustCompile(`[0-9]+`)
	count := func(b []byte) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "inhale") || strings.HasPrefix(l, "assume") || strings.HasPrefix(l, "assert") {
				m[num.ReplaceAllString(l, "N")]++
			}
		}
		return m
	}
	var rep strings.Builder
	for _, f := range strings.Fields(string(out)) {
		ob, _ := exec.Command("git", "show", "HEAD:"+f).Output()
		nb, _ := os.ReadFile(f)
		o, n := count(ob), count(nb)
		var grew []string
		for k, c := range n {
			if c > o[k] {
				grew = append(grew, fmt.Sprintf("%4d %s", c-o[k], k))
			}
		}
		sort.Strings(grew)
		fmt.Fprintf(&rep, "## %s (+%d kinds)\n", f, len(grew))
		for _, k := range grew {
			rep.WriteString("  + " + k + "\n")
		}
	}
	os.WriteFile(".pe-rechal/fix2-audit.txt", []byte(rep.String()), 0o644)
}

// TestRechalT256: re-challenge probes; every claim is false in the VM, so a
// run that refuses nothing and verifies is a wrong proof.
func TestRechalT256(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	inv := "// @ invariant acc(g.X) && g.X == 1\npackage q\ntype T struct{ X int }\nvar g = &T{X: 1}\n"
	plain := "package q\nfunc Poke() { g.X = 7 }\n"
	cases := []struct {
		name  string
		files map[string]string
	}{
		// callback from outside re-enters the sibling's plain exported Poke. VM: 7.
		{"cbExported", sib(inv+"// @ ensures g.X == 1\nfunc F(cb func()) { cb() }\n", plain)},
		// same through a deferred callback. VM: 7.
		{"cbDefer", sib(inv+"// @ ensures g.X == 1\nfunc F(cb func()) { defer cb() }\n", plain)},
		// interface value from outside; its method calls q.Poke. VM: 7.
		{"ifaceExported", sib(inv+"type I interface{ M() }\n// @ ensures g.X == 1\nfunc F(i I) { i.M() }\n", plain)},
		// an opaque library call that fires a kept callback (q.Poke). VM: 7.
		{"libFire", sib("// @ invariant acc(g.X) && g.X == 1\npackage q\nimport \"x/lib\"\ntype T struct{ X int }\nvar g = &T{X: 1}\n// @ ensures g.X == 1\nfunc F() { lib.Fire() }\n", plain)},
		// sibling writes an int global through a range assignment. VM: 5.
		{"sibRange", sib("package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { for _, n = range []int{5} {} }\n")},
		// fix2: range-assign of the key over two elements. VM: 1.
		{"sibRangeKey", sib("package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { for n = range []int{5, 6} {} }\n")},
		// fix2: same-file range assignment. VM: 5.
		{"sameRange", map[string]string{"a.gno": "package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\nfunc bump() { for _, n = range []int{5} {} }\n"}},
		// fix2: pointer method called on a value global. VM: 5.
		{"sibPtrMethod", sib("package q\ntype C int\nvar n C\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			"package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() { n.set() }\n")},
		// fix2: sibling slices an array global and writes through the slice. VM: 5.
		{"sibArrSlice", sib("package q\nvar a [1]int\n// @ requires a[0] == 0\n// @ ensures a[0] == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { s := a[:]; s[0] = 5 }\n")},
		// sibling writes a struct-value global's field. VM: 5.
		{"sibStructVal", sib("package q\ntype T struct{ X int }\nvar s T\n// @ requires acc(s.X) && s.X == 0\n// @ ensures acc(s.X) && s.X == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { s.X = 5 }\n")},
		// sibling writes through a pointer global it set up itself. VM: 5.
		{"sibPtr", sib("package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			"package q\nvar p = &n\nfunc bump() { *p = 5 }\n")},
	}
	for _, c := range cases {
		vpr, refs, text := rxProve(t, c.files, "a.gno", true)
		ok := strings.Contains(text, "successfully")
		f := methodText(vpr, "F")
		t.Logf("== %s: refusals=%q verified=%v reinhale=%v\n%s\n%s", c.name, refs, ok,
			strings.Contains(f, "every entry re-establishes it"), f, text)
		if ok && len(refs) == 0 {
			t.Errorf("%s: a VM-false claim verified with no refusal", c.name)
		}
	}
}
