package main

import (
	"strings"
	"testing"
)

func TestHumanizeViper(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   "[0] Postcondition of Withdraw might not hold. Assertion globals().glob_total >= 0 might not hold. (vault.vpr@2.11--2.36)",
			want: "[0] Postcondition of Withdraw might not hold. Assertion total >= 0 might not hold.",
		},
		{
			in:   "[0] Assert might fail. Assertion inI64(balance + amount) might not hold. (ovf.vpr@18.3)",
			want: "[0] Assert might fail. Assertion int64 bounds(balance + amount) might not hold.",
		},
		{
			in:   "[0] Assert might fail. Assertion inU64(a - b) might not hold. (ovf.vpr@18.3)",
			want: "[0] Assert might fail. Assertion uint64 bounds(a - b) might not hold.",
		},
		{
			in:   "[0] Postcondition of Add might not hold. Assertion res0 == x_l + 1 might not hold. (add.vpr@10.3)",
			want: "[0] Postcondition of Add might not hold. Assertion result == x + 1 might not hold.",
		},
		{
			in:   "[0] Assignment might fail. There might be insufficient permission to access v.Vault_balance. (v.vpr@9.3)",
			want: "[0] Assignment might fail. There might be insufficient permission to access v.balance.",
		},
		{
			in:   "[0] Postcondition of Remove might not hold. Assertion |m.map_Str_Int| == 0 && s.slice_len == 0 might not hold. (m.vpr@8.3)",
			want: "[0] Postcondition of Remove might not hold. Assertion len(m) == 0 && len(s) == 0 might not hold.",
		},
		{
			in:   "[0] Assert might fail. Assertion acc_c.ptr_Int >= 0 might not hold. (a.vpr@5.3)",
			want: "[0] Assert might fail. Assertion acc >= 0 might not hold.",
		},
	}
	for _, tc := range cases {
		if got := humanizeViper(tc.in); got != tc.want {
			t.Errorf("humanizeViper(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
		}
	}
}

func TestOverflowDiagnosticHint(t *testing.T) {
	vpr := "method Deposit(a: Int, b: Int) returns (res0: Int)\n{\n  assert inI64(a + b) // overflow\n  res0 := a + b\n}\n"
	d := parseBackendError("vault.gno", vpr, "[0] Assert might fail. Assertion inI64(a + b) might not hold. (vault.vpr@3.3)", "  where: a = 9223372036854775807, b = 1", map[string]int{"Deposit": 10})
	if !strings.Contains(d.Message, "int64 bounds(a + b)") {
		t.Errorf("expected humanized message, got %q", d.Message)
	}
	if strings.Contains(d.Message, ".vpr@") {
		t.Errorf("expected .vpr@ stripped from humanized message, got %q", d.Message)
	}
	if !strings.Contains(d.Hint, "overflow") {
		t.Errorf("expected overflow hint, got %q", d.Hint)
	}
}
