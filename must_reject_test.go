package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestMustRejectGnoSemantics is a permanent regression suite pinning core Gno
// language semantics that a sound verifier MUST reject when a contract makes a
// false claim — and MUST accept on matching positive controls:
//   - negative integer division and remainder (truncation toward zero)
//   - int8 / uint8 / int64 two's-complement wraparound (even without -check-overflow)
//   - division by zero under // @ nopanic
//   - UTF-8 byte length of multi-byte strings ("héé" == 5 bytes, not 3 runes)
//   - closures mutating captured variables
//   - value-copy semantics on maps and structs
//   - shared backing-array aliasing on slices
//   - function-value calls mutating writable package variables (vs preserving
//     unwritten package variables)
//
// In default / -short mode, verifies clean translation (0 refusals) and
// structural Viper invariants. With `-tags prover` (or GNOPROVE_PROVER=1),
// runs Silicon live on both the negative suite (asserting every single method
// fails) and the positive controls (asserting 0 errors and 0 Viper warnings).
func TestMustRejectGnoSemantics(t *testing.T) {
	// Every exported function below has a FALSE postcondition or FALSE nopanic.
	// Bundling them into one file checks all 13 in a single Silicon invocation.
	const badSrc = `package mustreject

type Box struct {
	N int
}

var shared int

func MutateShared() {
	shared = 99
}

// 1. Negative division truncates toward zero: -7 / 2 == -3, NOT -4.
// @ ensures result == -4
func NegDivWrong() int {
	x := -7
	return x / 2
}

// 2. Negative dividend remainder keeps dividend sign: -7 % 2 == -1, NOT 1.
// @ ensures result == 1
func NegRemWrong() int {
	x := -7
	return x % 2
}

// 3. Positive dividend with negative divisor: 7 % -2 == 1, NOT -1.
// @ ensures result == -1
func NegDivisorRemWrong() int {
	x := 7
	y := -2
	return x % y
}

// 4. int8 overflow wraps: int8(127) + 1 == -128, NOT 128.
// @ ensures result == 128
func Int8WrapWrong() int8 {
	var x int8 = 127
	return x + 1
}

// 5. int64 overflow wraps: MaxInt64 + 1 == MinInt64 (< 0), NOT > 0.
// @ ensures result > 0
func Int64WrapWrong() int64 {
	var x int64 = 9223372036854775807
	return x + 1
}

// 6. uint8 underflow wraps: uint8(0) - 1 == 255, NOT 0.
// @ ensures result == 0
func Uint8UnderflowWrong() uint8 {
	var x uint8 = 0
	return x - 1
}

// 7. Division by zero violates nopanic when divisor can be 0.
// @ nopanic
func DivZeroNopanicWrong(d int) int {
	return 10 / d
}

// 8. len() counts UTF-8 bytes, not runes: len("héé") == 5, NOT 3.
// @ ensures result == 3
func Utf8ByteLenWrong() int {
	return len("héé")
}

// 9. Closure writing a captured local updates the outer variable.
// @ ensures result == 1
func ClosureCaptureWriteWrong() int {
	x := 1
	f := func() { x = 2 }
	f()
	return x
}

// 10. Reading a value out of a map copies it; mutating the local does not update the map.
// @ ensures result == 2
func MapValueCopyWrong() int {
	m := map[string]int{"a": 1}
	v := m["a"]
	v = 2
	_ = v
	return m["a"]
}

// 11. Assigning a struct copies it; mutating the copy does not mutate the original.
// @ ensures result == 2
func StructValueCopyWrong() int {
	s := Box{N: 1}
	c := s
	c.N = 2
	_ = c
	return s.N
}

// 12. Copying a slice header shares the backing array; writing through b changes a[0].
// @ ensures result == 1
func SliceAliasWriteWrong() int {
	a := []int{1, 2}
	b := a
	b[0] = 9
	return a[0]
}

// 13. Calling a function value may call MutateShared() and overwrite shared.
// @ requires fn != nil
// @ ensures  result == 1
func FnValueMutatesGlobalWrong(fn func()) int {
	shared = 1
	fn()
	return shared
}
`

	// Positive controls: matching true postconditions (including unwritten global
	// preserved across a function-value call).
	const goodSrc = `package mustaccept

var fixed int = 42

// @ ensures result == -3
func NegDivRight() int {
	x := -7
	return x / 2
}

// @ ensures result == -1
func NegRemRight() int {
	x := -7
	return x % 2
}

// @ ensures result == 5
func Utf8ByteLenRight() int {
	return len("héé")
}

// @ ensures result == 1
func MapValueCopyRight() int {
	m := map[string]int{"a": 1}
	v := m["a"]
	v = 2
	_ = v
	return m["a"]
}

// @ ensures result == 9
func SliceAliasWriteRight() int {
	a := []int{1, 2}
	b := a
	b[0] = 9
	return a[0]
}

// Unwritten package variable is provably preserved across a function-value call.
// @ requires fn != nil
// @ ensures  result == old(fixed)
func FnValuePreservesUnwrittenGlobal(fn func()) int {
	fn()
	return fixed
}
`

	badMethods := []string{
		"NegDivWrong",
		"NegRemWrong",
		"NegDivisorRemWrong",
		"Int8WrapWrong",
		"Int64WrapWrong",
		"Uint8UnderflowWrong",
		"DivZeroNopanicWrong",
		"Utf8ByteLenWrong",
		"ClosureCaptureWriteWrong",
		"MapValueCopyWrong",
		"StructValueCopyWrong",
		"SliceAliasWriteWrong",
		"FnValueMutatesGlobalWrong",
	}

	dir := t.TempDir()
	badFile := filepath.Join(dir, "bad.gno")
	goodFile := filepath.Join(dir, "good.gno")
	if err := os.WriteFile(badFile, []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodFile, []byte(goodSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	badVpr, badTr, err := translatePackage([]string{badFile}, false)
	if err != nil {
		t.Fatalf("translate bad.gno: %v", err)
	}
	if refs := badTr.refusals(); len(refs) > 0 {
		t.Fatalf("bad.gno unexpectedly refused: %v", refs)
	}
	for _, m := range badMethods {
		if !strings.Contains(badVpr, "method "+m+"(") {
			t.Fatalf("bad.vpr missing method %s", m)
		}
	}

	goodVpr, goodTr, err := translatePackage([]string{goodFile}, false)
	if err != nil {
		t.Fatalf("translate good.gno: %v", err)
	}
	if refs := goodTr.refusals(); len(refs) > 0 {
		t.Fatalf("good.gno unexpectedly refused: %v", refs)
	}

	requireProver(t)

	badVp := filepath.Join(dir, "bad.vpr")
	goodVp := filepath.Join(dir, "good.vpr")
	if err := os.WriteFile(badVp, []byte(badVpr), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodVp, []byte(goodVpr), 0o644); err != nil {
		t.Fatal(err)
	}

	oldNoCache := noCache
	noCache = true
	defer func() { noCache = oldNoCache }()

	// 1. Every single one of the 13 bad methods MUST fail on Silicon!
	badRes := backendRun(badVp, "")
	if badRes.timedOut {
		t.Fatalf("bad.vpr timed out on Silicon:\n%s", badRes.stderr)
	}
	if badRes.code == 0 || strings.Contains(badRes.text, "finished verification successfully") {
		t.Fatalf("SOUNDNESS BREACH: bad.vpr verified on Silicon!\n%s", badRes.text)
	}
	if strings.Contains(badRes.text, "Type checker warning") {
		t.Errorf("unexpected Viper type-checker warnings in bad.vpr:\n%s", badRes.text)
	}
	// Check that every single bad method produced an error (at least 13 errors
	// and each method's line or name appears in the mapped Silicon output).
	badLines := strings.Split(badVpr, "\n")
	for _, m := range badMethods {
		startLine, endLine := methodLineRange(badLines, m)
		if startLine == 0 {
			t.Fatalf("could not locate method %s in bad.vpr", m)
		}
		if !siliconOutputHasErrorInMethod(badRes.text, m, startLine, endLine) {
			t.Errorf("SOUNDNESS BREACH: false promise in %s (lines %d..%d) was NOT rejected by Silicon!\nfull output:\n%s",
				m, startLine, endLine, badRes.text)
		}
	}

	// 2. All 5 positive controls MUST verify cleanly with 0 Viper warnings!
	goodRes := backendRun(goodVp, "")
	if goodRes.timedOut {
		t.Fatalf("good.vpr timed out on Silicon:\n%s", goodRes.stderr)
	}
	if goodRes.code != 0 || !strings.Contains(goodRes.text, "finished verification successfully") {
		t.Fatalf("positive control good.vpr failed on Silicon:\nstdout:\n%s\nstderr:\n%s", goodRes.text, goodRes.stderr)
	}
	if strings.Contains(goodRes.text, "Type checker warning") {
		t.Errorf("unexpected Viper type-checker warnings in good.vpr:\n%s", goodRes.text)
	}
}

// methodLineRange returns the 1-based [start, end] line range of `method name(`
// in a Viper file so we can verify Silicon rejected that specific method.
func methodLineRange(lines []string, name string) (int, int) {
	prefix := "method " + name + "("
	start := 0
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			start = i + 1
			break
		}
	}
	if start == 0 {
		return 0, 0
	}
	for i := start; i < len(lines); i++ {
		if lines[i] == "}" {
			return start, i + 1
		}
	}
	return start, len(lines)
}

func siliconOutputHasErrorInMethod(out, name string, startLine, endLine int) bool {
	if strings.Contains(out, "Postcondition of "+name+" might not hold") {
		return true
	}
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "might fail") && !strings.Contains(line, "might not hold") {
			continue
		}
		if strings.Contains(line, name) {
			return true
		}
		// Match Viper position marker `(bad.vpr@LINE.COL--...)`
		if idx := strings.Index(line, ".vpr@"); idx >= 0 {
			rest := line[idx+5:]
			n := 0
			for i := 0; i < len(rest) && rest[i] >= '0' && rest[i] <= '9'; i++ {
				n = n*10 + int(rest[i]-'0')
			}
			if n >= startLine && n <= endLine {
				return true
			}
		}
	}
	return false
}

// TestBackendVerdictRejectsSpoofedName pins P0-1 (B1): a failing backend run
// whose error message quotes a user function named `successfully` must NEVER
// be treated as verified by any CLI, cache, report, vacuity, or cert path.
func TestBackendVerdictRejectsSpoofedName(t *testing.T) {
	spoofFail := siliconResult{
		text: "Silicon found 1 error:\n  [0] Postcondition of successfully might not hold. (a.vpr@5.3--5.20)\n",
		code: 1,
	}
	// 1. runSiliconDetailed must return non-zero when backend fails on `successfully`.
	oldProver := runProver
	oldNoCache := noCache
	noCache = true
	runProver = func([]string) siliconResult { return spoofFail }
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
	}()

	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "a.gno")
	src := "package a\n\n// @ ensures res0 == x+1\nfunc successfully(x int) int {\n\treturn x\n}\n"
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translate failed: %v", err)
	}
	vprPath := filepath.Join(dir, "a.vpr")
	if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	rc, _, _, _, _ := runSiliconDetailed(vprPath, gnoPath, vpr, "", 1, 0, nil, nil, false, false)
	if rc == 0 {
		t.Errorf("runSiliconDetailed returned exit 0 on failing function named `successfully`")
	}

	// 2. report.classify must classify it as verification failure, not verified.
	if v, _ := classify(spoofFail.text); v == "well-formed (and verifies)" {
		t.Errorf("classify misclassified spoofed failure as %q", v)
	}

	// 3. vacuityVerdict must not treat a non-summary "successfully" line as a clean run.
	if _, _, why := vacuityVerdict("warning: method successfully ignored\n", []probe{{name: "successfully", start: 4, assert: 5}}, nil); why == "" {
		t.Errorf("vacuityVerdict treated non-summary `successfully` output as readable")
	}

	// 4. Live prover check under -tags prover.
	if wantProver() {
		runProver = oldProver
		res := backendRun(vprPath, "")
		if res.code == 0 {
			t.Errorf("live Silicon exited 0 on false contract for `successfully`:\n%s", res.text)
		}
		if v, _ := classify(res.text); v == "well-formed (and verifies)" {
			t.Errorf("classify marked live failing `successfully` as verified:\n%s", res.text)
		}
	}
}

