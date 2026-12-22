package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// docs/false-proofs.md must show exactly the rows of fp/LIST, so the public
// ledger cannot call a case closed that the re-run list keeps open.
func TestFalseProofListInLedger(t *testing.T) {
	const path = "docs/false-proofs.md"
	const begin, end = "<!-- fp-list:begin -->\n", "<!-- fp-list:end -->"
	list, err := os.ReadFile("fp/LIST")
	if err != nil {
		t.Fatal(err)
	}
	var rows strings.Builder
	open, total := 0, 0
	for _, line := range strings.Split(string(list), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.SplitN(line, " ", 7)
		if len(f) < 7 {
			t.Fatalf("fp/LIST: short row %q", line)
		}
		total++
		status := "Closed"
		if f[2] == "open" {
			open++
			status = "**Open**"
		}
		fmt.Fprintf(&rows, "| [`%s`](../fp/%s) | %s | `%s` | %s |\n", f[0], f[0], status, f[3], strings.ReplaceAll(f[6], "|", `\|`))
	}
	want := fmt.Sprintf("**%d of %d closed, %d open.**\n\n| Case | Status | Prover says | Note |\n| --- | --- | --- | --- |\n%s", total-open, total, open, rows.String())
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	i, j := strings.Index(doc, begin), strings.Index(doc, end)
	if i < 0 || j < i {
		t.Fatalf("%s has no fp-list markers", path)
	}
	i += len(begin)
	if doc[i:j] == want {
		return
	}
	if !*update {
		t.Fatalf("%s differs from fp/LIST; run go test -run TestFalseProofListInLedger -update .", path)
	}
	if err := os.WriteFile(path, []byte(doc[:i]+want+doc[j:]), 0o644); err != nil {
		t.Fatal(err)
	}
}
