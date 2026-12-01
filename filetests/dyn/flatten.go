package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// entry is one EXPOSED item: its witness head (a root name plus field and
// index steps) and the reason gnoprove gives for it.
type entry struct {
	realm  string
	head   string
	name   string
	reason string
}

// flattenScenario writes one flat realm file per package of the scenario,
// plus each filetest as its own realm, because -realms reads a flat dir.
func flattenScenario(sc scenario, mods map[string]string) (string, map[string]string, error) {
	if len(mods) == 0 {
		return "", nil, fmt.Errorf("no gnomod.toml under %s", sc.root)
	}
	dir, err := os.MkdirTemp("", "dyn-flat-")
	if err != nil {
		return "", nil, err
	}
	names := make([]string, 0, len(mods))
	for mod := range mods {
		names = append(names, mod)
	}
	sort.Strings(names)
	for _, mod := range names {
		dst := filepath.Join(dir, flatName(mod)+".gno")
		if err := mergePackage(mod, mods[mod], dst); err != nil {
			return "", nil, err
		}
	}
	b, err := os.ReadFile(sc.file)
	if err != nil {
		return "", nil, err
	}
	rel, _ := filepath.Rel(sc.root, sc.file)
	if err := os.WriteFile(filepath.Join(dir, flatName(rel)+".gno"), b, 0o644); err != nil {
		return "", nil, err
	}
	return dir, mods, nil
}

func isZFile(name string) bool {
	return strings.HasPrefix(name, "z_") && strings.HasSuffix(name, "_filetest.gno")
}

func flatName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0 && r < 128 && (r == 46 || r == 45 || r == 95 || (r >= 48 && r <= 57) || (r >= 65 && r <= 90) || (r >= 97 && r <= 122)) {
			b.WriteRune(r)
		} else {
			b.WriteByte(95)
		}
	}
	return b.String()
}

// mergePackage joins every source file of a package into one realm file.
func mergePackage(mod, dir, dst string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var pkg string
	var body, imports []string
	seen := map[string]bool{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".gno") || isZFile(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		text := string(b)
		if own := pkgPathOf(text); own != "" && own != mod {
			continue
		}
		lines := strings.Split(text, "\n")
		inImp := false
		for _, l := range lines {
			s := strings.TrimSpace(l)
			if strings.HasPrefix(s, "// PKGPATH:") {
				continue
			}
			if strings.HasPrefix(s, "package ") {
				pkg = strings.TrimSpace(strings.TrimPrefix(s, "package "))
				continue
			}
			if inImp {
				if s == ")" {
					inImp = false
					continue
				}
				if s != "" && !seen[s] {
					seen[s] = true
					imports = append(imports, s)
				}
				continue
			}
			if s == "import (" {
				inImp = true
				continue
			}
			if strings.HasPrefix(s, "import ") {
				spec := strings.TrimSpace(strings.TrimPrefix(s, "import "))
				if !seen[spec] {
					seen[spec] = true
					imports = append(imports, spec)
				}
				continue
			}
			body = append(body, l)
		}
	}
	if pkg == "" {
		return fmt.Errorf("%s: no package clause", dir)
	}
	var b strings.Builder
	b.WriteString("// PKGPATH: " + mod + "\n")
	b.WriteString("package " + pkg + "\n\n")
	if len(imports) > 0 {
		b.WriteString("import (\n")
		for _, im := range imports {
			b.WriteString("\t" + im + "\n")
		}
		b.WriteString(")\n\n")
	}
	b.WriteString(strings.Join(body, "\n"))
	return os.WriteFile(dst, []byte(b.String()), 0o644)
}

func pkgPathOf(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "// PKGPATH:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// staticEntries runs gnoprove -realms -exposed-only once on the flat dir and
// parses the EXPOSED lines. done says whether a realm's analysis finished;
// untranslated names a realm gnoprove could not translate at all, with why.
func staticEntries(bin, flat, gnoRoot string) ([]entry, map[string]bool, map[string]string, string, error) {
	cmd := exec.Command(bin, "-exposed-only", "-realms", flat)
	cmd.Env = append(os.Environ(), "GNOROOT="+gnoRoot)
	out, err := cmd.CombinedOutput()
	es, done, untranslated := parseExposed(string(out))
	return es, done, untranslated, string(out), err
}

func parseExposed(s string) ([]entry, map[string]bool, map[string]string) {
	var out []entry
	done := map[string]bool{}
	untranslated := map[string]string{}
	realm := ""
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "== realm ") {
			f := strings.Fields(line)
			if len(f) >= 3 {
				realm = f[2]
				done[realm] = true
			}
			continue
		}
		if realm != "" && strings.HasPrefix(line, "UNTRANSLATED ") {
			done[realm] = false
			untranslated[realm] = strings.TrimSpace(strings.TrimPrefix(line, "UNTRANSLATED "+realm+":"))
			continue
		}
		if realm != "" && (strings.Contains(line, "unsupported:") || strings.Contains(line, " not found:") ||
			strings.Contains(line, "INTERNAL:") || strings.Contains(line, "type-check error")) {
			done[realm] = false
			untranslated[realm] = line
			continue
		}
		i := strings.Index(line, "EXPOSED (")
		if i < 0 {
			continue
		}
		j := strings.Index(line, "): ")
		if j < 0 {
			continue
		}
		for _, e := range strings.Split(line[j+3:], "; ") {
			e = strings.TrimSpace(e)
			k := strings.Index(e, " (")
			if k <= 0 || !strings.HasSuffix(e, ")") {
				continue
			}
			head := e[:k]
			out = append(out, entry{realm: realm, head: head, name: witnessName(head), reason: e[k+2 : len(e)-1]})
		}
	}
	return out, done, untranslated
}

func witnessName(head string) string {
	i := strings.IndexAny(head, ".[")
	if i < 0 {
		return head
	}
	return head[:i]
}

// scenarioMods keeps the modules the filetest actually imports, transitively:
// a shared fixture tree holds several unrelated pairs.
func scenarioMods(sc scenario, all map[string]string) map[string]string {
	sel := map[string]string{}
	queue := importsOfFile(sc.file)
	for len(queue) > 0 {
		mod := queue[0]
		queue = queue[1:]
		dir, ok := all[mod]
		if !ok {
			continue
		}
		if _, dup := sel[mod]; dup {
			continue
		}
		sel[mod] = dir
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".gno") || isZFile(e.Name()) {
				continue
			}
			queue = append(queue, importsOfFile(filepath.Join(dir, e.Name()))...)
		}
	}
	if len(sel) == 0 {
		return all
	}
	return sel
}

func importsOfFile(p string) []string {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []string
	inImp := false
	for _, line := range strings.Split(string(b), "\n") {
		s := strings.TrimSpace(line)
		if inImp {
			if s == ")" {
				inImp = false
				continue
			}
			addImport(s, &out)
			continue
		}
		if s == "import (" {
			inImp = true
			continue
		}
		if strings.HasPrefix(s, "import ") {
			addImport(strings.TrimSpace(strings.TrimPrefix(s, "import ")), &out)
		}
	}
	return out
}

func addImport(s string, out *[]string) {
	quote := byte(34)
	i := strings.IndexByte(s, quote)
	j := strings.LastIndexByte(s, quote)
	if i >= 0 && j > i {
		*out = append(*out, s[i+1:j])
	}
}