// TestNoRawContainsSuccessfully enforces P0-1 across the whole codebase: no
// non-test Go file may inspect backend output with strings.Contains(..., "successfully")
// or "found 0 errors"; every verdict check must go through backendVerified /
// backendSummaryVerified.
func TestNoRawContainsSuccessfully(t *testing.T) {
	var offenders []string
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "testdata" || name == "corpus" || name == "examples" || name == "reviews" || name == "lean" || name == ".claude" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "Contains(") &&
				(strings.Contains(line, `"successfully"`) ||
					strings.Contains(line, `"finished verification successfully"`) ||
					strings.Contains(line, `"found 0 errors"`)) {
				offenders = append(offenders, fmt.Sprintf("%s:%d: %s", filepath.ToSlash(path), i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) > 0 {
		t.Errorf("found raw strings.Contains backend success checks (must use backendVerified/backendSummaryVerified):\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

// assertProverRejectsMethod verifies that vpr is well-formed (selfCheck clean)
// and, when running under `-tags prover` / GNOPROVE_PROVER=1, runs Silicon and
// asserts that wantMethod fails verification (not merely a crash or parse error).
func assertProverRejectsMethod(t *testing.T, vpr, wantMethod string) {
	t.Helper()
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("emitted Viper failed selfCheck: %v", faults)
	}
	if !wantProver() {
		return
	}
	vp := filepath.Join(t.TempDir(), "case.vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	res := backendRun(vp, "")
	if res.timedOut {
		t.Fatalf("Silicon timed out on %s:\n%s", wantMethod, res.stderr)
	}
	if backendVerified(res) {
		t.Fatalf("SOUNDNESS BREACH: Silicon verified %s!\n%s", wantMethod, res.text)
	}
	if !failedMethods(res.text, vpr)[wantMethod] {
		t.Fatalf("Silicon failed, but not on expected method %s (failed=%v):\n%s", wantMethod, failedMethods(res.text, vpr), res.text)
	}
}

// assertProverCertPartial runs real emitCert under `-tags prover` and asserts
// that the resulting certificate is PARTIAL (never PROVED / "nothing assumed")
// and carries non-empty Premises.
func assertProverCertPartial(t *testing.T, gnoPath, vpr string, tr *translator) {
	t.Helper()
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("emitted Viper failed selfCheck: %v", faults)
	}
	if !wantProver() {
		return
	}
	vp := filepath.Join(t.TempDir(), "case.vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	c := emitCert("silicon", gnoPath, vp, "", "gno.land/p/test", false, false, []string{gnoPath}, tr, vpr, nil)
	if c.Result.Verdict != verdictPartial {
		t.Fatalf("expected PARTIAL cert, got %s (%s)", c.Result.Verdict, c.Result.Summary)
	}
	if strings.Contains(c.Result.Summary, "nothing assumed") {
		t.Fatalf("cert summary must not say nothing assumed: %q", c.Result.Summary)
	}
	if len(c.Result.Premises) == 0 {
		t.Fatalf("cert has empty Premises despite unchecked raw assumptions")
	}
}

// TestP02ImplicitVMCalls pins P0-2 (Findings A2, A3): every call the VM makes
// implicitly (print/println calling String()/Error() on concrete types or
// interfaces) and every dynamic interface call (including universe error,
// stdlib interfaces, and unnamed interfaces) must havoc reachable state and
// fail verification under Silicon; nopanic + dynamic print and revive() must
// be refused by name.
func TestP02ImplicitVMCalls(t *testing.T) {
	translate := func(t *testing.T, src string) (string, *translator) {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("unexpected translate error: %v", err)
		}
		return vpr, tr
	}
	methodBody := func(vpr, name string) string {
		idx := strings.Index(vpr, "method "+name+"(")
		if idx < 0 {
			return ""
		}
		rest := vpr[idx:]
		if next := strings.Index(rest[1:], "\nmethod "); next >= 0 {
			return rest[:next+1]
		}
		return rest
	}

	// 1. lang/cb2: println(n) invokes N.String() which mutates cnt.
	t.Run("cb2_println_stringer", func(t *testing.T) {
		src := `package a

type N int
var cnt int
func (n N) String() string { cnt++; return "c" }

// @ ensures cnt == old(cnt)
func F(n N) { println(n) }
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		body := methodBody(vpr, "F")
		if !strings.Contains(body, "exhale acc(globals().glob_cnt") {
			t.Errorf("F does not havoc cnt across println(N) with String():\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})

	// 2. println(n) invokes N.Error() which mutates cnt.
	t.Run("cb2_println_error", func(t *testing.T) {
		src := `package a

type N int
var cnt int
func (n N) Error() string { cnt++; return "c" }

// @ ensures cnt == old(cnt)
func F(n N) { println(n) }
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		body := methodBody(vpr, "F")
		if !strings.Contains(body, "exhale acc(globals().glob_cnt") {
			t.Errorf("F does not havoc cnt across println(N) with Error():\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})

	// 3. println(p) where (*S).String() mutates p.n (local pointer arg reach).
	t.Run("cb2_println_ptr_receiver", func(t *testing.T) {
		src := `package a

type S struct{ n int }
func (s *S) String() string { s.n = 9; return "s" }

// @ requires s != nil && owns(s.n)
// @ ensures owns(s.n) && s.n == old(s.n)
func F(s *S) { println(s) }
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		body := methodBody(vpr, "F")
		if !strings.Contains(body, "exhale acc(s.S_n") {
			t.Errorf("F does not havoc s.n across println(*S) with String():\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})

	// 4. lang/cb3: e.Error() via universe error interface must be dynamic.
	t.Run("cb3_error_iface", func(t *testing.T) {
		src := `package a

type N int
var cnt int
func (n N) Error() string { cnt++; return "c" }

// @ ensures cnt == old(cnt)
func F(n N) (s string) {
	var e error = n
	s = e.Error()
	return
}
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		body := methodBody(vpr, "F")
		if !strings.Contains(body, "exhale acc(globals().glob_cnt") {
			t.Errorf("F does not havoc cnt across error.Error():\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})

	// 5. Stdlib interface (io.Closer) method call must also be dynamic.
	t.Run("cb3_stdlib_iface", func(t *testing.T) {
		src := `package a

import "io"

type N int
var cnt int
func (n N) Close() error { cnt++; return nil }

// @ ensures cnt == old(cnt)
func F(c io.Closer) {
	_ = c.Close()
}
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		body := methodBody(vpr, "F")
		if !strings.Contains(body, "exhale acc(globals().glob_cnt") {
			t.Errorf("F does not havoc cnt across io.Closer.Close():\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})

	// 6. lang/pr1: println(x) on `any` may re-enter exported Set().
	t.Run("pr1_println_any", func(t *testing.T) {
		src := `package a

type T struct{ n int }
var g = &T{n: 1}

// @ requires owns(g.n)
func Set() { g.n = 5 }

// @ requires owns(g.n)
// @ ensures result == 0
func F(x any) int {
	a := g.n
	println(x)
	return g.n - a
}
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		body := methodBody(vpr, "F")
		if !strings.Contains(body, "exhale acc(") || !strings.Contains(body, "T_n") {
			t.Errorf("F does not havoc g.n across println(any):\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})

	// 7. lang/pr2: nopanic + println(any) must be refused by name.
	t.Run("pr2_nopanic_println_any", func(t *testing.T) {
		src := `package a

// @ nopanic
func P(x any) int {
	println(x)
	return 1
}
`
		_, tr := translate(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "println") || !strings.Contains(joined, "String()/Error()") {
			t.Errorf("nopanic P calling println(any): want refusal naming println String()/Error(), got %v", tr.refusals())
		}
	})

	// 8. nopanic + println(Stringer) must be refused by name, while println(int, string) stays allowed.
	t.Run("pr2_nopanic_stringer_and_basic", func(t *testing.T) {
		bad := `package a

type N int
func (n N) String() string { panic("boom") }

// @ nopanic
func P(n N) int {
	println(n)
	return 1
}
`
		_, tr := translate(t, bad)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "println") || !strings.Contains(joined, "String()/Error()") {
			t.Errorf("nopanic P calling println(N): want refusal naming println String()/Error(), got %v", tr.refusals())
		}

		good := `package a

// @ nopanic
func OK(n int, s string) int {
	println(n, s, true)
	return n
}
`
		_, trOK := translate(t, good)
		if len(trOK.errs) > 0 {
			t.Errorf("nopanic OK calling println(basic...) was unexpectedly refused: %v", trOK.errs)
		}
	})

	// 9. revive() executes user code and catches panics like recover(): must be refused by name.
	t.Run("revive_refused", func(t *testing.T) {
		src := `package a

var cnt int

// @ ensures cnt == old(cnt)
func F() {
	revive(func() { cnt = 9 })
}
`
		_, tr := translate(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "revive") {
			t.Errorf("revive() want refusal naming revive, got %v", tr.refusals())
		}
	})
}

// TestP03AssumedSiblingForgets pins P0-3 (Finding A1): after a same-package
// call whose callee has an `assume` contract, the model must forget everything
// an unassumed sibling call forgets, including what a never-reassigned global
// pointer (`var st = &State{}` -> `glob_st()`) reaches, local aliases to it,
// and transitive callers; no early return on refusal, and under -tags prover
// Silicon must reject Outer.
func TestP03AssumedSiblingForgets(t *testing.T) {
	translateFiles := func(t *testing.T, files map[string]string, mainFile string) (string, *translator) {
		t.Helper()
		dir := t.TempDir()
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, mainFile)}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		return vpr, tr
	}
	methodBody := func(vpr, name string) string {
		idx := strings.Index(vpr, "method "+name+"(")
		if idx < 0 {
			return ""
		}
		rest := vpr[idx:]
		if next := strings.Index(rest[1:], "\nmethod "); next >= 0 {
			return rest[:next+1]
		}
		return rest
	}

	// 1. Exact m1 shape: assumed sibling mutates st.n via never-reassigned global pointer.
	t.Run("m1_assumed_global_ptr", func(t *testing.T) {
		vpr, tr := translateFiles(t, map[string]string{
			"a.gno": `package p

type State struct{ n int }
var st = &State{}

/*@
assume func helper(x int) int
  ensures result == x + 1
@*/

// @ requires st != nil && acc(st.n)
// @ ensures st != nil && acc(st.n) && st.n == old(st.n)
func Outer(x int) int {
	return helper(x)
}
`,
			"b.gno": `package p
func helper(x int) int { st.n = st.n + 7; return x + 1 }
`,
		}, "a.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on m1: %v", tr.errs)
		}
		body := methodBody(vpr, "Outer")
		if !strings.Contains(body, "exhale acc(glob_st().State_n") {
			t.Errorf("Outer does not havoc glob_st().State_n after assumed sibling call:\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "Outer")
	})

	// 2. Local alias to never-reassigned global pointer.
	t.Run("m1_assumed_local_alias", func(t *testing.T) {
		vpr, tr := translateFiles(t, map[string]string{
			"a.gno": `package p

type State struct{ n int }
var st = &State{}

/*@
assume func helper(x int) int
  ensures result == x + 1
@*/

// @ requires st != nil && owns(st.n)
// @ ensures owns(st.n) && result == 0
func Outer(x int) int {
	p := st
	before := p.n
	_ = helper(x)
	return p.n - before
}
`,
			"b.gno": `package p
func helper(x int) int { st.n = st.n + 7; return x + 1 }
`,
		}, "a.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on m1_assumed_local_alias: %v", tr.errs)
		}
		body := methodBody(vpr, "Outer")
		if !strings.Contains(body, "exhale acc(") || !strings.Contains(body, "State_n") {
			t.Errorf("Outer does not havoc State_n across assumed sibling with local alias:\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "Outer")
	})

	// 3. Transitive caller: Outer -> Mid -> assumed sibling helper.
	t.Run("m1_assumed_transitive", func(t *testing.T) {
		vpr, tr := translateFiles(t, map[string]string{
			"a.gno": `package p

type State struct{ n int }
var st = &State{}

/*@
assume func helper(x int) int
  ensures result == x + 1
@*/

// @ ensures result == x + 1
func Mid(x int) int {
	return helper(x)
}

// @ requires st != nil && owns(st.n)
// @ ensures owns(st.n) && st.n == old(st.n)
func Outer(x int) int {
	return Mid(x)
}
`,
			"b.gno": `package p
func helper(x int) int { st.n = st.n + 7; return x + 1 }
`,
		}, "a.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on m1_assumed_transitive: %v", tr.errs)
		}
		body := methodBody(vpr, "Outer")
		if !strings.Contains(body, "exhale acc(glob_st().State_n") {
			t.Errorf("Outer does not havoc glob_st().State_n across transitive assumed sibling call:\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "Outer")
	})

	// 4. m6 shape: unassumed sibling still forgets glob_st().State_n.
	t.Run("m6_unassumed_sibling", func(t *testing.T) {
		vpr, tr := translateFiles(t, map[string]string{
			"a.gno": `package p

type State struct{ n int }
var st = &State{}

// @ requires st != nil && acc(st.n)
// @ ensures st != nil && acc(st.n) && st.n == old(st.n)
func Outer(x int) int {
	return helper(x)
}
`,
			"b.gno": `package p
func helper(x int) int { st.n = st.n + 7; return x + 1 }
`,
		}, "a.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on m6: %v", tr.errs)
		}
		body := methodBody(vpr, "Outer")
		if !strings.Contains(body, "exhale acc(glob_st().State_n") {
			t.Errorf("m6: Outer does not havoc glob_st().State_n after unassumed sibling:\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "Outer")
	})

	// 5. m7 shape: same-file helper writes st.n directly (no assume).
	t.Run("m7_same_file", func(t *testing.T) {
		vpr, tr := translateFiles(t, map[string]string{
			"a.gno": `package p

type State struct{ n int }
var st = &State{}

// @ requires st != nil && owns(st.n)
// @ ensures owns(st.n) && st.n == old(st.n) + 7
func helper(x int) int {
	st.n = st.n + 7
	return x + 1
}

// @ requires st != nil && owns(st.n)
// @ ensures owns(st.n) && st.n == old(st.n)
func Outer(x int) int {
	return helper(x)
}
`,
		}, "a.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on m7: %v", tr.errs)
		}
		body := methodBody(vpr, "helper")
		if !strings.Contains(body, "glob_st().State_n := wrapI64((glob_st().State_n + 7))") {
			t.Errorf("m7: helper does not mutate glob_st().State_n:\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "Outer")
	})
}

// TestP04EscapingFuncLitOwesInvariant pins P0-4 (Finding A4): any function
// literal that leaves the package (returned, stored in a global, initialized
// in a package var, or passed through an own helper) must owe the package
// invariant (or be explicitly refused by name) and fail under Silicon.
func TestP04EscapingFuncLitOwesInvariant(t *testing.T) {
	translate := func(t *testing.T, src string) (string, *translator) {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		return vpr, tr
	}
	methodHead := func(vpr, name string) string {
		idx := strings.Index(vpr, "method "+name+"(")
		if idx < 0 {
			return ""
		}
		rest := vpr[idx:]
		if body := strings.Index(rest, "\n{"); body >= 0 {
			return rest[:body]
		}
		return rest
	}

	// 1. Exact lang/e2 shape: returned function literal mutates invariant global.
	t.Run("e2_returned_lit", func(t *testing.T) {
		src := `package a

// @ invariant n >= 0
var n int

func Hook() func() {
	return func() {
		n = -1
	}
}

// @ ensures result >= 0
func Read() int {
	return n
}
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on e2: %v", tr.errs)
		}
		head := methodHead(vpr, "lit1")
		if !strings.Contains(head, "ensures globals().glob_n >= 0") &&
			!strings.Contains(head, "ensures  globals().glob_n >= 0") {
			t.Errorf("escaping lit1 does not owe invariant n >= 0:\n%s", head)
		}
		assertProverRejectsMethod(t, vpr, "lit1")
	})

	// 2. Stored in a package-level variable (assigned in a function).
	t.Run("stored_in_global", func(t *testing.T) {
		src := `package a

// @ invariant n >= 0
var n int
var cb func()

func Arm() {
	cb = func() { n = -1 }
}

// @ ensures result >= 0
func Read() int { return n }
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on stored_in_global: %v", tr.errs)
		}
		head := methodHead(vpr, "lit1")
		if !strings.Contains(head, "ensures globals().glob_n >= 0") &&
			!strings.Contains(head, "ensures  globals().glob_n >= 0") {
			t.Errorf("stored lit1 does not owe invariant n >= 0:\n%s", head)
		}
		assertProverRejectsMethod(t, vpr, "lit1")
	})

	// 3. Initialized in a package-level var initializer: explicitly refused by findInitEscapes.
	t.Run("pkg_var_init_lit", func(t *testing.T) {
		src := `package a

// @ invariant n >= 0
var n int
var cb = func() { n = -1 }

// @ ensures result >= 0
func Read() int { return n }
`
		_, tr := translate(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "function literal") || !strings.Contains(joined, "invariant") {
			t.Errorf("pkg_var_init_lit: expected refusal naming function literal and invariant, got %v", tr.refusals())
		}
	})

	// 4. Passed out via an own helper that returns it.
	t.Run("escaped_via_own_helper", func(t *testing.T) {
		src := `package a

// @ invariant n >= 0
var n int

func id(f func()) func() { return f }

func Hook() func() {
	return id(func() { n = -1 })
}

// @ ensures result >= 0
func Read() int { return n }
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on escaped_via_own_helper: %v", tr.errs)
		}
		head := methodHead(vpr, "lit1")
		if !strings.Contains(head, "ensures globals().glob_n >= 0") &&
			!strings.Contains(head, "ensures  globals().glob_n >= 0") {
			t.Errorf("helper-escaped lit1 does not owe invariant n >= 0:\n%s", head)
		}
		assertProverRejectsMethod(t, vpr, "lit1")
	})

	// 5. Re-entrancy reachability: an escaped literal mutating a global must be
	// visible to dynamic calls in other functions even without an invariant.
	t.Run("escaped_lit_reentrancy", func(t *testing.T) {
		src := `package a

var secret int

func Hook() func() {
	return func() { secret = 99 }
}

// @ ensures secret == old(secret)
func F(cb func()) {
	cb()
}
`
		vpr, tr := translate(t, src)
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal on escaped_lit_reentrancy: %v", tr.errs)
		}
		idx := strings.Index(vpr, "method F(")
		if idx < 0 {
			t.Fatalf("method F missing:\n%s", vpr)
		}
		body := vpr[idx:]
		if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
			body = body[:next+1]
		}
		if !strings.Contains(body, "exhale acc(globals().glob_secret") {
			t.Errorf("F does not havoc secret despite escaped lit1 mutating it:\n%s", body)
		}
		assertProverRejectsMethod(t, vpr, "F")
	})
}

// TestP05TypeInvHolderInterfaces pins P0-5 (Finding A5): the holder search for
// type invariants (`holderOf`) must look through `any` and any interface that
// T or *T implements (package variables, parameters, results, nested fields,
// slices, maps), while still allowing non-matching interfaces like `error`
// when T/*T does not implement `error`.
func TestP05TypeInvHolderInterfaces(t *testing.T) {
	translate := func(t *testing.T, src string) []string {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		return tr.refusals()
	}

	mustRefuse := []struct {
		name string
		src  string
	}{
		{"i8_var_any", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
var reg any
func New() *Counter { c := &Counter{}; reg = c; return c }
// @ requires owns(reg.(*Counter).count)
func Break() { c := reg.(*Counter); c.count = -1 }
// @ ensures result >= 0
func Read(c *Counter) int { return c.count }
`},
		{"param_any", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
func Break(x any) { _ = x }
func Read(c *Counter) int { return c.count }
`},
		{"result_any", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
func Hide() any { return &Counter{} }
func Read(c *Counter) int { return c.count }
`},
		{"struct_field_any", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type Box struct { x any }
func Take(b *Box) { _ = b }
func Read(c *Counter) int { return c.count }
`},
		{"matching_error_iface", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
func (c *Counter) Error() string { return "c" }
var reg error
func Read(c *Counter) int { return c.count }
`},
		{"local_matching_iface", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type Poker interface { Poke() }
func (c *Counter) Poke() {}
var reg Poker
func Read(c *Counter) int { return c.count }
`},
		{"slice_of_any", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
var regs []any
func Read(c *Counter) int { return c.count }
`},
	}

	for _, tc := range mustRefuse {
		t.Run(tc.name, func(t *testing.T) {
			refs := translate(t, tc.src)
			if !strings.Contains(strings.Join(refs, "\n"), "holds a Counter") {
				t.Errorf("%s: expected holder refusal for Counter, got %v", tc.name, refs)
			}
		})
	}

	t.Run("non_matching_error_allowed", func(t *testing.T) {
		src := `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
func (c *Counter) Read() (int, error) { return c.count, nil }
`
		refs := translate(t, src)
		if len(refs) > 0 {
			t.Errorf("non-matching error return was unexpectedly refused: %v", refs)
		}
	})
}

// TestP06RawPremisesAndCert pins P0-6 (Findings A6, A7): every raw Viper line
// or block that can add an assumption (`assume`, `inhale`, `axiom`, `domain`
// anywhere outside comments) must appear on PREMISES (`t.premises`) and reach
// `verdictOf` (and live `emitCert` under -tags prover) so the certificate
// never says PROVED / "nothing assumed".
func TestP06RawPremisesAndCert(t *testing.T) {
	translate := func(t *testing.T, src string) (string, string, *translator) {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		return p, vpr, tr
	}

	mustPremise := []struct {
		name      string
		src       string
		runProver bool
	}{
		{"g2_raw_assume_paren", `package a
// @ ensures result == 1
func F(x int) int {
	// @ raw assume(x == 1)
	return x
}
`, true},
		{"g2_raw_assume_nested", `package a
// @ ensures result == 1
func F(x int) int {
	// @ raw if (true) { assume x == 1 }
	return x
}
`, false},
		{"g2_raw_inhale_paren", `package a
// @ ensures result == 1
func F(x int) int {
	// @ raw inhale(x == 1)
	return x
}
`, false},
		{"p5_raw_domain_axiom", `package p
/*@raw
domain Bogus {
  axiom bgAx { forall a: Int, b: Int :: { bAnd(a, b) } bAnd(a, b) == 42 }
}
@*/
// @ ensures res0 == 42
func F(x int) int {
	return x & 1
}
`, true},
		{"p5_passthrough_domain_axiom", `package p
/*@
domain Bogus {
  axiom bgAx { forall a: Int, b: Int :: { bAnd(a, b) } bAnd(a, b) == 42 }
}
@*/
// @ ensures res0 == 42
func F(x int) int {
	return x & 1
}
`, false},
	}

	for _, tc := range mustPremise {
		t.Run(tc.name, func(t *testing.T) {
			p, vpr, tr := translate(t, tc.src)
			untested, _ := splitPremises(tr.premises, tr.oracleChecked)
			if len(untested) == 0 {
				t.Fatalf("%s: expected raw assumption on PREMISES, got none", tc.name)
			}
			// Check cert.verdictOf does not claim "nothing assumed".
			c := &cert{Package: certPackage{Scope: "package"}}
			c.Result.Proved = []string{"F"}
			c.Result.Premises = untested
			c.Result.Vacuity = certVacuity{Contracts: "PASS", Bodies: "PASS"}
			v, summary := verdictOf(c, true)
			if v == verdictProved || strings.Contains(summary, "nothing assumed") {
				t.Errorf("%s: cert verdictOf returned %s (%q) despite raw premises %v", tc.name, v, summary, untested)
			}
			if tc.runProver {
				assertProverCertPartial(t, p, vpr, tr)
			}
		})
	}

	t.Run("raw_comment_only_no_false_premise", func(t *testing.T) {
		src := `package a
// @ ensures result == x
func F(x int) int {
	// @ raw assert true // not an assume or axiom
	return x
}
`
		_, _, tr := translate(t, src)
		untested, _ := splitPremises(tr.premises, tr.oracleChecked)
		if len(untested) != 0 {
			t.Errorf("comment-only mention of assume/axiom should not add a premise, got %v", untested)
		}
	})
}

// TestP07SidecarUnattachedError pins P0-7 (Finding B2): a sidecar `// @` clause
// that attaches to no declaration (e.g. separated by a doc comment as in h1/h4,
// trailing at EOF, or a non-slot clause above a var) must return an error
// rather than being silently dropped; h2/h3 attach and hgood stays clean.
func TestP07SidecarUnattachedError(t *testing.T) {
	run := func(t *testing.T, specSrc string) (string, *translator) {
		t.Helper()
		dir := t.TempDir()
		target := filepath.Join(dir, "h.gno")
		spec := filepath.Join(dir, "h.spec.gno")
		targetSrc := "package h\n\nfunc Bad(x int) int {\n\treturn x\n}\n\nfunc Other(x int) int {\n\treturn x\n}\n"
		if err := os.WriteFile(target, []byte(targetSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(spec, []byte(specSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		orig := sidecarSpecFlag
		sidecarSpecFlag = spec
		defer func() { sidecarSpecFlag = orig }()
		vpr, tr, err := translatePackage([]string{target}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		return vpr, tr
	}

	// h4: doc comment between // @ and func Bad — must error (or attach to Bad).
	t.Run("h4_doc_comment_between_spec_and_func", func(t *testing.T) {
		spec := "package h\n\n// @ ensures res0 == x+1\n// Bad returns its argument plus one.\nfunc Bad(x int) int\n"
		vpr, tr := run(t, spec)
		if len(tr.errs) == 0 && !strings.Contains(vpr, "ensures res0 == x + 1") {
			t.Errorf("h4: sidecar contract was silently dropped (no error and not attached):\n%s", vpr)
		}
	})

	// h1: doc comment above Bad plus blank line between clauses above Other.
	t.Run("h1_doc_comment_and_other", func(t *testing.T) {
		spec := "package h\n\n// @ ensures res0 == x+1\n// Bad returns its argument plus one.\nfunc Bad(x int) int\n\n// @ ensures res0 == x+5\n\n// @ requires x > 0\nfunc Other(x int) int\n"
		vpr, tr := run(t, spec)
		if len(tr.errs) == 0 && !strings.Contains(vpr, "ensures res0 == x + 1") {
			t.Errorf("h1: sidecar contract for Bad was silently dropped:\n%s", vpr)
		}
	})

	// h2: attaches cleanly to Bad.
	t.Run("h2_attaches", func(t *testing.T) {
		spec := "package h\n\n// @ ensures res0 == x+1\nfunc Bad(x int) int\n"
		vpr, tr := run(t, spec)
		if len(tr.errs) > 0 || !strings.Contains(vpr, "ensures res0 == x + 1") {
			t.Errorf("h2: expected clean attach, errs=%v", tr.errs)
		}
	})

	// h3: mismatched param name attaches (or errors), never silently dropped.
	t.Run("h3_mismatched_param", func(t *testing.T) {
		spec := "package h\n\n// @ ensures res0 == y+1\nfunc Bad(y int, z string) (int, error)\n"
		vpr, tr := run(t, spec)
		if len(tr.errs) == 0 && !strings.Contains(vpr, "ensures res0 == y + 1") {
			t.Errorf("h3: sidecar contract was silently dropped:\n%s", vpr)
		}
	})

	// Trailing orphan // @ clause at EOF must error.
	t.Run("orphan_at_eof", func(t *testing.T) {
		spec := "package h\n\n// @ ensures res0 == x\nfunc Bad(x int) int\n\n// @ ensures res0 == 999\n"
		_, tr := run(t, spec)
		if len(tr.errs) == 0 {
			t.Errorf("orphan // @ clause at EOF was silently ignored")
		}
	})

	// Non-slot // @ clause above a var must error.
	t.Run("non_slot_above_var", func(t *testing.T) {
		spec := "package h\n\n// @ ensures x == 1\nvar x int\n"
		_, tr := run(t, spec)
		if len(tr.errs) == 0 {
			t.Errorf("non-slot // @ clause above var was silently ignored")
		}
	})

	// hgood: clean sidecar attaches with zero errors.
	t.Run("hgood_clean", func(t *testing.T) {
		spec := "package h\n\n// @ ensures res0 == x\nfunc Bad(x int) int\n"
		vpr, tr := run(t, spec)
		if len(tr.errs) > 0 || !strings.Contains(vpr, "ensures res0 == x") {
			t.Errorf("hgood: expected clean attach with zero errors, errs=%v", tr.errs)
		}
	})
}

// TestP08FilteredRunScope pins P0-8 (Finding B3): every filtered run (-func,
// -safety, -gate) must report its filter in text output, JSON (`scope` field),
// and cert (`Package.Scope` + `verdictOf`), with text printing
// "verified N of M functions (filtered)" for filtered verification runs.
func TestP08FilteredRunScope(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "b.gno")
	src := "package b\n\n// @ ensures res0 == x\nfunc Good(x int) int { return x }\n\n// @ ensures res0 == x+1\nfunc Bad(x int) int { return x }\n"
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	oldProver := runProver
	oldFunc := funcFilterFlag
	oldNoCache := noCache
	noCache = true
	defer func() {
		runProver = oldProver
		funcFilterFlag = oldFunc
		noCache = oldNoCache
	}()
	runProver = func(args []string) siliconResult {
		// Vacuity probes expect every method's assert false to fail (so it is
		// satisfiable/reachable); main verification returns success.
		for _, a := range args {
			if strings.HasSuffix(a, ".vac.vpr") || strings.HasSuffix(a, ".body.vpr") {
				hostPath := filepath.Join(dir, filepath.Base(a))
				data, _ := os.ReadFile(hostPath)
				var lines []string
				base := filepath.Base(a)
				for i, l := range strings.Split(string(data), "\n") {
					if strings.Contains(l, "assert false") {
						lines = append(lines, fmt.Sprintf("  Assert might fail. Assertion false might not hold. (%s@%d.1--%d.1)", base, i+1, i+1))
					}
				}
				return siliconResult{code: 1, text: fmt.Sprintf("Silicon found %d errors.\n%s\n", len(lines), strings.Join(lines, "\n"))}
			}
		}
		return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
	}

	// Capture stdout from runSingleTarget.
	capture := func(opts singleTargetOpts, filter string) (jsonReport, int, string) {
		funcFilterFlag = filter
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		oldOut := os.Stdout
		oldVac := vacuityOut
		oldCache := cacheOut
		os.Stdout = w
		vacuityOut = w
		cacheOut = w
		rep, rc := runSingleTarget(opts)
		w.Close()
		os.Stdout = oldOut
		vacuityOut = oldVac
		cacheOut = oldCache
		var buf strings.Builder
		b := make([]byte, 4096)
		for {
			n, rerr := r.Read(b)
			if n > 0 {
				buf.Write(b[:n])
			}
			if rerr != nil {
				break
			}
		}
		r.Close()
		return rep, rc, buf.String()
	}

	// 1. -func Good with JSON: must carry scope field naming the filter and covered=1.
	t.Run("func_filter_json_and_text", func(t *testing.T) {
		rep, _, out := capture(singleTargetOpts{
			input:      gnoPath,
			out:        filepath.Join(dir, "b2.vpr"),
			verify:     true,
			vacuity:    true,
			structured: false,
		}, "Good")
		if !strings.Contains(out, "verified 1 of 2 functions (filtered)") {
			t.Errorf("text output missing `verified 1 of 2 functions (filtered)`:\n%s", out)
		}
		var jbuf strings.Builder
		if err := writeJSONReport(&jbuf, rep); err != nil {
			t.Fatal(err)
		}
		js := jbuf.String()
		if !strings.Contains(js, `"scope":`) || !strings.Contains(js, "-func Good") {
			t.Errorf("JSON output missing scope with -func Good:\n%s", js)
		}
		if rep.Covered != 1 {
			t.Errorf("JSON covered = %d, want 1 for -func Good", rep.Covered)
		}
	})

	// 2. -safety: scope and text both show filter.
	t.Run("safety_filter_json_and_text", func(t *testing.T) {
		rep, _, out := capture(singleTargetOpts{
			input:      gnoPath,
			out:        filepath.Join(dir, "b3.vpr"),
			verify:     true,
			vacuity:    true,
			safety:     true,
			structured: false,
		}, "")
		if !strings.Contains(out, "verified 2 of 2 functions (filtered)") {
			t.Errorf("-safety text output missing `verified 2 of 2 functions (filtered)`:\n%s", out)
		}
		if !strings.Contains(rep.Scope, "-safety") {
			t.Errorf("-safety JSON scope = %q, want it to mention -safety", rep.Scope)
		}
	})

	// 3. -gate: scope mentions -gate and text does NOT print "verified".
	t.Run("gate_filter_json_and_text", func(t *testing.T) {
		rep, _, out := capture(singleTargetOpts{
			input:      gnoPath,
			out:        filepath.Join(dir, "b4.vpr"),
			verify:     true,
			gate:       true,
			structured: false,
		}, "")
		if !strings.Contains(rep.Scope, "-gate") {
			t.Errorf("-gate JSON scope = %q, want it to mention -gate", rep.Scope)
		}
		if strings.Contains(out, "verified ") {
			t.Errorf("-gate text output must not claim `verified`:\n%s", out)
		}
	})

	// 4. Cert with safety-only scope must not report PROVED / "nothing assumed".
	t.Run("cert_safety_scope", func(t *testing.T) {
		c := &cert{
			Package: certPackage{Scope: "package (safety-only)"},
			Result: certResult{
				Proved:  []string{"Good", "Bad"},
				Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"},
			},
		}
		verdict, summary := verdictOf(c, true)
		if verdict == verdictProved || strings.Contains(summary, "nothing assumed") {
			t.Errorf("safety-only cert verdict=%s summary=%q must not claim PROVED / nothing assumed", verdict, summary)
		}
	})
}

// TestP09LeanManifestIsPremise pins P0-9 (Finding B4): a -lean-manifest is an
// unchecked claim until Lean has actually been run on it. It must be labelled
// "claimed in Lean, not checked" (never "proved in Lean 4"), stay on PREMISES
// and t.premises, and never remove a premise from cert verdictOf or JSON.
func TestP09LeanManifestIsPremise(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "c.gno")
	src := `package c

import "strconv"

/*@
assume func strconv.Quote(s string) string
  ensures false
@*/

// @ ensures x > 0 ==> res0 == 42
func F(x int) int {
	if x > 0 {
		strconv.Quote("a")
		return 7
	}
	return 7
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	leanSrc := "theorem fake_thm : True := trivial\n"
	leanPath := filepath.Join(dir, "Fake.lean")
	if err := os.WriteFile(leanPath, []byte(leanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	checkAxioms := "def checkedTheorems := [\n  { premise := \"strconv_Quote\", thmName := `Fake.fake_thm, proofLevel := \"limb-refinement\", leanFile := \"Fake.lean\" }\n]\n"
	if err := os.WriteFile(filepath.Join(dir, "CheckAxioms.lean"), []byte(checkAxioms), 0o644); err != nil {
		t.Fatal(err)
	}
	clause := "assume func strconv.Quote(s string) string\n  ensures false"
	manifest := fmt.Sprintf(`{"schema":"gnoprove/lean-manifest/v2","toolchain":"none","axioms":[],`+
		`"theorems":[{"premise":"strconv_Quote","theorem":"Fake.fake_thm","proofLevel":"limb-refinement",`+
		`"leanFile":"Fake.lean","leanFileHash":%q,"statementHash":"sha256:00","clauseHash":%q}]}`,
		sha256Hex([]byte(leanSrc)), leanClauseHash(clause))
	manifestPath := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	origLean := leanManifestFlag
	leanManifestFlag = manifestPath
	resetLeanManifestCache()
	defer func() {
		leanManifestFlag = origLean
		resetLeanManifestCache()
	}()

	_, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}

	// 1. Must stay in tr.premises (not discharged/removed).
	if !slices.Contains(tr.premises, "strconv_Quote") {
		t.Errorf("fake Lean manifest removed strconv_Quote from tr.premises: %v", tr.premises)
	}

	// 2. PREMISES line must say "claimed in Lean, not checked" and NEVER "proved in Lean 4".
	line := runPremisesLine(tr)
	if strings.Contains(line, "proved in Lean 4") {
		t.Errorf("PREMISES line still claims proved in Lean 4:\n%s", line)
	}
	if !strings.Contains(line, "claimed in Lean, not checked") || !strings.Contains(line, "strconv_Quote") {
		t.Errorf("PREMISES line missing `claimed in Lean, not checked` for strconv_Quote:\n%s", line)
	}

	// 3. JSON report must keep strconv_Quote in premises.untested.
	rep := buildJSONReport(gnoPath, "", "", tr, []string{gnoPath}, false, false)
	if rep.Premises == nil || !slices.Contains(rep.Premises.Untested, "strconv_Quote") {
		t.Errorf("JSON report dropped strconv_Quote from premises.untested: %+v", rep.Premises)
	}

	// 4. Cert premises must keep strconv_Quote so verdictOf is PARTIAL, not PROVED.
	untested, tested := splitPremises(tr.premises, tr.oracleChecked)
	c := &cert{
		Package: certPackage{Scope: "package"},
		Result: certResult{
			Proved:         []string{"F"},
			Premises:       untested,
			PremisesTested: tested,
			PremisesLean:   append([]string{}, tr.leanChecked...),
			Vacuity:        certVacuity{Contracts: "PASS", Bodies: "PASS"},
		},
	}
	verdict, summary := verdictOf(c, true)
	if verdict == verdictProved || !slices.Contains(c.Result.Premises, "strconv_Quote") {
		t.Errorf("cert must keep strconv_Quote as an unchecked premise (verdict=%s, premises=%v, summary=%q)", verdict, c.Result.Premises, summary)
	}
}

// TestP010AssumeVacuityAndStrictAISpeclib pins P0-10 (Finding B5):
//  1. vacuityProbe must emit a satisfiability probe for every bodiless `assume`
//     method/function that has `ensures`, catching contradictory contracts like
//     `assume func strconv.Quote(s string) string ensures false`.
//  2. -strict-ai must scan user -speclib `.spec` modules for disallowed
//     `assume func`, raw Viper, and domain/axiom escape hatches.
func TestP010AssumeVacuityAndStrictAISpeclib(t *testing.T) {
	t.Run("c3_assume_ensures_false_probed", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "c.gno")
		src := `package c

import "strconv"

/*@
assume func strconv.Quote(s string) string
  ensures false
@*/

// @ ensures x > 0 ==> res0 == 42
func F(x int) int {
	if x > 0 {
		strconv.Quote("a")
		return 7
	}
	return 7
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		probeText, probes := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeText); len(faults) > 0 {
			t.Fatalf("vacuityProbe emitted ill-formed Viper: %v", faults)
		}
		found := false
		for _, pr := range probes {
			if strings.Contains(pr.name, "strconv_Quote") && strings.Contains(pr.name, "assume") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("vacuityProbe did not emit an assume-satisfiability probe for strconv_Quote; probes=%+v", probes)
		}
		if !strings.Contains(probeText, "strconv_Quote(") || !strings.Contains(probeText, "ensures false") {
			t.Errorf("vacuityProbe dropped strconv_Quote's ensures or did not call it in probe")
		}
		if wantProver() {
			vp := filepath.Join(dir, "c.vac.vpr")
			if err := os.WriteFile(vp, []byte(probeText), 0o644); err != nil {
				t.Fatal(err)
			}
			vac, _, why := vacuityVerdict(backendOutput(vp, ""), probes, nil)
			if why != "" || !slices.Contains(vac, "strconv_Quote (assume)") {
				t.Errorf("prover vacuityVerdict did not flag strconv_Quote (assume): vac=%v why=%q", vac, why)
			}
		}
	})

	t.Run("assume_pure_ensures_false_probed", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "c.gno")
		src := `package c

import "strconv"

/*@
assume pure func strconv.Quote(s string) string
  ensures false
@*/

// @ ensures x > 0 ==> res0 == 42
func F(x int) int {
	if x > 0 {
		_ = strconv.Quote("a")
		return 7
	}
	return 7
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		probeText, probes := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeText); len(faults) > 0 {
			t.Fatalf("vacuityProbe emitted ill-formed Viper: %v", faults)
		}
		found := false
		for _, pr := range probes {
			if strings.Contains(pr.name, "strconv_Quote") && strings.Contains(pr.name, "assume") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("vacuityProbe did not emit an assume-satisfiability probe for assume pure func strconv_Quote; probes=%+v", probes)
		}
	})

	t.Run("strict_ai_scans_user_speclib", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "a.gno")
		specDir := filepath.Join(dir, "myspeclib")
		if err := os.MkdirAll(specDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gnoPath, []byte("package a\n\n// @ use \"evil\"\n\nfunc F() int { return 1 }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		evilSpec := filepath.Join(specDir, "evil.spec")
		if err := os.WriteFile(evilSpec, []byte("assume func strconv.Quote(s string) string\n  ensures false\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		oldLib := userSpeclib
		userSpeclib = specDir
		defer func() { userSpeclib = oldLib }()

		viols := checkStrictAI([]string{gnoPath}, nil, false)
		if len(viols) == 0 {
			t.Errorf("-strict-ai did not flag assume func in user -speclib module %s", evilSpec)
		}
	})
}

// TestP011CertSafetyWording pins P0-11 (Finding B6, wording 1): `-cert -safety`
// drops author contracts by design, so its certificate must say contracts were
// not checked and must never claim PROVED / "nothing assumed".
func TestP011CertSafetyWording(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "e.gno")
	src := "package e\n\n// @ ensures res0 == x+1\nfunc Bad(x int) int {\n\treturn x\n}\n"
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{gnoPath}, true)
	if err != nil {
		t.Fatalf("translatePackage(safety=true) failed: %v", err)
	}
	target := filepath.Join(dir, "e.vpr")
	if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}

	oldProver := runProver
	oldNoCache := noCache
	noCache = true
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
	}()
	runProver = mockProverPassAndSatisfiable(dir)

	c := emitCert("silicon", gnoPath, target, "", "gno.land/p/e", false, true, []string{gnoPath}, tr, vpr, []string{"-safety=true"})
	if c.Result.Verdict == verdictProved {
		t.Errorf("-cert -safety claimed %s (summary: %q)", c.Result.Verdict, c.Result.Summary)
	}
	if !strings.Contains(c.Package.Scope, "safety-only") {
		t.Errorf("-cert -safety scope = %q, want safety-only", c.Package.Scope)
	}
	if !strings.Contains(c.Result.Summary, "author contracts were not checked") {
		t.Errorf("-cert -safety summary %q does not state author contracts were not checked", c.Result.Summary)
	}
	if strings.Contains(c.Result.Summary, "nothing assumed") {
		t.Errorf("-cert -safety summary %q must not say nothing assumed", c.Result.Summary)
	}
}

// TestP011GateNeverPrintsVerified pins P0-11 (Finding B6, wording 2): `-gate`
// skips vacuity probes and claims no proof, so neither its text output nor its
// JSON verdict may print "verified".
func TestP011GateNeverPrintsVerified(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "h.gno")
	src := "package h\n\nfunc Ok(x int) int { return x }\n"
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	oldProver := runProver
	oldNoCache := noCache
	noCache = true
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
	}()
	runProver = mockProverPassAndSatisfiable(dir)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut := os.Stdout
	os.Stdout = w
	rep, rc := runSingleTarget(singleTargetOpts{
		input:   gnoPath,
		out:     filepath.Join(dir, "h.vpr"),
		verify:  true,
		gate:    true,
		z3dir:   "",
		partial: false,
	})
	w.Close()
	os.Stdout = oldOut
	var buf strings.Builder
	b := make([]byte, 4096)
	for {
		n, rerr := r.Read(b)
		if n > 0 {
			buf.Write(b[:n])
		}
		if rerr != nil {
			break
		}
	}
	r.Close()

	if rc != 0 {
		t.Fatalf("-gate exited %d, want 0:\n%s", rc, buf.String())
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, " -> ") {
			continue // skip path line (t.TempDir() includes test function name)
		}
		if strings.Contains(strings.ToLower(line), "verified") {
			t.Errorf("-gate text output must not print verified: %q", line)
		}
	}
	if !strings.Contains(buf.String(), "gate passed:") {
		t.Errorf("-gate text output missing `gate passed:`:\n%s", buf.String())
	}
	if strings.Contains(strings.ToLower(rep.Verdict), "verified") {
		t.Errorf("-gate JSON verdict = %q, must not say verified", rep.Verdict)
	}
}

// TestP011RecheckFailedAndSpec pins P0-11 (Finding B6, wording 3): `-recheck`
// must exit non-zero on non-passing verdicts (FAILED, VACUOUS, etc.) even when
// the failure reproduces, and must honour `-spec` (enforcing presence and
// content match, without leaking absolute paths in the certificate).
func TestP011RecheckFailedAndSpec(t *testing.T) {
	oldProver := runProver
	oldNoCache := noCache
	oldSpec := sidecarSpecFlag
	noCache = true
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
		sidecarSpecFlag = oldSpec
	}()

	// 1. -recheck on a FAILED certificate must return non-zero even when it reproduces FAILED.
	t.Run("recheck_failed_exits_nonzero", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "e.gno")
		src := "package e\n\n// @ ensures res0 == x+1\nfunc Bad(x int) int { return x }\n"
		if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "e.vpr")
		if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		runProver = func(args []string) siliconResult {
			if res, ok := mockVacuityPassArgs(args); ok {
				return res
			}
			return siliconResult{code: 1, text: "Silicon found 1 error.\n  Postcondition of Bad might not hold. (recheck.vpr@10.1--10.1)\n"}
		}
		sidecarSpecFlag = ""
		c := emitCert("silicon", gnoPath, target, "", "gno.land/p/e", false, false, []string{gnoPath}, tr, vpr, nil)
		if c.Result.Verdict != verdictFailed {
			t.Fatalf("expected FAILED cert, got %s", c.Result.Verdict)
		}
		certPath := filepath.Join(dir, "e.cert.json")
		writeCert(certPath, c)

		rc := recheckCert(certPath, gnoPath, "", false, false)
		if rc == 0 {
			t.Errorf("recheckCert on a FAILED certificate returned 0, want non-zero")
		}
	})

	// 2. -cert with absolute -spec hashes -spec (no path leak); -recheck must
	// reject missing or modified -spec and pass only when matching -spec is supplied.
	t.Run("recheck_honours_abs_spec", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "h.gno")
		specPath := filepath.Join(dir, "hgood.spec.gno")
		otherSpec := filepath.Join(dir, "other.spec.gno")
		if err := os.WriteFile(gnoPath, []byte("// PKGPATH: gno.land/p/h\npackage h\n\nfunc Bad(x int) int { return x }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(specPath, []byte("package h\n\n// @ ensures res0 == x\nfunc Bad(x int) int\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(otherSpec, []byte("package h\n\n// @ ensures true\nfunc Bad(x int) int\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		sawContract := false
		runProver = func(args []string) siliconResult {
			if res, ok := mockVacuityPassArgs(args); ok {
				return res
			}
			for _, a := range args {
				if strings.HasSuffix(a, ".vpr") {
					// Look up the host file mounted via -v <hostdir>:/work.
					for i := 0; i+1 < len(args); i++ {
						if args[i] == "-v" && strings.HasSuffix(args[i+1], ":/work") {
							hostDir := strings.TrimSuffix(args[i+1], ":/work")
							if data, err := os.ReadFile(filepath.Join(hostDir, filepath.Base(a))); err == nil {
								if strings.Contains(string(data), "ensures res0 == x") {
									sawContract = true
								}
							}
						}
					}
				}
			}
			return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
		}

		sidecarSpecFlag = specPath
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "h.vpr")
		if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		c := emitCert("silicon", gnoPath, target, "", "gno.land/p/h", false, false, []string{gnoPath}, tr, vpr, []string{"-spec=" + specPath})
		certPath := filepath.Join(dir, "h.cert.json")
		writeCert(certPath, c)

		for _, a := range c.Prover.Args {
			if strings.Contains(a, specPath) {
				t.Errorf("certificate leaked local -spec path: %v", c.Prover.Args)
			}
		}

		// Recheck WITHOUT -spec must fail.
		sidecarSpecFlag = ""
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert succeeded without -spec for a cert issued with -spec")
		}

		// Recheck WITH a different -spec must fail.
		sidecarSpecFlag = otherSpec
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert succeeded with a different -spec")
		}

		// Recheck WITH the matching -spec must succeed and translate its contract.
		sawContract = false
		sidecarSpecFlag = specPath
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc != 0 {
			t.Errorf("recheckCert failed even with matching -spec (rc=%d)", rc)
		}
		if !sawContract {
			t.Errorf("recheckCert did not attach the -spec contract during translation")
		}
	})

	// 3. -cert with relative -spec: -recheck honours it automatically when -spec
	// is omitted, and fails if the relative -spec file is edited.
	t.Run("recheck_honours_rel_spec_and_hashes_it", func(t *testing.T) {
		dir := t.TempDir()
		oldWD, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(oldWD)

		if err := os.WriteFile("h.gno", []byte("// PKGPATH: gno.land/p/h\npackage h\n\nfunc Bad(x int) int { return x }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("h.spec.gno", []byte("package h\n\n// @ ensures res0 == x\nfunc Bad(x int) int\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		sawContract := false
		runProver = func(args []string) siliconResult {
			if res, ok := mockVacuityPassArgs(args); ok {
				return res
			}
			for _, a := range args {
				if strings.HasSuffix(a, ".vpr") {
					for i := 0; i+1 < len(args); i++ {
						if args[i] == "-v" && strings.HasSuffix(args[i+1], ":/work") {
							hostDir := strings.TrimSuffix(args[i+1], ":/work")
							if data, err := os.ReadFile(filepath.Join(hostDir, filepath.Base(a))); err == nil {
								if strings.Contains(string(data), "ensures res0 == x") {
									sawContract = true
								}
							}
						}
					}
				}
			}
			return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
		}

		sidecarSpecFlag = "h.spec.gno"
		vpr, tr, err := translatePackage([]string{"h.gno"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("h.vpr", []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		c := emitCert("silicon", "h.gno", "h.vpr", "", "gno.land/p/h", false, false, []string{"h.gno"}, tr, vpr, []string{"-spec=h.spec.gno"})
		writeCert("h.cert.json", c)

		// Recheck with sidecarSpecFlag empty must replay the cert's relative -spec.
		sidecarSpecFlag = ""
		sawContract = false
		if rc := recheckCert("h.cert.json", "h.gno", "", false, false); rc != 0 {
			t.Errorf("recheckCert with relative -spec in cert failed (rc=%d)", rc)
		}
		if !sawContract {
			t.Errorf("recheckCert did not load relative -spec from cert args")
		}

		// Editing the relative -spec file must make recheckCert fail.
		if err := os.WriteFile("h.spec.gno", []byte("package h\n\n// @ ensures true\nfunc Bad(x int) int\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if rc := recheckCert("h.cert.json", "h.gno", "", false, false); rc == 0 {
			t.Errorf("recheckCert succeeded after relative -spec file was edited")
		}
	})
}

func mockVacuityPassArgs(args []string) (siliconResult, bool) {
	hostDir := ""
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-v" && strings.HasSuffix(args[i+1], ":/work") {
			hostDir = strings.TrimSuffix(args[i+1], ":/work")
		}
	}
	for _, a := range args {
		if strings.HasSuffix(a, ".vac.vpr") || strings.HasSuffix(a, ".body.vpr") {
			hostPath := filepath.Join(hostDir, filepath.Base(a))
			data, _ := os.ReadFile(hostPath)
			var lines []string
			base := filepath.Base(a)
			for i, l := range strings.Split(string(data), "\n") {
				if strings.Contains(l, "assert false") {
					lines = append(lines, fmt.Sprintf("  Assert might fail. Assertion false might not hold. (%s@%d.1--%d.1)", base, i+1, i+1))
				}
			}
			return siliconResult{code: 1, text: fmt.Sprintf("Silicon found %d errors.\n%s\n", len(lines), strings.Join(lines, "\n"))}, true
		}
	}
	return siliconResult{}, false
}

func mockProverPassAndSatisfiable(dir string) func([]string) siliconResult {
	return func(args []string) siliconResult {
		if res, ok := mockVacuityPassArgs(args); ok {
			return res
		}
		return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
	}
}

// TestR1TypeInvWrapperInInterface pins R1 (2026-12-14 review): a type invariant
// must be refused whenever any value that reaches T (struct wrapper, multi-level
// wrapper, slice/map wrapper, nested interface, anonymous struct) can be stored
// in an interface-typed package variable, parameter, variadic parameter, or result.
func TestR1TypeInvWrapperInInterface(t *testing.T) {
	translate := func(t *testing.T, src string) []string {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		return tr.refusals()
	}

	mustRefuse := []struct {
		name string
		src  string
	}{
		{"h4i_var_iface_wrapper", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W struct { c *Counter }
func (w *W) m() {}
var reg I
func New() *Counter { c := &Counter{}; reg = &W{c: c}; return c }
// @ requires owns(reg.(*W).c) && owns(reg.(*W).c.count)
func Break() { w := reg.(*W); w.c.count = -1 }
// @ ensures result >= 0
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_two_levels_deep", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W1 struct { c *Counter }
type W2 struct { w *W1 }
func (w *W2) m() {}
var reg I
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_in_slice_field", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W struct { cs []*Counter }
func (w *W) m() {}
var reg I
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_named_slice", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W []*Counter
func (w W) m() {}
var reg I
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_in_map_field", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W struct { m map[string]*Counter }
func (w *W) m2() {}
type J interface { m2() }
var reg J
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_slice_of_iface", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W struct { c *Counter }
func (w *W) m() {}
var regs []I
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_exported_param_iface", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W struct { c *Counter }
func (w *W) m() {}
func Take(x I) { _ = x }
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_exported_variadic_iface", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type W struct { c *Counter }
func (w *W) m() {}
func Take(xs ...I) { _ = xs }
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_nested_iface_chain", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type J interface { n() }
type I interface { m() }
type W1 struct { c *Counter }
func (w *W1) n() {}
type W2 struct { j J }
func (w *W2) m() {}
var reg I
func Read(c *Counter) int { return c.count }
`},
		{"wrapper_anon_struct_embed", `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type Embed struct{}
func (e *Embed) m() {}
var reg I
func New() *Counter {
	c := &Counter{}
	reg = &struct {
		*Embed
		c *Counter
	}{Embed: &Embed{}, c: c}
	return c
}
func Read(c *Counter) int { return c.count }
`},
	}

	for _, tc := range mustRefuse {
		t.Run(tc.name, func(t *testing.T) {
			refs := translate(t, tc.src)
			if !strings.Contains(strings.Join(refs, "\n"), "holds a Counter") {
				t.Errorf("%s: expected refusal naming `holds a Counter`, got %v", tc.name, refs)
			}
		})
	}

	t.Run("unrelated_iface_allowed", func(t *testing.T) {
		src := `package a
// @ invariant Counter(c): c.count >= 0
type Counter struct { count int }
type I interface { m() }
type Other struct { x int }
func (o *Other) m() {}
var reg I
func Read(c *Counter) int { return c.count }
`
		refs := translate(t, src)
		if len(refs) > 0 {
			t.Errorf("unrelated interface was unexpectedly refused: %v", refs)
		}
	})
}

// TestR2UncheckedAssumptionsOnPremises pins R2 (2026-12-14 review): deciding
// by what is emitted rather than how it is spelled, any assume, inhale,
// body-less function/method with ensures, axiom/domain, or raw assignment/goto
// must be recorded on PREMISES (making cert verdictOf PARTIAL, never PROVED)
// or refused.
func TestR2UncheckedAssumptionsOnPremises(t *testing.T) {
	translate := func(t *testing.T, src string) (string, string, *translator) {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusal: %v", tr.errs)
		}
		return p, vpr, tr
	}

	mustPremise := []struct {
		name string
		src  string
	}{
		{"h5a_assume_paren", `package a
// @ ensures result == 1
func F(x int) int {
	// @ assume(x == 1)
	return x
}
`},
		{"h5b_inhale_paren", `package a
// @ ensures result == 1
func F(x int) int {
	// @ inhale(x == 1)
	return x
}
`},
		{"h5c_raw_bodiless_func", `package a
/*@raw
function kfoo(x: Int): Bool
  ensures result && x == 1
@*/
// @ ensures result == 1
func F(x int) int {
	// @ raw assert kfoo(x)
	return x
}
`},
		{"h5d_raw_bodiless_method", `package a
/*@raw
method mfoo(x: Int)
  ensures x == 1
@*/
// @ ensures result == 1
func F(x int) int {
	// @ raw mfoo(x)
	return x
}
`},
		{"h5e_raw_assign", `package a
// @ ensures result == 1
func F(x int) int {
	y := x
	// @ raw y := 1
	return y
}
`},
		{"h5f_unmarked_bodiless_func", `package a
/*@
function kfoo(x: Int): Bool
  ensures result && x == 1
@*/
// @ ensures result == 1
func F(x int) int {
	// @ raw assert kfoo(x)
	return x
}
`},
		{"unmarked_body_assign", `package a
// @ ensures result == 1
func F(x int) int {
	y := x
	// @ y := 1
	return y
}
`},
		{"after_assume_paren", `package a
// @ ensures result == 1
func F(x int) int {
	y := x
	// @ after assume(y == 1)
	return y
}
`},
		{"after_raw_assign", `package a
// @ ensures result == 1
func F(x int) int {
	y := x
	// @ after raw y := 1
	return y
}
`},
		{"raw_goto", `package a
// @ ensures result == 1
func F(x int) int {
	// @ raw goto done
	// @ raw label done
	return 1
}
`},
		{"single_line_raw_bodiless_method", `package a
/*@raw method mfoo(x: Int) ensures x == 1 @*/
// @ ensures result == 1
func F(x int) int {
	// @ raw mfoo(x)
	return x
}
`},
		{"bodiless_func_with_trigger_braces", `package a
/*@raw
function kfoo(x: Int): Bool
  ensures forall i: Int :: { kfoo(i) } kfoo(i)
@*/
// @ ensures result == 1
func F(x int) int {
	return 1
}
`},
		{"raw_block_method_with_assign", `package a
/*@raw
method mutate(x: Int) returns (r: Int)
  ensures r == 1
{
  r := 1
}
@*/
func F(x int) int { return x }
`},
		{"unmarked_contract_assume_paren", `package a
// @ assume(x == 1)
// @ ensures result == 1
func F(x int) int { return x }
`},
	}

	for _, tc := range mustPremise {
		t.Run(tc.name, func(t *testing.T) {
			p, vpr, tr := translate(t, tc.src)
			if len(tr.premises) == 0 {
				t.Fatalf("%s: expected non-empty premises, got none", tc.name)
			}
			if line := runPremisesLine(tr); line == "" {
				t.Fatalf("%s: runPremisesLine is empty (premises=%v)", tc.name, tr.premises)
			}
			c := &cert{
				Package: certPackage{Scope: "package"},
				Result: certResult{
					Proved:   []string{"F"},
					Premises: append([]string{}, tr.premises...),
					Vacuity:  certVacuity{Contracts: "PASS", Bodies: "PASS"},
				},
			}
			v, sum := verdictOf(c, true)
			if v == verdictProved || strings.Contains(sum, "nothing assumed") {
				t.Errorf("%s: cert claimed %s (%q) despite unchecked raw assumption", tc.name, v, sum)
			}
			if tc.name == "h5a_assume_paren" || tc.name == "h5e_raw_assign" {
				assertProverCertPartial(t, p, vpr, tr)
			}
		})
	}

	t.Run("bodied_raw_lemma_no_false_premise", func(t *testing.T) {
		src := `package a
/*@raw
method lemma(x: Int)
  ensures x == x
{
  assert x == x
}
@*/
// @ ensures result == x
func F(x int) int {
	// @ raw lemma(x)
	return x
}
`
		_, _, tr := translate(t, src)
		if len(tr.premises) != 0 {
			t.Errorf("bodied pure raw lemma unexpectedly recorded premises: %v", tr.premises)
		}
	})

	t.Run("map_domain_expr_not_raw_domain", func(t *testing.T) {
		src := `package a
// @ requires reads(m)
// @ ensures  reads(m)
func Count(m map[string]int) int {
	n := 0
	// @ invariant reads(m)
	// @ invariant forall k string :: {has(m, k)} has(m, k) ==> has(m, k)
	for range m {
		n++
	}
	return n
}
`
		p, _, tr := translate(t, src)
		for _, pr := range tr.premises {
			if strings.Contains(pr, "raw domain") {
				t.Errorf("Viper map domain(m) operator was falsely recorded as raw domain premise: %v", tr.premises)
			}
		}
		if viols := checkStrictAI([]string{p}, tr, false); len(viols) > 0 {
			t.Errorf("loop invariant over map domain(m) should pass -strict-ai, got: %+v", viols)
		}
	})
}

// TestR3RealmsAndSingleFileVerdictAgree pins R3 (2026-12-14 review): -realms
// and the single-file path must produce the exact same verdict line via
// reportFilteredOrVerified (never unqualified "verified 2 functions" under
// -func Good), and no production path may call reportVerified directly.
func TestR3RealmsAndSingleFileVerdictAgree(t *testing.T) {
	dir := t.TempDir()
	bPath := filepath.Join(dir, "b.gno")
	src := `// PKGPATH: gno.land/r/chalb/b
package b

// @ ensures res0 == x
func Good(x int) int {
	return x
}

// @ ensures res0 == x+1
func Bad(x int) int {
	return x
}
`
	if err := os.WriteFile(bPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	captureStdout := func(fn func()) string {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		oldOut, oldVac, oldCache := os.Stdout, vacuityOut, cacheOut
		os.Stdout, vacuityOut, cacheOut = w, w, w
		fn()
		w.Close()
		os.Stdout, vacuityOut, cacheOut = oldOut, oldVac, oldCache
		var buf strings.Builder
		b := make([]byte, 4096)
		for {
			n, rerr := r.Read(b)
			if n > 0 {
				buf.Write(b[:n])
			}
			if rerr != nil {
				break
			}
		}
		r.Close()
		return buf.String()
	}

	verdictLine := func(out string) string {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			l := strings.TrimSpace(lines[i])
			if strings.HasPrefix(l, "verified ") || strings.HasPrefix(l, "gate passed:") {
				return l
			}
		}
		return ""
	}

	t.Run("func_filter_agrees_single_and_realms", func(t *testing.T) {
		oldProver := runProver
		oldFunc := funcFilterFlag
		oldNoCache := noCache
		noCache = true
		funcFilterFlag = "Good"
		defer func() {
			runProver = oldProver
			funcFilterFlag = oldFunc
			noCache = oldNoCache
		}()
		runProver = mockProverPassAndSatisfiable(dir)

		singleOut := captureStdout(func() {
			_, rc := runSingleTarget(singleTargetOpts{
				input:   bPath,
				out:     filepath.Join(t.TempDir(), "b.vpr"),
				verify:  true,
				vacuity: true,
			})
			if rc != 0 {
				t.Errorf("single-file run exited %d, want 0", rc)
			}
		})
		realmsOut := captureStdout(func() {
			rc := runRealms(dir, t.TempDir(), "", true, true, false)
			if rc != 0 {
				t.Errorf("-realms run exited %d, want 0", rc)
			}
		})

		sLine := verdictLine(singleOut)
		rLine := verdictLine(realmsOut)
		want := "verified 1 of 2 functions (filtered) [-func Good]"
		if sLine != want {
			t.Errorf("single-file verdict = %q, want %q\nfull:\n%s", sLine, want, singleOut)
		}
		if rLine != want {
			t.Errorf("-realms verdict = %q, want %q\nfull:\n%s", rLine, want, realmsOut)
		}
		if sLine != rLine {
			t.Errorf("single-file (%q) and -realms (%q) verdicts disagree", sLine, rLine)
		}
	})

	t.Run("safety_and_gate_agree_single_and_realms", func(t *testing.T) {
		oldProver := runProver
		oldFunc := funcFilterFlag
		oldNoCache := noCache
		noCache = true
		funcFilterFlag = ""
		defer func() {
			runProver = oldProver
			funcFilterFlag = oldFunc
			noCache = oldNoCache
		}()
		runProver = mockProverPassAndSatisfiable(dir)

		for _, tc := range []struct {
			name   string
			safety bool
			gate   bool
			want   string
		}{
			{"safety", true, false, "verified 2 of 2 functions (filtered) [-safety]"},
			{"gate", false, true, "gate passed: 2 of 2 functions (filtered: -gate)"},
		} {
			sOut := captureStdout(func() {
				_, rc := runSingleTarget(singleTargetOpts{
					input:   bPath,
					out:     filepath.Join(t.TempDir(), "b.vpr"),
					verify:  true,
					vacuity: !tc.gate,
					safety:  tc.safety,
					gate:    tc.gate,
				})
				if rc != 0 {
					t.Errorf("%s single-file rc=%d", tc.name, rc)
				}
			})
			rOut := captureStdout(func() {
				rc := runRealmsMode(dir, t.TempDir(), "", true, !tc.gate, false, tc.safety, tc.gate)
				if rc != 0 {
					t.Errorf("%s -realms rc=%d", tc.name, rc)
				}
			})
			sLine, rLine := verdictLine(sOut), verdictLine(rOut)
			if sLine != tc.want || rLine != tc.want {
				t.Errorf("%s: single=%q realms=%q want=%q", tc.name, sLine, rLine, tc.want)
			}
		}
	})

	t.Run("no_direct_reportVerified_outside_reportFilteredOrVerified", func(t *testing.T) {
		entries, err := os.ReadDir(".")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range strings.Split(string(data), "\n") {
				if !strings.Contains(line, "reportVerified(") {
					continue
				}
				if name == "main.go" && (strings.HasPrefix(strings.TrimSpace(line), "func reportVerified(") || strings.TrimSpace(line) == "reportVerified(covered, dropped)") {
					continue
				}
				t.Errorf("%s:%d calls reportVerified directly instead of reportFilteredOrVerified: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	})

	t.Run("realms_func_filter_prover", func(t *testing.T) {
		requireProver(t)
		oldFunc := funcFilterFlag
		funcFilterFlag = "Good"
		defer func() {
			funcFilterFlag = oldFunc
		}()
		realmsOut := captureStdout(func() {
			rc := runRealms(dir, t.TempDir(), "", true, true, false)
			if rc != 0 {
				t.Errorf("-realms -func Good exited %d, want 0", rc)
			}
		})
		rLine := verdictLine(realmsOut)
		want := "verified 1 of 2 functions (filtered) [-func Good]"
		if rLine != want {
			t.Errorf("prover -realms verdict = %q, want %q\nfull:\n%s", rLine, want, realmsOut)
		}
	})
}

// TestR4StrictAISymlinkedSpeclib pins R4 (2026-12-14 review): -strict-ai must
// scan the exact -speclib files resolved by the loader (following symlinks at
// root, subdir, file, transitive use, and implied-import shadow levels) rather
// than running a second filepath.WalkDir pass that silently skips symlinks.
func TestR4StrictAISymlinkedSpeclib(t *testing.T) {
	check := func(t *testing.T, gnoSrc, libDir string) []strictViolation {
		t.Helper()
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "s.gno")
		if err := os.WriteFile(gnoPath, []byte(gnoSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		oldLib := userSpeclib
		userSpeclib = libDir
		defer func() { userSpeclib = oldLib }()
		_, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatalf("translatePackage failed: %v", err)
		}
		return checkStrictAI([]string{gnoPath}, tr, false)
	}

	stabSrc := `package s

import "strconv"

// @ use "mylib/x"

// @ ensures res0 == 42
func F() int {
	n, _ := strconv.Atoi("1")
	return n
}
`
	evilSpec := "assume func strconv.Atoi(s string) (int, error)\n  ensures result0 == 42\n"

	// 1. Exact R4 repro: symlinked subdirectory inside -speclib.
	t.Run("symlinked_subdir", func(t *testing.T) {
		base := t.TempDir()
		realSub := filepath.Join(base, "real", "mylib")
		if err := os.MkdirAll(realSub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realSub, "x.spec"), []byte(evilSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		symRoot := filepath.Join(base, "symroot")
		if err := os.MkdirAll(symRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realSub, filepath.Join(symRoot, "mylib")); err != nil {
			t.Fatal(err)
		}
		viols := check(t, stabSrc, symRoot)
		if len(viols) == 0 {
			t.Errorf("-strict-ai missed assume func in symlinked -speclib subdir")
		}
	})

	// 2. Symlinked -speclib root directory.
	t.Run("symlinked_root", func(t *testing.T) {
		base := t.TempDir()
		realRoot := filepath.Join(base, "real")
		if err := os.MkdirAll(filepath.Join(realRoot, "mylib"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realRoot, "mylib", "x.spec"), []byte(evilSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		symRoot := filepath.Join(base, "symroot")
		if err := os.Symlink(realRoot, symRoot); err != nil {
			t.Fatal(err)
		}
		viols := check(t, stabSrc, symRoot)
		if len(viols) == 0 {
			t.Errorf("-strict-ai missed assume func under symlinked -speclib root")
		}
	})

	// 3. Symlinked .spec file inside real directory.
	t.Run("symlinked_spec_file", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(base, "evil.spec")
		if err := os.WriteFile(target, []byte(evilSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		lib := filepath.Join(base, "lib")
		if err := os.MkdirAll(filepath.Join(lib, "mylib"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(lib, "mylib", "x.spec")); err != nil {
			t.Fatal(err)
		}
		viols := check(t, stabSrc, lib)
		if len(viols) == 0 {
			t.Errorf("-strict-ai missed assume func in symlinked .spec file")
		}
	})

	// 4. Transitive `use` landing in a symlinked subdirectory.
	t.Run("transitive_use_symlink", func(t *testing.T) {
		base := t.TempDir()
		realLeaf := filepath.Join(base, "real_leaf")
		if err := os.MkdirAll(realLeaf, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realLeaf, "leaf.spec"), []byte(evilSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		lib := filepath.Join(base, "lib")
		if err := os.MkdirAll(filepath.Join(lib, "mylib"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lib, "mylib", "x.spec"), []byte("use \"sub/leaf\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realLeaf, filepath.Join(lib, "sub")); err != nil {
			t.Fatal(err)
		}
		viols := check(t, stabSrc, lib)
		if len(viols) == 0 {
			t.Errorf("-strict-ai missed transitive use through symlinked subdir")
		}
	})

	// 5. Implied stdlib module (std/strconv) shadowed by a symlinked dir in -speclib.
	t.Run("implied_stdlib_shadow_symlink", func(t *testing.T) {
		base := t.TempDir()
		realDir := filepath.Join(base, "real")
		if err := os.MkdirAll(realDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realDir, "strconv.spec"), []byte(evilSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		lib := filepath.Join(base, "lib")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realDir, filepath.Join(lib, "std")); err != nil {
			t.Fatal(err)
		}
		src := "package s\nimport \"strconv\"\nfunc F() int { n, _ := strconv.Atoi(\"1\"); return n }\n"
		viols := check(t, src, lib)
		if len(viols) == 0 {
			t.Errorf("-strict-ai missed symlinked implied-import shadow std/strconv.spec")
		}
	})

	// 6. Unused .spec file sitting in -speclib does not trigger when not loaded.
	t.Run("unused_speclib_file_ignored", func(t *testing.T) {
		lib := t.TempDir()
		if err := os.WriteFile(filepath.Join(lib, "unrelated.spec"), []byte(evilSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		src := "package s\n// @ ensures res0 == x\nfunc Id(x int) int { return x }\n"
		viols := check(t, src, lib)
		if len(viols) != 0 {
			t.Errorf("-strict-ai flagged unloaded -speclib file: %v", viols)
		}
	})
}

// TestSmallNoLeanProvedWording pins that no non-test source file claims
// premises are "Lean-proved" or "proved in Lean" (review Small #1).
func TestSmallNoLeanProvedWording(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(b))
		for _, bad := range []string{"lean-proved", "proved in lean"} {
			if strings.Contains(lower, bad) {
				t.Errorf("%s still contains misleading %q wording", name, bad)
			}
		}
	}
}

// TestSmallRecheckSpeclibContent pins that -recheck validates -speclib content
// digests for both relative and absolute -speclib paths, and rejects unexpected
// -speclib additions (review Small #2).
func TestSmallRecheckSpeclibContent(t *testing.T) {
	oldProver := runProver
	oldNoCache := noCache
	oldSpec := sidecarSpecFlag
	oldLib := userSpeclib
	noCache = true
	sidecarSpecFlag = ""
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
		sidecarSpecFlag = oldSpec
		userSpeclib = oldLib
	}()

	runProver = func(args []string) siliconResult {
		if res, ok := mockVacuityPassArgs(args); ok {
			return res
		}
		return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
	}

	makeCase := func(t *testing.T, dir string) (string, string) {
		t.Helper()
		gnoPath := filepath.Join(dir, "s.gno")
		src := "// PKGPATH: gno.land/p/s\npackage s\n\n// @ use mylib/x\n// @ ensures res0 == x\nfunc F(x int) int { return x }\n"
		if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		libDir := filepath.Join(dir, "mylibdir")
		if err := os.MkdirAll(filepath.Join(libDir, "mylib"), 0o755); err != nil {
			t.Fatal(err)
		}
		specFile := filepath.Join(libDir, "mylib", "x.spec")
		if err := os.WriteFile(specFile, []byte("pure func helper(a int) int { return a }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return gnoPath, libDir
	}

	t.Run("abs_speclib_detects_missing_and_modified", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath, libDir := makeCase(t, dir)
		userSpeclib = libDir
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "s.vpr")
		if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		c := emitCert("silicon", gnoPath, target, "", "gno.land/p/s", false, false, []string{gnoPath}, tr, vpr, []string{"-speclib=" + libDir})
		if c.Package.SpeclibHash == "" {
			t.Fatalf("expected non-empty SpeclibHash in certificate")
		}
		certPath := filepath.Join(dir, "s.cert.json")
		writeCert(certPath, c)

		// Omitting -speclib must fail.
		userSpeclib = ""
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert with omitted abs -speclib returned 0, want non-zero")
		}
		// Matching -speclib must succeed.
		userSpeclib = libDir
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc != 0 {
			t.Errorf("recheckCert with matching abs -speclib returned %d, want 0", rc)
		}
		// Mutating .spec inside -speclib must fail.
		if err := os.WriteFile(filepath.Join(libDir, "mylib", "x.spec"), []byte("pure func helper(a int) int { return a + 1 }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		userSpeclib = libDir
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert after mutating abs -speclib content returned 0, want non-zero")
		}
	})

	t.Run("rel_speclib_detects_modified_content", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath, libDir := makeCase(t, dir)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(cwd)

		relLib := "mylibdir"
		userSpeclib = relLib
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "s.vpr")
		if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		c := emitCert("silicon", gnoPath, target, "", "gno.land/p/s", false, false, []string{gnoPath}, tr, vpr, []string{"-speclib=" + relLib})
		if c.Package.SpeclibHash == "" {
			t.Fatalf("expected non-empty SpeclibHash for relative -speclib")
		}
		certPath := filepath.Join(dir, "s.cert.json")
		writeCert(certPath, c)

		// Unmodified relative -speclib (auto-loaded from cert) must succeed.
		userSpeclib = ""
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc != 0 {
			t.Errorf("recheckCert with unmodified relative -speclib returned %d, want 0", rc)
		}
		// Editing the relative -speclib file on disk must be caught by SpeclibHash.
		if err := os.WriteFile(filepath.Join(libDir, "mylib", "x.spec"), []byte("assume func Evil() int\nensures false\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		userSpeclib = ""
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert after mutating relative -speclib content returned 0, want non-zero")
		}
	})

	t.Run("cert_without_speclib_rejects_added_speclib", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "plain.gno")
		if err := os.WriteFile(gnoPath, []byte("package p\n\n// @ ensures res0 == x\nfunc F(x int) int { return x }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		userSpeclib = ""
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "plain.vpr")
		if err := os.WriteFile(target, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		c := emitCert("silicon", gnoPath, target, "", "gno.land/p/p", false, false, []string{gnoPath}, tr, vpr, nil)
		certPath := filepath.Join(dir, "plain.cert.json")
		writeCert(certPath, c)

		extraLib := t.TempDir()
		userSpeclib = extraLib
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert on cert without -speclib accepted extra -speclib")
		}
	})
}
