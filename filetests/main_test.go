package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestExpected(t *testing.T) {
	for _, c := range []struct{ src, kind string }{
		{"package main\n\n// Error:\n// cannot directly modify readonly tainted object (use a method): x.f\n", "own:write"},
		{"package main\n\n// Error:\n// gno.land/r/x/a.gno:3:1: cannot cur-call to external realm function a.F from b\n", "own:cross"},
		{"package main\n\n// Error:\n// cannot allocate gno.land/r/a.T in realm gno.land/r/b\n", "own:construct"},
		{"package main\n\n// Output:\n// recovered: illegal conversion of readonly or externally stored value\n", "own:conversion:recovered"},
		{"package main\n\n// Error:\n// index out of range\n", "err"},
		{"package main\n\n// Output:\n// 1\n\n// Realm:\n// finalizerealm[\"gno.land/r/x\"]\n", "ok"},
	} {
		if k, _ := expected(c.src); k != c.kind {
			t.Errorf("expected(%q) = %s, want %s", c.src, k, c.kind)
		}
	}
}

// TestT114FixturesAreExtracted: the T114 fixtures are the gno filetests,
// laid out as writeMain lays one out.
func TestT114FixturesAreExtracted(t *testing.T) {
	// The Gno checkout is the module go.work replaces; GNOROOT overrides it.
	gno := os.Getenv("GNOROOT")
	if gno == "" {
		gno = filepath.Join("..", "..", "gno")
	}
	if _, err := os.Stat(gno); err != nil {
		t.Skip("no gno checkout")
	}
	for dir, name := range map[string]string{
		"t114-crossrealm0":                "zrealm_crossrealm0.gno",
		"t114-crossrealm1":                "zrealm_crossrealm1.gno",
		"t114-crossrealm6":                "zrealm_crossrealm6.gno",
		"t114-crossrealm9":                "zrealm_crossrealm9.gno",
		"t114-crossrealm22":               "zrealm_crossrealm22.gno",
		"t114-zrealm17":                   "zrealm17.gno",
		"t114-launder-o-pstamp-closure":   "zrealm_launder_o_pstamp_closure.gno",
		"t114-launder-rdata-conv-val-pun": "zrealm_launder_rdata_conv_val_pun.gno",
		"t114-method-expr-defer":          "zrealm_method_expr_defer.gno",
	} {
		src, err := os.ReadFile(filepath.Join(gno, "gnovm/tests/files", name))
		if err != nil {
			t.Error(err)
			continue
		}
		if !regexp.MustCompile(`(?m)^// PKGPATH:`).Match(src) {
			src = append([]byte("// PKGPATH: main\n"), src...)
		}
		got, err := os.ReadFile(filepath.Join("..", "testdata/realms", dir, name))
		if err != nil {
			t.Error(err)
			continue
		}
		if string(got) != string(src) {
			t.Errorf("%s differs from gno's %s", dir, name)
		}
	}
}

func TestExpectedByRealm(t *testing.T) {
	rs := []txtarRealm{
		{"gno.land/r/test/owned", "/w/realms/gno_land_r_test_owned__owned.gno"},
		{"gno.land/r/test/caller", "/w/realms/gno_land_r_test_caller__caller.gno"},
		{"gno.land/r/run/main", "/w/realms/run_main__main.gno"},
	}
	got := expectedByRealm(rs, "cannot allocate gno.land/r/test/owned.Resource in realm gno.land/r/test/caller | cannot directly modify readonly tainted object")
	if len(got["gno.land/r/test/caller"]) != 1 || got["gno.land/r/test/caller"][0].kind != "construct" {
		t.Errorf("caller: %v", got["gno.land/r/test/caller"])
	}
	if len(got["gno.land/r/run/main"]) != 1 || got["gno.land/r/run/main"][0].kind != "write" {
		t.Errorf("run script: %v", got["gno.land/r/run/main"])
	}
	if len(got["gno.land/r/test/owned"]) != 0 {
		t.Errorf("owned: %v", got["gno.land/r/test/owned"])
	}
}

func TestRealmSplit(t *testing.T) {
	out := "== realm gno.land/r/a (/w/a.gno)\na.gno -> /w/a.vpr (3 lines)\n== realm gno.land/r/b (/w/b.gno)\nb.gno -> /w/b.vpr (4 lines)\n"
	secs := realmSections(out)
	if len(secs) != 2 || !strings.Contains(secs["/w/b.gno"], "4 lines") || strings.Contains(secs["/w/a.gno"], "b.gno") {
		t.Errorf("sections: %v", secs)
	}
	errs := "/w/a.gno:3: unsupported: x\n/w/b.gno:4: unsupported: y\n"
	if got := errsFor(errs, "/w/a.gno"); got != "/w/a.gno:3: unsupported: x\n" {
		t.Errorf("errsFor: %q", got)
	}
}

