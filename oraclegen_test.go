package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const ogenFixture = `package bank

type Acct struct {
	bal  int64
	logs []int64
}

// @ requires n >= 0 && n < 100
// @ ensures  res0 == n + 1
func Inc(n int64) int64 { return n + 1 }

// @ requires acc(a.bal) && a.bal >= 0
// @ ensures  acc(a.bal) && a.bal == old(a.bal) + 1
func (a *Acct) Bump() { a.bal++ }

// @ requires acc(a.logs)
// @ ensures  len(old(a.logs)) == 0
func (a *Acct) Keep() {}

// @ requires Tree(a)
// @ ensures  res0 == 0
func Ghost(a *Acct) int { return 0 }

// @ requires len(xs) == 2
// @ ensures  res0 == xs[0] + xs[1]
func Sum2(xs []int64) int64 { return xs[0] + xs[1] }

// @ requires m != nil
func NoEnsures(m map[string]int) {}

// @ ensures res0 == 1
func unexported() int { return 1 }

// @ pure
// @ ensures result == a.bal
func (a *Acct) Bal() int64 { return a.bal }

func (a *Acct) Take() int64 { a.bal--; return a.bal }

func counter() int { return 0 }

// @ ensures res0 == a.Take() + 1
func (a *Acct) Peek() int64 { return a.bal }

// @ ensures res0 == counter()
func Count() int { return 0 }

// @ ensures res0 == a.Bal()
func (a *Acct) Read() int64 { return a.bal }
`

func TestOracleGenClassifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bank.gno")
	if err := os.WriteFile(path, []byte(ogenFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := oracleGenerate(path, []byte(ogenFixture))
	if err != nil {
		t.Fatal(err)
	}
	sum := ogenSummary(res)
	for _, want := range []string{
		"expressed 5 contracts, skipped 5",
		"Acct.Peek: ensures `res0 == a.Take() + 1`: calls a non-pure function a.Take",
		"Count: ensures `res0 == counter()`: calls a non-pure function counter",
		"Acct.Keep: ensures `len(old(a.logs)) == 0`: old over heap",
		"Ghost: requires `Tree(a)`: names Tree, a ghost or unknown name",
		"NoEnsures: no ensures clause to check",
	} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary lacks %q:\n%s", want, sum)
		}
	}
	for _, want := range []string{
		"func TestGnoproveOracle_Inc(t *testing.T)",
		"if !(n >= 0 && n < 100) {",
		"gnoproveOracleOld0 := a.bal",
		"if !(a.bal == gnoproveOracleOld0+1) {",
		"[]int64{int64(0), int64(0)}", // the length its requires asks for
		"t.Errorf(",
		"if !(res0 == a.Bal()) {", // a pure method may be called
	} {
		if !strings.Contains(res.src, want) {
			t.Errorf("generated test lacks %q:\n%s", want, res.src)
		}
	}
	if strings.Contains(res.src, "unexported") || strings.Contains(res.src, "acc(") ||
		strings.Contains(res.src, "Take()") || strings.Contains(res.src, "counter()") {
		t.Errorf("unexported function or permission restated:\n%s", res.src)
	}
}

// The generator restates each errors.New premise in the translator's text.
func TestOracleGenRestatesNotNil(t *testing.T) {
	src := "package e\n\nimport \"errors\"\n\nvar (\n\tErrA = errors.New(\"a\")\n\terrB, n = errors.New(\"b\"), 1\n\tC = 2\n)\n"
	path := filepath.Join(t.TempDir(), "e.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := oracleGenerate(path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{notNilPremise("ErrA"), notNilPremise("errB")}; !slices.Equal(res.premises, want) {
		t.Errorf("premises %q, want %q", res.premises, want)
	}
	for _, want := range []string{"// " + notNilPremise("ErrA") + "\n\tif ErrA == nil {", "if errB == nil {"} {
		if !strings.Contains(res.src, want) {
			t.Errorf("generated test lacks %q:\n%s", want, res.src)
		}
	}
	if strings.Contains(res.src, "C == nil") || strings.Contains(res.src, "n == nil") {
		t.Errorf("a non-errors.New variable restated:\n%s", res.src)
	}
}
