package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const untestedList = "oracle/UNTESTED"

// allowReasons reads oracle/ALLOW: `<premise> -- <why no VM test can state it>`.
func allowReasons(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile("oracle/ALLOW")
	if err != nil {
		t.Fatal(err)
	}
	allow := map[string]bool{}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		premise, why, ok := strings.Cut(line, " -- ")
		if !ok || strings.TrimSpace(premise) == "" || strings.TrimSpace(why) == "" {
			t.Errorf("oracle/ALLOW:%d: not `<premise> -- <why>`: %s", i+1, line)
			continue
		}
		allow[strings.TrimSpace(premise)] = true
	}
	return allow
}

// untestedSources are the shipped certificates and the excerpts and examples.
// A file the prover would refuse whole still counts its premises.
func untestedSources(t *testing.T) (certs, sources []string) {
	t.Helper()
	certs, err := filepath.Glob("testdata/certs/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"corpus", "examples"} {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			p = filepath.ToSlash(p)
			switch {
			case root == "corpus" && strings.HasSuffix(p, ".cert.json"):
				certs = append(certs, p)
			case !strings.HasSuffix(p, ".gno"):
			case root == "examples" && filepath.Dir(p) == "examples",
				strings.HasPrefix(p, "corpus/gno.land/") && !strings.Contains(p, "/whole/"):
				sources = append(sources, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return certs, sources
}

// TestUntestedPremises holds every assumption no oracle runs to one of two
// lists: oracle/ALLOW says why no test can state it, and oracle/UNTESTED is
// the backlog nobody has explained. A new one fails; so does a stale line.
func TestUntestedPremises(t *testing.T) {
	requireCorpus(t)
	allow := allowReasons(t)
	used := map[string]bool{}
	var got []string
	add := func(src string, premises []string) {
		for _, p := range premises {
			if allow[p] {
				used[p] = true
			} else {
				got = append(got, src+": "+p)
			}
		}
	}
	certs, sources := untestedSources(t)
	for _, c := range certs {
		data, err := os.ReadFile(c)
		if err != nil {
			t.Fatal(err)
		}
		var doc cert
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		add(c, doc.Result.Premises)
	}
	for _, f := range sources {
		res := cachedTranslate("", f)
		if res.err != nil {
			t.Logf("%s: no premises: %v", f, res.err)
			continue
		}
		add(f, res.untested)
	}
	for p := range allow {
		if !used[p] {
			t.Errorf("oracle/ALLOW: stale, nothing assumes it: %s", p)
		}
	}
	slices.Sort(got)
	got = slices.Compact(got)
	t.Logf("%d certificates, %d files: %d allowlisted, %d unexplained", len(certs), len(sources), len(used), len(got))

	const head = "# Assumptions no test runs and oracle/ALLOW does not explain, one per line.\n" +
		"# A backlog: give one an oracle or an ALLOW reason, then rewrite this file with\n" +
		"#   go test -tags corpus -run TestUntestedPremises . -update\n"
	if *update {
		if err := os.WriteFile(untestedList, []byte(head+strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(untestedList)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			want = append(want, line)
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("NEW unexplained assumption: %s", g)
		}
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("%s: stale, nothing assumes it any more: %s", untestedList, w)
		}
	}
}