func TestBlameAdjust(t *testing.T) {
	v := verdict{class: "FAILED-WRITE", msg: "x.gno: in f: [0] Assert might fail"}
	if s, _ := blameAdjust("own:write", "x.gno:9: cannot directly modify", v, "AGREE", ""); s != "DISAGREE" {
		t.Errorf("no line in the write check: %s", s)
	}
	v.msg = "x.gno:9: in f: [0] Assert might fail"
	if s, _ := blameAdjust("own:write", "x.gno:9: cannot directly modify", v, "DISAGREE", "x"); s != "AGREE" {
		t.Errorf("same line: %s", s)
	}
	if s, _ := blameAdjust("own:write", "x.gno:9: cannot directly modify", v, "DISAGREE", "x"); s != "AGREE" {
		t.Errorf("same line: %s", s)
	}
	v.msg = "x.gno:10: in f: [0] Assert might fail"
	if s, _ := blameAdjust("own:write", "x.gno:9: cannot directly modify", v, "AGREE", ""); s != "DISAGREE" {
		t.Errorf("other line: %s", s)
	}
	if s, _ := blameAdjust("ok", "x.gno:9: cannot directly modify", v, "AGREE", ""); s != "AGREE" {
		t.Errorf("not an ownership row: %s", s)
	}
}

// TestLoopholeScoring: a FAILED-WRITE on a listed file is OTHER; the same
// verdict on an unlisted file stays the over-strict DISAGREE.
func TestLoopholeScoring(t *testing.T) {
	if err := loadLoopholes("loopholes.txt"); err != nil {
		t.Fatal(err)
	}
	v := verdict{class: "FAILED-WRITE"}
	if s, why := scoreNamed("gnovm/tests/files/zrealm_launder_e_pattack_via_method.gno", "ok", "", v); s != "OTHER" || !strings.Contains(why, "known-open VM loophole") {
		t.Errorf("listed: %s %s", s, why)
	}
	if s, _ := scoreNamed("gnovm/tests/files/zrealm_other.gno", "ok", "", v); s != "DISAGREE" {
		t.Errorf("unlisted: %s", s)
	}
}

func TestTxtarSetAdjust(t *testing.T) {
	rs := []scored{
		{entry: entry{Name: "t.txtar:gno.land/r/demo/alice", Kind: "own:write", Msg: "cannot directly modify readonly tainted object"}, v: verdict{class: "VERIFIES"}, score: "DISAGREE"},
		{entry: entry{Name: "t.txtar:gno.land/r/demo/main", Kind: "ok"}, v: verdict{class: "FAILED-WRITE", msg: "main.gno: in Exec: [0] Assert might fail"}, score: "DISAGREE"},
		{entry: entry{Name: "t.txtar:gno.land/p/demo/peter", Kind: "ok"}, v: verdict{class: "FAILED", msg: "peter.gno: in lit1: [0] Assignment might fail"}, score: "OTHER"},
	}
	got := txtarSetAdjust(rs)
	if got[0].score != "AGREE" || !strings.Contains(got[0].why, "authority") {
		t.Errorf("alice row = %s %q, want AGREE naming the authority", got[0].score, got[0].why)
	}
	if got[1].score != "AGREE" || !strings.Contains(got[1].why, "gno.land/r/demo/alice") {
		t.Errorf("main row = %s %q, want AGREE attributed to alice", got[1].score, got[1].why)
	}
	if got[2].score != "OTHER" {
		t.Errorf("peter row = %s, want OTHER", got[2].score)
	}
}

