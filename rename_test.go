package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	reTypeDecl = regexp.MustCompile(`(?m)^(?:type |\t)([A-Za-z][A-Za-z0-9]*) (?:struct|interface|func|map|\[|\*|[a-z.A-Z]+$)`)
	reAnonHash = regexp.MustCompile(`anon[0-9a-f]{16}`)
	reTempPath = regexp.MustCompile(`/\S*/`)
	rePathWord = regexp.MustCompile(`"[^"\n]*"|[\pL_][\pL\d_]*(?:\.[\pL_][\pL\d_]*)*`)
)

// TestTypeNameWithUnderscore renames every type T of the ledger's examples to
// T_q: a type's name is spelled with its `_` doubled in the generated file, and
// a place that spells it otherwise misses the type's methods or fields, so the
// translation of the renamed example must be the same but for the name.
func TestTypeNameWithUnderscore(t *testing.T) {
	// Text that names the generated file's own words, or a type called t, cannot follow.
	raw := []string{"blank_after_a_dot", "blank_before_a_bracket", "share_that_reads_a_field", "type_named_old", "type_rule_pointer_handed_out"}
	// An oddly written receiver refuses the whole file.
	raw = append(raw, "receiver_in_brackets", "receiver_in_brackets_library", "receiver_by_a_second_name", "receiver_name_finds_another")
	files, _ := filepath.Glob("fp/*/witness.gno")
	realms, _ := filepath.Glob("fp/*/realms/witness.gno")
	tried := 0
	for _, f := range append(files, realms...) {
		name := strings.Split(filepath.ToSlash(f), "/")[1]
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		own := map[string]bool{}
		for _, m := range reTypeDecl.FindAllStringSubmatch(src, -1) {
			own[m[1]] = strings.Contains(src, "type "+m[1]+" ")
		}
		renamed := rePathWord.ReplaceAllStringFunc(src, func(w string) string {
			parts := strings.Split(w, ".")
			for i, p := range parts {
				if own[p] && (i != 1 || !strings.Contains(src, "/"+parts[0]+`"`)) {
					parts[i] = p + "_q"
				}
			}
			return strings.Join(parts, ".")
		})
		if renamed == src || slices.Contains(raw, name) {
			continue
		}
		tried++
		run := func(src string) (string, []string) {
			if !slices.Contains(realms, f) {
				return translateSrc(t, src)
			}
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(filepath.Dir(f))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "witness.gno"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr := realmRunAt(t, dir, "witness.gno")
			return vpr, tr.errs
		}
		// Lists sorted by name may come in another order, so a line is
		// compared as its sorted letters, and lines as a set.
		norm := func(vpr string, errs []string) []string {
			lines := strings.Split(vpr+"\n"+strings.Join(errs, "\n"), "\n")
			for i, l := range lines {
				l = reTempPath.ReplaceAllString(l, "")
				l = reAnonHash.ReplaceAllString(l, "anon") // hashed from its field names
				for n := range own {
					l = strings.ReplaceAll(strings.ReplaceAll(l, n+"__q", n), n+"_q", n)
				}
				rs := []rune(l)
				slices.Sort(rs)
				lines[i] = string(rs)
			}
			slices.Sort(lines)
			return lines
		}
		if a, b := norm(run(src)), norm(run(renamed)); !slices.Equal(a, b) {
			t.Errorf("%s: another translation once its types are renamed", f)
		}
	}
	if tried < 100 {
		t.Errorf("only %d examples declare a type", tried)
	}
}
