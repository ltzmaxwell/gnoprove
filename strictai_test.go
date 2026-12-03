package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictAIRejectsEscapeHatches(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		partial  bool
		wantRule string
	}{
		{
			name: "raw line directive",
			src: `package p
// @raw ensures true
func F() {}
`,
			wantRule: "no_raw_viper",
		},
		{
			name: "raw spaced directive",
			src: `package p
// @ raw ensures true
func F() {}
`,
			wantRule: "no_raw_viper",
		},
		{
			name: "raw ghost block",
			src: `package p
/*@raw
domain Fake { axiom { false } }
@*/
func F() {}
`,
			wantRule: "no_raw_viper",
		},
		{
			name: "body assume",
			src: `package p
func F(x int) int {
	// @ assume x > 0
	return x
}
`,
			wantRule: "no_body_assume",
		},
		{
			name: "body inhale",
			src: `package p
func F() {
	// @ inhale true
}
`,
			wantRule: "no_body_assume",
		},
		{
			name: "local assume func",
			src: `package p
/*@
assume func fake() int
  ensures result == 42
@*/
func F() {}
`,
			wantRule: "no_local_assume_func",
		},
		{
			name: "partial disallowed",
			src: `package p
func F() {}
`,
			partial:  true,
			wantRule: "no_partial",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "p.gno")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			viols := checkStrictAI([]string{p}, nil, tc.partial)
			found := false
			for _, v := range viols {
				if v.Rule == tc.wantRule {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("want rule %q, got violations: %+v", tc.wantRule, viols)
			}
		})
	}
}

func TestStrictAIAllowsCleanGnoSpec(t *testing.T) {
	src := `// @ invariant total >= 0
package vault

var total int

// @ requires amount >= 0
// @ ensures total == old(total) + amount
func Deposit(amount int) {
	total = total + amount
}
`
	p := filepath.Join(t.TempDir(), "vault.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	if viols := checkStrictAI([]string{p}, tr, false); len(viols) > 0 {
		t.Errorf("clean spec rejected by -strict-ai: %+v", viols)
	}
	if !strings.Contains(vpr, "method Deposit(") {
		t.Errorf("expected Deposit method in Viper output")
	}
}
