package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadsAllSugarAndForIndexLoopFraming(t *testing.T) {
	src := `package p

//@ preserves readsAll(xs)
//@ ensures   result >= 0
func SumIndexed(xs []int64) int64 {
	var total int64 = 0
	//@ invariant 0 <= i && i <= len(xs)
	//@ invariant total >= 0 && total <= 9223372036854775807
	for i := 0; i < len(xs); i++ {
		v := xs[i]
		if v < 0 || v > 9223372036854775807-total {
			panic("bad")
		}
		total += v
	}
	return total
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "acc(xs.slice_arr, 1/2)") {
		t.Fatalf("readsAll(xs) should expand to 1/2 slice header + elements:\n%s", vpr)
	}
	if !strings.Contains(vpr, ":= perm(xs.slice_arr)") {
		t.Fatalf("indexed for i < len(xs) loop should auto-carry slice framing:\n%s", vpr)
	}
}

func TestAutoFoldCarriesReceiverFieldIntoLoop(t *testing.T) {
	src := `package vaultbatch

const maxInt64 = 9223372036854775807

type Vault struct {
	balance int64
}

//@ invariant Vault(v): v.balance >= 0

//@ preserves readsAll(amounts)
func (v *Vault) DepositBatch(amounts []int64) {
	//@ invariant v.balance >= 0 && v.balance <= maxInt64
	for _, amt := range amounts {
		if amt < 0 || amt > maxInt64-v.balance {
			panic("bad")
		}
		v.balance += amt
	}
}
`
	f := filepath.Join(t.TempDir(), "vault.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	prev := autoFold
	autoFold = true
	defer func() { autoFold = prev }()

	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "invariant acc(v.Vault_balance)") {
		t.Fatalf("expected -auto-fold to carry acc(v.Vault_balance) into loop:\n%s", vpr)
	}
}

func TestMultiArgPermissionSugar(t *testing.T) {
	head := `package p

type Pair struct {
	a int
	b int
	c int
}

`
	rows := []struct {
		name  string
		sugar string
		old   string
		sig   string
	}{
		{
			name:  "owns multi-field",
			sugar: "// @ requires owns(p.a, p.b, p.c)\n// @ ensures  owns(p.a, p.b, p.c)\n",
			old:   "// @ requires acc(p.a) && acc(p.b) && acc(p.c)\n// @ ensures  acc(p.a) && acc(p.b) && acc(p.c)\n",
			sig:   "F(p *Pair)",
		},
		{
			name:  "reads default share multi-field",
			sugar: "// @ preserves reads(p.a, p.b)\n",
			old:   "// @ preserves acc(p.a, 1/2) && acc(p.b, 1/2)\n",
			sig:   "F(p *Pair)",
		},
		{
			name:  "reads explicit share multi-field",
			sugar: "// @ preserves p != nil ==> reads(p.a, p.b, p.c, 1/4)\n",
			old:   "// @ preserves p != nil ==> acc(p.a, 1/4) && acc(p.b, 1/4) && acc(p.c, 1/4)\n",
			sig:   "F(p *Pair)",
		},
		{
			name:  "reads wildcard multi-field",
			sugar: "// @ preserves reads(p.a, p.b, wildcard)\n",
			old:   "// @ preserves acc(p.a, wildcard) && acc(p.b, wildcard)\n",
			sig:   "F(p *Pair)",
		},
		{
			name:  "ownsAll multi-slice",
			sugar: "// @ preserves ownsAll(xs, ys)\n",
			old:   "// @ preserves accAll(xs) && accAll(ys)\n",
			sig:   "F(xs, ys []int)",
		},
		{
			name:  "readsAll multi-slice with share",
			sugar: "// @ preserves readsAll(xs, ys, 1/4)\n",
			old:   "// @ preserves accAll(xs, 1/4) && accAll(ys, 1/4)\n",
			sig:   "F(xs, ys []int)",
		},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			got, refused := translateSrc(t, head+r.sugar+"func "+r.sig+" {}\n")
			if len(refused) > 0 {
				t.Fatalf("sugar refused: %v", refused)
			}
			if faults := selfCheck(got); len(faults) > 0 {
				t.Fatalf("selfCheck faults: %v", faults)
			}
			want, refused := translateSrc(t, head+r.old+"func "+r.sig+" {}\n")
			if len(refused) > 0 {
				t.Fatalf("old refused: %v", refused)
			}
			if got != want {
				t.Errorf("Viper mismatch:\n%s", firstDiff(want, got))
			}
		})
	}
}

func TestWholeStructPermissionSugar(t *testing.T) {
	t.Run("plain multi-field struct and nested ADT pointer", func(t *testing.T) {
		head := `package p

type Ledger struct {
	supply int
	fee    int
	paused bool
}

type Token struct {
	ledger *Ledger
	name   string
}

`
		sugar := head + `// @ ensures result != nil && owns(*result)
func NewLedger() *Ledger { return &Ledger{} }

// @ preserves tok.ledger != nil && reads(*tok.ledger, 1/4)
// @ ensures   result == tok.ledger.supply
func (tok Token) Supply() int { return tok.ledger.supply }
`
		old := head + `// @ ensures result != nil && acc(result.supply) && acc(result.fee) && acc(result.paused)
func NewLedger() *Ledger { return &Ledger{} }

// @ preserves tok.ledger != nil && acc(tok.ledger.supply, 1/4) && acc(tok.ledger.fee, 1/4) && acc(tok.ledger.paused, 1/4)
// @ ensures   result == tok.ledger.supply
func (tok Token) Supply() int { return tok.ledger.supply }
`
		got, refused := translateSrc(t, sugar)
		if len(refused) > 0 {
			t.Fatalf("sugar refused: %v", refused)
		}
		if faults := selfCheck(got); len(faults) > 0 {
			t.Fatalf("selfCheck faults: %v", faults)
		}
		want, refused := translateSrc(t, old)
		if len(refused) > 0 {
			t.Fatalf("old refused: %v", refused)
		}
		if got != want {
			t.Errorf("Viper mismatch:\n%s", firstDiff(want, got))
		}
	})

	t.Run("struct with slice, map, and addressed field", func(t *testing.T) {
		head := `package p

type Box struct {
	n  int
	xs []int
	m  map[string]int
}

func takeAddr(b *Box) *int { return &b.n }

`
		sugar := head + `// @ preserves b != nil && owns(*b)
func Touch(b *Box) int { return b.n + len(b.xs) + b.m["k"] }
`
		old := head + `// @ preserves b != nil && acc(b.n) && acc(b.xs) && acc(b.m)
func Touch(b *Box) int { return b.n + len(b.xs) + b.m["k"] }
`
		got, refused := translateSrc(t, sugar)
		if len(refused) > 0 {
			t.Fatalf("sugar refused: %v", refused)
		}
		if faults := selfCheck(got); len(faults) > 0 {
			t.Fatalf("selfCheck faults: %v", faults)
		}
		want, refused := translateSrc(t, old)
		if len(refused) > 0 {
			t.Fatalf("old refused: %v", refused)
		}
		if got != want {
			t.Errorf("Viper mismatch:\n%s", firstDiff(want, got))
		}
	})

	t.Run("caller infers all struct fields through callee owns(*p)", func(t *testing.T) {
		src := `package p

type Counter struct {
	n int
	m int
}

// @ preserves owns(*c)
func reset(c *Counter) {
	c.n = 0
	c.m = 0
}

// @ ensures result == 0
func Clear(c *Counter) int {
	reset(c)
	return c.n + c.m
}
`
		vpr, refused := translateSrc(t, src)
		if len(refused) > 0 {
			t.Fatalf("refused: %v", refused)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck faults: %v", faults)
		}
		idx := strings.Index(vpr, "method Clear(")
		if idx < 0 {
			t.Fatalf("missing Clear:\n%s", vpr)
		}
		sub := vpr[idx:]
		for _, want := range []string{"acc(c.Counter_n)", "acc(c.Counter_m)"} {
			if !strings.Contains(sub, want) {
				t.Errorf("Clear should infer %s from callee owns(*c):\n%s", want, sub)
			}
		}
	})
}

func TestGhostDeclPreservesOrdering(t *testing.T) {
	src := `package p

type S struct {
	x int
	y int
}

/*@
assume func helper(s *S) int
  preserves s != nil && reads(*s, 1/4)
  requires  s.x >= 0
  ensures   result == s.x + s.y
@*/

// @ preserves s != nil && reads(*s, 1/4)
// @ requires  s.x >= 0
// @ ensures   result == s.x + s.y
func Call(s *S) int {
	return helper(s)
}
`
	vpr, refused := translateSrc(t, src)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v\n%s", faults, vpr)
	}
	// Every requires of helper must appear before every ensures of helper.
	idx := strings.Index(vpr, "method helper(")
	if idx < 0 {
		t.Fatalf("missing helper method:\n%s", vpr)
	}
	sub := vpr[idx:]
	if end := strings.Index(sub, "\nmethod "); end > 0 {
		sub = sub[:end]
	}
	lastReq := strings.LastIndex(sub, "requires ")
	firstEns := strings.Index(sub, "ensures ")
	if lastReq < 0 || firstEns < 0 || lastReq > firstEns {
		t.Errorf("expected all requires before ensures in helper:\n%s", sub)
	}
}

func TestPermissionSugarSoundnessAndRefusals(t *testing.T) {
	t.Run("bad arity and share placement refused", func(t *testing.T) {
		head := "package p\ntype S struct{ a, b int }\n"
		cases := []struct{ clause, want string }{
			{"requires owns(s.a, 1/2)", "owns grants full permission and takes no share"},
			{"requires reads(1/4)", "reads needs a location before the share"},
			{"requires reads(s.a, 1/4, s.b)", "reads share must be the last argument"},
			{"requires owns()", "owns takes at least one location"},
		}
		for _, c := range cases {
			_, refused := translateSrc(t, head+"// @ "+c.clause+"\nfunc f(s *S) {}\n")
			if !strings.Contains(strings.Join(refused, "\n"), c.want) {
				t.Errorf("%s: want refusal containing %q, got %v", c.clause, c.want, refused)
			}
		}
	})

	t.Run("empty struct refused for acc(*e)", func(t *testing.T) {
		src := "package p\ntype Empty struct{}\n// @ requires owns(*e)\nfunc f(e *Empty) {}\n"
		_, refused := translateSrc(t, src)
		if !strings.Contains(strings.Join(refused, "\n"), "has no declared heap fields") {
			t.Errorf("expected refusal for empty struct *e, got %v", refused)
		}
	})

	t.Run("double grant via owns(*a) && owns(a.x) refused", func(t *testing.T) {
		src := "package p\ntype S struct{ x, y int }\n// @ requires owns(*a) && owns(a.x)\n// @ ensures owns(*a)\nfunc F(a *S) {}\n"
		_, refused := translateSrc(t, src)
		if len(refused) == 0 {
			t.Fatalf("expected double-grant refusal for owns(*a) && owns(a.x)")
		}
	})

	t.Run("preserves owns(*a, *b) emits separation premise", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "sep.gno")
		src := "package p\ntype S struct{ x, y int }\n// @ preserves owns(*a, *b)\nfunc Swap(a, b *S) { a.x, b.x = b.x, a.x }\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected errs: %v", tr.errs)
		}
		got := strings.Join(tr.premises, "\n")
		if !strings.Contains(got, "separation: a != b assumed by Swap") && !strings.Contains(got, "separation: b != a assumed by Swap") {
			t.Errorf("expected separation premise for preserves owns(*a, *b), got:\n%s", got)
		}
	})

	t.Run("sidecar preserves owns(a.x, b.x) emits separation premise", func(t *testing.T) {
		dir := t.TempDir()
		tp := filepath.Join(dir, "sep.gno")
		sp := filepath.Join(dir, "sep.spec.gno")
		if err := os.WriteFile(tp, []byte("package p\ntype S struct{ x int }\nfunc Swap(a, b *S) { a.x, b.x = b.x, a.x }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sp, []byte("package p\n// @ preserves owns(a.x, b.x)\nfunc Swap(a, b *S)\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		orig := sidecarSpecFlag
		sidecarSpecFlag = sp
		defer func() { sidecarSpecFlag = orig }()
		_, tr, err := translatePackage([]string{tp}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected errs: %v", tr.errs)
		}
		got := strings.Join(tr.premises, "\n")
		if !strings.Contains(got, "separation: a != b assumed by Swap") && !strings.Contains(got, "separation: b != a assumed by Swap") {
			t.Errorf("expected separation premise for sidecar preserves owns(a.x, b.x), got:\n%s", got)
		}
	})
}
