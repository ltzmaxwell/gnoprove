package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// uncoveredClauses is every contract of the given std modules (name to
// text) that no oracle test quotes and exercises.
func uncoveredClauses(modules map[string]string) []string {
	ran := oracleClauses()
	var out []string
	for name, src := range modules {
		for _, c := range moduleContracts(src) {
			if !ran[c] {
				out = append(out, name+": "+c)
			}
		}
	}
	return out
}

func shippedModules(t *testing.T) map[string]string {
	t.Helper()
	mods := map[string]string{}
	for _, m := range specModules() {
		src, err := specModule(m)
		if err != nil {
			t.Fatal(err)
		}
		mods[m] = src
	}
	return mods
}

// A shipped clause no oracle runs would be reported as tested when it is not.
func TestEveryShippedContractIsRunByTheOracle(t *testing.T) {
	mods := shippedModules(t)
	for _, m := range []string{"std/realm", "std/address", "std/overflow", "std/strings", "std/strconv", "avl/ledger", "grc20/ledger", "blog/post"} {
		if len(moduleContracts(mods[m])) == 0 {
			t.Fatalf("%s has no contracts, so this checks nothing", m)
		}
	}
	if u := uncoveredClauses(mods); len(u) > 0 {
		t.Errorf("shipped clauses no oracle exercises:\n%s", strings.Join(u, "\n"))
	}
	// The check bites: a clause added to a module's copy here is caught.
	mods["std/overflow"] += "\nassume func overflow.Mul64p(a int64, b int64) int64\n  ensures result == a * b\n"
	mods["std/address"] += "\nassume pure func (a address) IsValid() bool\n  ensures result == true\n"
	if u := uncoveredClauses(mods); len(u) != 2 {
		t.Errorf("added clauses not caught: %q", u)
	}
}

// oracle/blog runs checkErr from its util.gno, so that must be the realm's,
// which replay/check.sh holds to the on-chain file.
func TestBlogOracleUtilIsTheRealms(t *testing.T) {
	got, err := os.ReadFile("oracle/blog/util.gno")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("corpus/gno.land/r/gnoland/blog/util.gno")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Error("oracle/blog/util.gno is not corpus/gno.land/r/gnoland/blog/util.gno verbatim")
	}
}

// A quote with no test under it is not coverage.
func TestOracleQuoteWithoutTestIsNotCoverage(t *testing.T) {
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	oracleSrc = strings.Replace(saved,
		"\tif r.IsCode() != (r.PkgPath() != \"\") {", "\tif false {", 1)
	if oracleSrc == saved {
		t.Fatal("the IsCode test in frame_test.gno moved; update this test")
	}
	if oracleRuns("assume pure func (r realm) IsCode() bool\n  ensures result == (r.PkgPath() != \"\")") {
		t.Error("a quoted clause with no test under it counted as checked")
	}
}

// The split is by clause text, not by name: the shipped clauses are tested,
// an author's stronger one under the same name is not, nor is IsCurrent.
func TestOracleSplitIsByClause(t *testing.T) {
	cases := map[string]bool{
		"// a comment\nassume pure func (r realm) IsCode() bool\n    ensures result == (r.PkgPath() != \"\")":                                                       true,
		"assume pure func (r realm) IsCode() bool\n  ensures result == true":                                                                                        false,
		"assume func (r realm) IsCurrent() bool":                                                                                                                    false,
		"assume pure func (a address) String() string\n  ensures result == a":                                                                                       true,
		"assume pure func (a address) String() string\n  ensures result == a && len(result) == 40":                                                                  false,
		"assume func overflow.Add64p(a int64, b int64) int64\n  ensures result == a + b\n  ensures -9223372036854775808 <= result && result <= 9223372036854775807": true,
		"assume func overflow.Sub64p(a int64, b int64) int64\n  ensures result == a - b\n  ensures -9223372036854775808 <= result && result <= 9223372036854775807": true,
		"assume pure func (a address) IsValid() bool":                                                                                                               false,
		"assume pure func strconv.Itoa(i int) string\n  ensures len(result) >= 1 && (result[0] == 45) == (i < 0)\n  ensures forall k int :: 0 <= k && k < len(result) && (k > 0 || i >= 0) ==> 48 <= result[k] && result[k] <= 57": true,
		"assume pure func strconv.Itoa(i int) string\n  ensures len(result) == 1": false,
	}
	for src, want := range cases {
		if got := oracleRuns(src); got != want {
			t.Errorf("oracleRuns(%q) = %v, want %v", src, got, want)
		}
	}
}