func TestDepAdjust(t *testing.T) {
	v := verdict{class: "VERIFIES"}
	for _, c := range []struct {
		kind, msg string
		deps      []depFail
		score     string
		why       string
	}{
		{"own:write", "cannot directly modify readonly tainted object: t.Field",
			[]depFail{{path: "gno.land/r/owned", class: "FAILED-WRITE"}}, "AGREE", ""},
		{"own:write", "cannot directly modify readonly tainted object: t.Field",
			[]depFail{{path: "gno.land/r/owned", class: "FAILED", first: "in F: [0] Assert might fail"}}, "OTHER",
			"the imported realm gno.land/r/owned fails first elsewhere: in F: [0] Assert might fail"},
		{"own:write", "x.gno:9: cannot directly modify",
			[]depFail{{path: "gno.land/r/owned", class: "FAILED-WRITE"}}, "DISAGREE", ""},
		{"ok", "cannot directly modify readonly tainted object: t.Field",
			[]depFail{{path: "gno.land/r/owned", class: "FAILED-WRITE"}}, "DISAGREE", ""},
		{"own:write", "cannot directly modify readonly tainted object: t.Field",
			[]depFail{{path: "gno.land/r/laundervictim", class: "REFUSED", refused: "left the realm"}}, "OTHER",
			"the imported realm gno.land/r/laundervictim is refused (left the realm)"},
		// zrealm_crossrealm25a: the imported realm fails first on an unrelated
		// banker rule, so the expected write is unreachable (OTHER, not a finding).
		{"own:write", "cannot directly modify readonly tainted object (use a method or crossing function): *(ptr<VPBlock(1,2)>)",
			[]depFail{{path: "gno.land/r/tests/vm/crossrealm_b", class: "FAILED",
				first:    "crossrealm.gno: in SendSome: [0] Assert might fail. Assertion frameOf(tmp) == cur might not hold. (check.vpr@430.11--430.86) (banker: rlm must be the current realm)",
				bankerFn: "SendSome"}}, "OTHER",
			"the imported realm gno.land/r/tests/vm/crossrealm_b fails first elsewhere: crossrealm.gno: in SendSome: [0] Assert might fail. Assertion frameOf(tmp) ="},
		// zrealm_banker_previous: the banker: failure is in the named function,
		// wherever it sits, so the row still agrees.
		{"own:banker", "banker can only be instantiated for the current realm",
			[]depFail{{path: "gno.land/r/tests/vm/crossrealm_b", class: "FAILED",
				first:    "crossrealm.gno: in IncrementObject: [8] Assert might fail. Assertion typeOf(globals().glob_Object) == 1 || globals().glob_Object == nilBox_int() might not hold. (check.vpr@636.11--636.86)",
				bankerFn: "TryBankerOnPrevious"}}, "AGREE",
			"the failing banker check is in an imported realm's code (in TryBankerOnPrevious)"},
	} {
		s, why := depAdjust(c.kind, c.msg, v, c.deps, "DISAGREE", "")
		if s != c.score || (c.why != "" && !strings.Contains(why, c.why)) {
			t.Errorf("depAdjust(%s, %q, %v) = %s, %q; want %s, %q", c.kind, c.msg, c.deps, s, why, c.score, c.why)
		}
	}
}

// TestReadVerdictBanker: a failed banker check is read by function and stays
// a FAILED (not a write check), so own:banker rows match it (T124).
func TestReadVerdictBanker(t *testing.T) {
	out := "== realm gno.land/r/x (v.gno)\n" +
		"v.gno: in TryBankerOnPrevious: [1] Assert might fail. Assertion frameOf(tmp) == cur might not hold. (v.vpr@10.3--10.20) (banker: rlm must be the current realm)\n"
	v := readVerdictText(out, "", true)
	if v.bankerFn != "TryBankerOnPrevious" {
		t.Errorf("bankerFn = %q, want TryBankerOnPrevious", v.bankerFn)
	}
	if v.class != "FAILED" {
		t.Errorf("class = %q, want FAILED (a banker panic is not a write check)", v.class)
	}
	if !strings.Contains(v.msg, "banker:") {
		t.Errorf("msg lacks the banker note: %q", v.msg)
	}
}

// TestReadVerdictMapBackFormat: mapBack diagnostics omit .vpr@ and print
// `<file>.gno:<line>: in <Method>: [N] ...` followed by `generated: ...`.
func TestReadVerdictMapBackFormat(t *testing.T) {
	out := "== realm gno.land/r/x (r.gno)\n" +
		"r.gno:7: in Set_g: [0] Assert might fail. Assertion rlm(p) == 1 might not hold. (the VM panics here: cannot directly modify readonly tainted object)\n" +
		"    generated: assert rlm(p) == 1 // write check\n"
	v := readVerdictText(out, "", true)
	if v.class != "FAILED-WRITE" {
		t.Fatalf("class = %q, want FAILED-WRITE", v.class)
	}
	out2 := "== realm gno.land/r/x (r.gno)\n" +
		"r.gno:10: in Read: [1] Assignment might fail. There might be insufficient permission to access p.Field\n" +
		"    generated: res0 := p.Field\n"
	v2 := readVerdictText(out2, "", true)
	if v2.class != "FAILED" {
		t.Fatalf("class = %q, want FAILED", v2.class)
	}
}

