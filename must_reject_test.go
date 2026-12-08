package main

import (
	"os"
	"path/filepath"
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