func TestClauseMethod(t *testing.T) {
	for head, want := range map[string]string{
		"assume pure func (r realm) IsCode() bool":            "IsCode",
		"assume func overflow.Add64p(a int64, b int64) int64": "Add64p",
		"assume func Plain(x int) int":                        "Plain",
		"assume pure func (a address":                         "",
	} {
		if got := clauseMethod(head); got != want {
			t.Errorf("clauseMethod(%q) = %q, want %q", head, got, want)
		}
	}
}

// The oracle quoting a clause is not enough: it must also be a shipped
// std/* clause, or an author's look-alike would ride on the oracle.
func TestOracleClauseMustBeShipped(t *testing.T) {
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	extra := "assume pure func (r realm) IsEphemeral() bool\nensures result == false"
	oracleSrc = saved + "\n\t// assume pure func (r realm) IsEphemeral() bool\n" +
		"\t//   ensures result == false\n\tif r.IsEphemeral() != false {\n\t}\n"
	if !oracleClauses()[extra] {
		t.Fatal("the extra clause is not read as exercised, so this checks nothing")
	}
	if oracleRuns(extra) {
		t.Error("a clause the oracle tests but no std module ships counted as checked")
	}
}

func TestGrc20LedgerPremiseSplit(t *testing.T) {
	_, tr, err := translatePackage([]string{"corpus/gno.land/p/nt/grc20/v0/ledger.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"overflow_Add64p", "overflow_Sub64p", "avl_Tree_Get", "avl_Tree_Set_g", "avl_Tree_Remove"} {
		if !slices.Contains(tr.oracleChecked, p) || slices.Contains(tr.premises, p) {
			t.Errorf("%s is not on the tested side: tested %q, unchecked %q", p, tr.oracleChecked, tr.premises)
		}
	}
}

// A read is tested only when an oracle quotes its shipped declaration above
// a stability test; drop the quote and it moves to the unchecked side.
func TestReadsSplitByOracle(t *testing.T) {
	_, tr, err := translatePackage([]string{"corpus/gno.land/p/nt/ownable/v0/ownable_excerpt.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	line := readsLine(tr.reads, tr.readsChecked)
	if !strings.Contains(line, "tested on the VM by an oracle (check-premises.sh): ") ||
		strings.Contains(line, "nothing checks them") ||
		!slices.Contains(tr.readsChecked, "gno0p9_realm_Previous") {
		t.Errorf("ownable's reads are not all on the tested side: %s", line)
	}
	if got := readsLine([]string{"a", "b"}, []string{"b"}); !strings.HasSuffix(got,
		"tested on the VM by an oracle (check-premises.sh): b; nothing checks them: a") {
		t.Errorf("readsLine split wrong: %s", got)
	}
	cases := map[string]bool{
		"assume pure func (r realm) Previous() realm":  true,
		"assume pure func (a address) IsValid() bool":  true,
		"assume pure func (r realm) Previous() string": false, // not the shipped text
		"assume pure func Mine(x int) int":             false,
		"assume func (r realm) IsCurrent() bool":       false,
	}
	for src, want := range cases {
		if got := oracleReadRuns(src); got != want {
			t.Errorf("oracleReadRuns(%q) = %v, want %v", src, got, want)
		}
	}
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	oracleSrc = strings.Replace(saved, "// assume pure func (r realm) Previous() realm\n", "", 1)
	if oracleSrc == saved {
		t.Fatal("the Previous quote in frame_test.gno moved; update this test")
	}
	if oracleReadRuns("assume pure func (r realm) Previous() realm") {
		t.Error("an unquoted read counted as tested")
	}
}

// The errors.New premise is tested by oracle/errors_new, in the text the
// translator records; drop the oracle's quote and it is untested again.
func TestNotNilPremiseIsOracleTested(t *testing.T) {
	_, tr, err := translatePackage([]string{"corpus/gno.land/p/nt/grc20/v0/ledger.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := notNilPremise("ErrInsufficientBalance")
	if !slices.Contains(tr.premises, want) {
		t.Fatalf("the translator no longer records %q: %q", want, tr.premises)
	}
	untested, tested := splitPremises(tr.premises, tr.oracleChecked)
	if slices.Contains(untested, want) || !slices.Contains(tested, want) {
		t.Errorf("%q not on the tested side: untested %q", want, untested)
	}
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	oracleSrc = strings.Replace(saved, "// assume func errors.New(", "// (unquoted) errors.New(", 1)
	if untested, _ = splitPremises(tr.premises, tr.oracleChecked); !slices.Contains(untested, want) {
		t.Errorf("%q still tested with no oracle quoting errors.New", want)
	}
}

// The plain run's PREMISES line agrees with the certificate on errors.New.
func TestRunPremisesLineTestsNotNil(t *testing.T) {
	src := "package e\n\nimport \"errors\"\n\nvar ErrA = errors.New(\"a\")\n\n// @ ensures res0 != nil\nfunc Fail() error { return ErrA }\n"
	path := filepath.Join(t.TempDir(), "e.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tr.premises, []string{notNilPremise("ErrA")}) {
		t.Fatalf("fixture premises %q, tested %q", tr.premises, tr.oracleChecked)
	}
	line := runPremisesLine(tr)
	if !strings.Contains(line, "check-premises.sh): ") || !strings.Contains(line, notNilPremise("ErrA")) || strings.Contains(line, "nothing checks them") {
		t.Errorf("errors.New premise not on the tested side: %s", line)
	}
}

// oracle/realms runs the realm-gap fixtures; each copy must be the proved file.
func TestRealmsOracleIsTheFixture(t *testing.T) {
	for _, p := range [][2]string{
		{"handout/v.gno", "handout/v/v.gno"}, {"handout/a.gno", "handout/a/a.gno"},
		{"third/v.gno", "third/v/v.gno"}, {"third/r3.gno", "third/r3/r3.gno"},
		{"curcall/v.gno", "curcall/v/v.gno"}, {"curcall/a.gno", "curcall/a/a.gno"},
		{"gen-f1-getter/v.gno", "genf/g029v/v.gno"}, {"gen-f1-getter/a.gno", "genf/g029a/a.gno"},
		{"gen-f1-methval/v.gno", "genf/g043v/v.gno"}, {"gen-f1-methval/a.gno", "genf/g043a/a.gno"},
		{"gen-f2-capture/v.gno", "genf/g402v/v.gno"}, {"gen-f2-capture/a.gno", "genf/g402a/a.gno"},
		{"gen-f2-global/v.gno", "genf/g421v/v.gno"}, {"gen-f2-global/a.gno", "genf/g421a/a.gno"},
	} {
		want, err1 := os.ReadFile(filepath.Join("testdata/realms", p[0]))
		got, err2 := os.ReadFile(filepath.Join("oracle/realms", p[1]))
		if err1 != nil || err2 != nil || string(want) != string(got) {
			t.Errorf("oracle/realms/%s is not testdata/realms/%s verbatim (%v, %v)", p[1], p[0], err1, err2)
		}
	}
}

// A spec module's bodiless pure functions assume their ensures: grc20's
// ledger names bal and sum, and oracle/avl quotes and calls both.
func TestSpecPureFunctionsArePremises(t *testing.T) {
	_, tr, err := translatePackage([]string{"corpus/gno.land/p/nt/grc20/v0/ledger.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	untested, tested := splitPremises(tr.premises, tr.oracleChecked)
	for _, f := range []string{"bal", "sum"} {
		if slices.Contains(untested, f) || !slices.Contains(tested, f) {
			t.Errorf("%s is not on the tested side: untested %q, tested %q", f, untested, tested)
		}
	}
	bal := "pure func bal(t *avl.Tree, key string) int\n  requires acc(Tree(t), wildcard)\n  ensures  result >= 0\n  ensures  result <= sum(t)"
	if !pureOracleRuns(bal) {
		t.Error("bal with every ensures quoted is not tested")
	}
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	// A quote above a test that never calls the function tests nothing.
	oracleSrc = "// pure func bal(t *avl.Tree, key string) int\n//   ensures  result >= 0\n//   ensures  result <= sum(t)\nfunc TestDoesNotCallIt(t *testing.T) {\n\t_ = 1\n}\n"
	if pureOracleRuns(bal) {
		t.Error("bal counted as tested above a test that never calls it")
	}
	oracleSrc = strings.Replace(saved, "string) int\n//   ensures  result >= 0\n//   ensures  result <= sum(t)", "string) int\n//   ensures  result <= sum(t)", 1)
	if oracleSrc == saved {
		t.Fatal("the bal quote in oracle/avl moved; update this test")
	}
	if pureOracleRuns(bal) {
		t.Error("bal counted as tested with its result >= 0 quote removed")
	}
	if pureOracleRuns(strings.Replace(bal, "result >= 0", "result > 0", 1)) {
		t.Error("a bal that is not the shipped text counted as tested")
	}
}

const balQuote = "// pure func bal(t *avl.Tree, key string) int\n//   ensures  result >= 0\n//   ensures  result <= sum(t)\n"
const balDecl = "pure func bal(t *avl.Tree, key string) int\n  requires acc(Tree(t), wildcard)\n  ensures  result >= 0\n  ensures  result <= sum(t)"

// A mention in a string, a comment or a closure is not a direct call.
func TestPureOracleMentionIsNotACall(t *testing.T) {
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	for _, body := range []string{
		"func TestMention(t *testing.T) { _ = \"bal(t, k)\" }\n",
		"func TestMention(t *testing.T) {\n\t// bal(t, k)\n\t_ = 1\n}\n",
		"func TestMention(t *testing.T) {\n\tfunc() { bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tcheck := func() { bal(t, k) }\n\tinner := func() { check() }\n\t_ = inner\n\t_ = check\n}\n",
		"func TestMention(t *testing.T) {\n\tcheck := func() { bal(t, k) }\n\t{ check := func() {}; check() }\n\t_ = check\n}\n",
		"func TestMention(t *testing.T) {\n\t_ = []func(){func() { bal(t, k) }}\n}\n",
		"func TestMention() func() {\n\treturn func() { bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tt.Log(func() { bal(t, k) })\n}\n",
		"func TestMention(t *testing.T) {\n\tcheck := func() { bal(t, k) }\n\tcheck()\n}\n",
		"func TestMention(t *testing.T) {\n\tif false { bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\treturn\n\tbal(t, k)\n}\n",
		"func TestMention(t *testing.T) {\n\tif x := 0; x == 1 { bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tfor i := 0; i < 0; i++ { bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tfor range []int{} { bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tswitch 0 { case 1: bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tbal := func(t *T, k string) int64 { return 0 }\n\t_ = bal(t, k)\n}\n",
		"func TestMention(t *testing.T) {\n\t_ = false && bal(t, k) > 0\n}\n",
		"func TestMention(t *testing.T) {\n\t_ = true || bal(t, k) > 0\n}\n",
		"func TestMention(t *testing.T) {\n\tif true { return }\n\tbal(t, k)\n}\n",
		"func TestMention(t *testing.T) {\n\tfor { return }\n\tbal(t, k)\n}\n",
		"func TestMention(t *testing.T) {\n\t{ return }\n\tbal(t, k)\n}\n",
		"func TestMention(t *testing.T) {\n\t{ return; bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\t{ panic(\"x\"); bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\t{ if true { return }; bal(t, k) }\n}\n",
		"func TestMention(t *testing.T) {\n\tfor i := 0; false; bal(t, k) {\n\t}\n}\n",
		"func TestMention(t *testing.T) {\n\tfor i := 0; i < 1; bal(t, k) {\n\t\tbreak\n\t}\n}\n",
	} {
		oracleSrc = balQuote + body
		if pureOracleRuns(balDecl) {
			t.Errorf("a non-direct mention counted as a call:\n%s", body)
		}
	}
	oracleSrc = balQuote + "func TestCalled(t *testing.T) {\n\tbal(t, k)\n}\n"
	if !pureOracleRuns(balDecl) {
		t.Error("a direct top-level call no longer counts")
	}
	oracleSrc = balQuote + "func TestCalled(t *testing.T) {\n\tif bal(t, k) != 0 { t.Error(\"bad\") }\n}\n"
	if !pureOracleRuns(balDecl) {
		t.Error("a call in an if condition no longer counts")
	}
	oracleSrc = balQuote + "func TestCalled(t *testing.T) {\n\t_ = bal(t, k) > 0 || false\n}\n"
	if !pureOracleRuns(balDecl) {
		t.Error("a call in the left operand of || no longer counts")
	}
	oracleSrc = balQuote + "func TestCalled(t *testing.T) {\n\t{ bal(t, k) }\n}\n"
	if !pureOracleRuns(balDecl) {
		t.Error("a call as the first statement of a nested block no longer counts")
	}
}

// A `// pure func` line with no parameter list is prose, not a quote.
func TestPureOracleProseQuoteDoesNotPanic(t *testing.T) {
	saved := oracleSrc
	defer func() { oracleSrc = saved }()
	oracleSrc = "// pure func bal is the balance under a key\nfunc TestProse(t *testing.T) {\n\t_ = 1\n}\n"
	if got := pureOracleQuotes(); len(got) != 0 {
		t.Errorf("a prose line became a quote: %v", got)
	}
	oracleSrc = "// pure func bal is the balance under a key\n" + balQuote +
		"func TestProse(t *testing.T) {\n\tbal(t, k)\n}\n"
	if !pureOracleRuns(balDecl) {
		t.Error("a prose line swallowed the genuine quote below it")
	}
	// A223: a prose line containing a parenthesis must not swallow the quote below.
	oracleSrc = "// pure func bal is the balance (under a key)\n" + balQuote +
		"func TestProse(t *testing.T) {\n\tbal(t, k)\n}\n"
	if !pureOracleRuns(balDecl) {
		t.Error("a parenthesised prose line swallowed the genuine quote below")
	}
	// A224: two stacked genuine quotes must both register.
	sumQuote := "// pure func sum(t *avl.Tree) int\n//   ensures  result >= 0\n"
	oracleSrc = balQuote + sumQuote + "func TestTwo(t *testing.T) {\n\t_ = bal(t, k) + sum(t)\n}\n"
	if q := pureOracleQuotes(); len(q) != 2 {
		t.Errorf("stacked quotes: got %d quotes, want 2: %v", len(q), q)
	}
}

// An oracle-tested pure function is a premise only when a proof reaches it.
func TestPurePremisesReachability(t *testing.T) {
	_, tr, err := translatePackage([]string{"docs/golden/grc721/grc721.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	untested, tested := splitPremises(tr.premises, tr.oracleChecked)
	for _, f := range []string{"bal", "sum", "countOf"} {
		if slices.Contains(untested, f) || slices.Contains(tested, f) {
			t.Errorf("%s listed although nothing reaches it: untested %q, tested %q", f, untested, tested)
		}
	}
}