func TestScoreRow(t *testing.T) {
	for _, c := range []struct {
		kind, msg string
		v         verdict
		score     string
	}{
		{"own:write", "", verdict{class: "FAILED-WRITE"}, "AGREE"},
		{"own:write", "", verdict{class: "VERIFIES"}, "DISAGREE"},
		{"own:write", "", verdict{class: "REFUSED", own: true}, "AGREE"},
		{"own:write", "", verdict{class: "REFUSED"}, "OTHER"},
		{"ok", "", verdict{class: "FAILED-WRITE"}, "DISAGREE"},
		{"ok", "", verdict{class: "VERIFIES"}, "AGREE"},
		{"ok", "", verdict{class: "FAULT"}, "OTHER"},
		{"err", "", verdict{class: "FAILED-WRITE"}, "OTHER"},
		{"own:write", "", verdict{class: "FAILED", msg: "x.gno: in main: [0] undeclared field `f`"}, "OTHER"},
		{"ok", "", verdict{class: "FAILED", msg: "x.gno: in main: [0] Postcondition might not hold"}, "OTHER"},
		{"own:conversion", "", verdict{class: "VERIFIES"}, "DISAGREE"},
		{"own:conversion", "", verdict{class: "VERIFIES", cut: "x.gno:12"}, "AGREE"},
		{"own:cross", "cannot cur-call to external realm function gno.land/r/a.Foo from gno.land/r/b", verdict{class: "VERIFIES"}, "OTHER"},
		{"own:cross", "cannot cur-call to external realm function gno.land/r/a.Foo from gno.land/r/b", verdict{class: "REFUSED", own: true}, "AGREE"},
		{"own:cross", "cross: rlm is not the current cur (stale capture or sibling frame)", verdict{class: "VERIFIES"}, "DISAGREE"},
		{"own:cross", "cross: rlm is not the current cur (stale capture or sibling frame)", verdict{class: "FAILED", msg: "x.gno: in A: [1] Assertion frameOf(outerCur) == top1 might not hold. (the VM panics here: cross: r must be the topmost crossing frame's cur)"}, "AGREE"},
	} {
		if s, _ := scoreRow(c.kind, c.msg, c.v); s != c.score {
			t.Errorf("scoreRow(%s, %s) = %s, want %s", c.kind, c.v.class, s, c.score)
		}
	}
}

// TestTxtarExpectations: a `!` command's stderr is the expectation of the
// realm (and function) it calls, not of the first realm; `##` blocks are prose.
func TestTxtarExpectations(t *testing.T) {
	const txt = `loadpkg gno.land/r/test/x $WORK/x
loadpkg gno.land/r/test/caller $WORK/caller
loadpkg gno.land/r/test/owned $WORK/owned

! gnokey maketx addpkg -pkgdir $WORK/x -pkgpath gno.land/r/test/x -gas-fee 1ugnot -gas-wanted 1 -chainid=t test1
stderr 'cannot cur-call to external realm function'

! gnokey maketx call -pkgpath gno.land/r/test/caller -func L1 -gas-fee 1ugnot -gas-wanted 1 -chainid=t test1
stderr 'cannot directly modify readonly tainted object'

-- x/x.gno --
package x

-- caller/caller.gno --
package caller

import "gno.land/r/test/owned"

func L1(cur realm) {
	owned.OverwriteA(0)
}

-- owned/owned.gno --
package owned

func OverwriteA(n int) {}

-- prose/notes.gno --
## this is prose, not a package
## func NotCode() {}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "t.txtar")
	if err := os.WriteFile(path, []byte(txt), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, files := parseTxtar(txt); len(files) != 3 {
		t.Fatalf("parseTxtar kept %d files, want 3 (the ## block is prose)", len(files))
	}
	e, err := prepTxtar(path, filepath.Join(dir, "w"))
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != "own:cross+write" {
		t.Errorf("kind %q, want own:cross+write", e.Kind)
	}
	for _, r := range txtarRealms(e.Dir) {
		b, err := os.ReadFile(r.file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "NotCode") {
			t.Errorf("prose block %s was prepared as a realm", r.file)
		}
	}
	got := expectedByRealm(txtarRealms(e.Dir), e.Msg)
	x := got["gno.land/r/test/x"]
	if len(x) != 1 || x[0].kind != "cross" {
		t.Errorf("fail_nocross expectation: %+v", x)
	}
	owned := got["gno.land/r/test/owned"]
	if len(owned) != 1 || owned[0].kind != "write" || owned[0].fn != "OverwriteA" {
		t.Errorf("the write expectation is not owned.OverwriteA: %+v", owned)
	}
	if len(got["gno.land/r/test/caller"]) != 0 {
		t.Errorf("the write expectation stayed on the caller: %+v", got["gno.land/r/test/caller"])
	}
}
