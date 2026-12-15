//go:build ignore

// audit_tiers.go mechanically audits every sidecar .spec.gno file across
// examples/wave{1..7} and examples/gnoswap, comparing annotated functions
// against the actual unmodified target .gno packages in $GNOROOT / $GNOSWAP.
//
// Usage:
//   GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap go run scripts/audit_tiers.go
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type funcTier string

const (
	tierFunctional  funcTier = "functional"
	tierFramingOnly funcTier = "framing-only"
	tierEnsuresTrue funcTier = "ensures-true"
)

type fnAudit struct {
	Name    string
	Tier    funcTier
	Ensures int
	TrueCls int
	Pure    bool
}

type pkgAudit struct {
	Group       string // wave1..wave7 or gnoswap
	Name        string
	SpecFiles   []string
	TargetPath  string
	TargetFuncs int // total non-test funcs/methods in target .gno files
	TargetInits int // init() functions in target .gno files
	Annotated   int
	Functional  int
	FramingOnly int
	EnsuresTrue int
	TotalEns    int
	TrueEns     int
	HasPkgInv   bool
	HasTypeInv  bool
	PkgTier     string // Tier 1, Tier 2, Tier 3
	Funcs       []fnAudit
}

func main() {
	mdFlag := flag.Bool("md", false, "emit Markdown per-package tier tables")
	flag.Parse()
	gnoRoot := os.Getenv("GNOROOT")
	if gnoRoot == "" {
		gnoRoot = "/Users/maxwell/workbench/gno/gno"
	}
	gnoSwap := os.Getenv("GNOSWAP")
	if gnoSwap == "" {
		gnoSwap = "/Users/maxwell/workbench/gnoswap"
	}

	var waveAudits []pkgAudit
	for w := 1; w <= 7; w++ {
		tomlPath := filepath.Join("examples", fmt.Sprintf("wave%d", w), "gnoprove.toml")
		targets, err := parseTomlTargets(tomlPath, gnoRoot)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parse %s: %v\n", tomlPath, err)
			os.Exit(1)
		}
		for _, t := range targets {
			var specPaths []string
			for _, sp := range t.specs {
				specPaths = append(specPaths, filepath.Join(filepath.Dir(tomlPath), sp))
			}
			pa, err := auditPackage(fmt.Sprintf("wave%d", w), t.name, specPaths, t.path, nil)
			if err != nil {
				fmt.Fprintf(os.Stderr, "audit %s: %v\n", t.name, err)
				os.Exit(1)
			}
			waveAudits = append(waveAudits, pa)
		}
	}

	// GnoSwap modules (unmodified mainnet contracts).
	type gsSpec struct {
		name      string
		specs     []string
		target    string
		onlyFiles []string // if non-empty, count only these basenames
		skipFuncs map[string]bool
	}
	gsBase := filepath.Join(gnoSwap, "contract")
	gsModules := []gsSpec{
		{
			name:   "p/gnoswap/rbac/v1",
			specs:  []string{"examples/gnoswap/p_rbac_v1.spec.gno"},
			target: filepath.Join(gsBase, "p/gnoswap/rbac/v1"),
		},
		{
			name:   "r/gnoswap/access/v1",
			specs:  []string{"examples/gnoswap/r_access_v1.spec.gno"},
			target: filepath.Join(gsBase, "r/gnoswap/access/v1"),
		},
		{
			name:   "r/gnoswap/gov/xgns",
			specs:  []string{"examples/gnoswap/r_gov_xgns.spec.gno"},
			target: filepath.Join(gsBase, "r/gnoswap/gov/xgns"),
		},
		{
			name:      "r/gnoswap/referral/v1",
			specs:     []string{"examples/gnoswap/r_referral_v1.spec.gno"},
			target:    filepath.Join(gsBase, "r/gnoswap/referral/v1"),
			skipFuncs: map[string]bool{"Render": true},
		},
		{
			name:   "r/gnoswap/emission",
			specs:  []string{"examples/gnoswap/r_emission.spec.gno"},
			target: filepath.Join(gsBase, "r/gnoswap/emission"),
		},
		{
			name:      "p/gnoswap/gnsmath/v1 (safe_math)",
			specs:     []string{"examples/gnoswap/p_gnsmath_safe_math.spec.gno"},
			target:    filepath.Join(gsBase, "p/gnoswap/gnsmath/v1"),
			onlyFiles: []string{"safe_math.gno"},
		},
		{
			name:      "p/gnoswap/gnsmath/v1 (sqrt_price_math)",
			specs:     []string{"examples/gnoswap/p_gnsmath_sqrt_price_math.spec.gno"},
			target:    filepath.Join(gsBase, "p/gnoswap/gnsmath/v1"),
			onlyFiles: []string{"sqrt_price_math.gno"},
		},
		{
			name:      "p/gnoswap/gnsmath/v1 (swap_math)",
			specs:     []string{"examples/gnoswap/p_gnsmath_swap_math.spec.gno"},
			target:    filepath.Join(gsBase, "p/gnoswap/gnsmath/v1"),
			onlyFiles: []string{"swap_math.gno"},
		},
		{
			name:      "p/gnoswap/gnsmath/v1 (liquidity_math)",
			specs:     []string{"examples/gnoswap/p_gnsmath_liquidity_math.spec.gno"},
			target:    filepath.Join(gsBase, "p/gnoswap/gnsmath/v1"),
			onlyFiles: []string{"liquidity_math.gno"},
		},
	}

	var gsAudits []pkgAudit
	if _, err := os.Stat(gsBase); err == nil {
		for _, m := range gsModules {
			pa, err := auditPackage("gnoswap", m.name, m.specs, m.target, m.onlyFiles)
			if err != nil {
				fmt.Fprintf(os.Stderr, "audit %s: %v\n", m.name, err)
				os.Exit(1)
			}
			if len(m.skipFuncs) > 0 {
				pa.TargetFuncs -= len(m.skipFuncs)
			}
			gsAudits = append(gsAudits, pa)
		}
	}

	if *mdFlag {
		printMarkdown("Waves 1–7 (70 Upstream gnolang/gno Packages)", waveAudits)
		if len(gsAudits) > 0 {
			fmt.Println()
			printMarkdown("GnoSwap Mainnet (Viper+Z3 Sidecars)", gsAudits)
		}
		return
	}
	printSummary("WAVES 1–7 (70 Upstream gnolang/gno Packages)", waveAudits)
	if len(gsAudits) > 0 {
		fmt.Println()
		printSummary("GNOSWAP MAINNET (Viper+Z3 Sidecars)", gsAudits)
	}
}

func printMarkdown(title string, audits []pkgAudit) {
	fmt.Printf("### %s\n\n", title)
	fmt.Println("| Wave | Package | Source Funcs | Annotated | Functional | Framing-Only | `ensures true` | `ensures` Clauses | Mechanical Tier |")
	fmt.Println("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |")
	var totTgt, totAnn, totFunc, totFrame, totTrue, totEns int
	for _, pa := range audits {
		fmt.Printf("| %s | `%s` | %d | %d | %d | %d | %d | %d | **%s** |\n",
			pa.Group, pa.Name, pa.TargetFuncs, pa.Annotated,
			pa.Functional, pa.FramingOnly, pa.EnsuresTrue, pa.TotalEns, pa.PkgTier)
		totTgt += pa.TargetFuncs
		totAnn += pa.Annotated
		totFunc += pa.Functional
		totFrame += pa.FramingOnly
		totTrue += pa.EnsuresTrue
		totEns += pa.TotalEns
	}
	fmt.Printf("| **Total** | **%d packages** | **%d** | **%d** | **%d** | **%d** | **%d** | **%d** | |\n",
		len(audits), totTgt, totAnn, totFunc, totFrame, totTrue, totEns)
}

type tomlTarget struct {
	name  string
	path  string
	specs []string
}

func parseTomlTargets(path, gnoRoot string) ([]tomlTarget, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var res []tomlTarget
	var cur *tomlTarget
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == "[[target]]" {
			if cur != nil {
				res = append(res, *cur)
			}
			cur = &tomlTarget{}
			continue
		}
		if cur == nil {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "name":
			cur.name = strings.Trim(v, `"`)
		case "path":
			cur.path = strings.ReplaceAll(strings.Trim(v, `"`), "$GNOROOT", gnoRoot)
		case "spec":
			v = strings.TrimPrefix(v, "[")
			v = strings.TrimSuffix(v, "]")
			for _, part := range strings.Split(v, ",") {
				p := strings.Trim(strings.TrimSpace(part), `"`)
				if p != "" {
					cur.specs = append(cur.specs, p)
				}
			}
		}
	}
	if cur != nil {
		res = append(res, *cur)
	}
	return res, sc.Err()
}

func auditPackage(group, name string, specFiles []string, targetPath string, onlyFiles []string) (pkgAudit, error) {
	pa := pkgAudit{
		Group:      group,
		Name:       name,
		SpecFiles:  specFiles,
		TargetPath: targetPath,
	}

	// Count actual functions in target .gno files.
	tf, ti, err := countTargetFuncs(targetPath, onlyFiles)
	if err != nil {
		return pa, err
	}
	pa.TargetFuncs = tf
	pa.TargetInits = ti

	// Parse sidecar spec files.
	for _, sf := range specFiles {
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, sf, nil, parser.ParseComments)
		if err != nil {
			return pa, fmt.Errorf("parse spec %s: %w", sf, err)
		}
		// Check package / type invariants in file comments.
		for _, cg := range af.Comments {
			for _, c := range cg.List {
				cl, ok := extractSpecClause(c.Text)
				if !ok {
					continue
				}
				if strings.HasPrefix(cl, "invariant ") {
					if strings.Contains(cl, ":") {
						pa.HasTypeInv = true
					} else {
						pa.HasPkgInv = true
					}
				}
			}
		}
		for _, decl := range af.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Name == nil {
				continue
			}
			fnName := fd.Name.Name
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				fnName = typeStr(fd.Recv.List[0].Type) + "." + fnName
			}
			var ensures []string
			isPure := false
			if fd.Doc != nil {
				for _, c := range fd.Doc.List {
					cl, ok := extractSpecClause(c.Text)
					if !ok {
						continue
					}
					if cl == "pure" || strings.HasPrefix(cl, "pure ") {
						isPure = true
					}
					if strings.HasPrefix(cl, "ensures ") {
						ensures = append(ensures, strings.TrimSpace(strings.TrimPrefix(cl, "ensures ")))
					} else if strings.HasPrefix(cl, "preserves ") {
						ensures = append(ensures, strings.TrimSpace(strings.TrimPrefix(cl, "preserves ")))
					}
				}
			}
			ft, trueCls := classifyFunc(ensures, isPure)
			pa.Annotated++
			pa.TotalEns += len(ensures)
			pa.TrueEns += trueCls
			switch ft {
			case tierFunctional:
				pa.Functional++
			case tierFramingOnly:
				pa.FramingOnly++
			case tierEnsuresTrue:
				pa.EnsuresTrue++
			}
			pa.Funcs = append(pa.Funcs, fnAudit{
				Name:    fnName,
				Tier:    ft,
				Ensures: len(ensures),
				TrueCls: trueCls,
				Pure:    isPure,
			})
		}
	}

	pa.PkgTier = classifyPackage(pa)
	return pa, nil
}

func countTargetFuncs(targetPath string, onlyFiles []string) (total int, inits int, err error) {
	info, err := os.Stat(targetPath)
	if err != nil {
		return 0, 0, err
	}
	var paths []string
	if info.IsDir() {
		entries, err := os.ReadDir(targetPath)
		if err != nil {
			return 0, 0, err
		}
		allowed := map[string]bool{}
		for _, f := range onlyFiles {
			allowed[f] = true
		}
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".gno") ||
				strings.HasSuffix(n, "_test.gno") ||
				strings.HasSuffix(n, "_filetest.gno") ||
				strings.HasSuffix(n, ".spec.gno") {
				continue
			}
			if len(allowed) > 0 && !allowed[n] {
				continue
			}
			paths = append(paths, filepath.Join(targetPath, n))
		}
	} else {
		paths = []string{targetPath}
	}
	for _, p := range paths {
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return 0, 0, fmt.Errorf("parse target %s: %w", p, err)
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name == nil {
				continue
			}
			total++
			if fd.Recv == nil && fd.Name.Name == "init" {
				inits++
			}
		}
	}
	return total, inits, nil
}

func extractSpecClause(comment string) (string, bool) {
	s := strings.TrimSpace(comment)
	if !strings.HasPrefix(s, "//") {
		return "", false
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "//"))
	if !strings.HasPrefix(s, "@") {
		return "", false
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "@"))
	return s, true
}

func typeStr(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + typeStr(t.X)
	default:
		return fmt.Sprintf("%T", e)
	}
}

// splitTopLevelConjuncts splits an ensures expression on top-level `&&`
// (outside parentheses and quotes).
func splitTopLevelConjuncts(expr string) []string {
	var out []string
	depth := 0
	inStr := false
	start := 0
	for i := 0; i < len(expr); i++ {
		c := expr[i]
		if c == '"' && (i == 0 || expr[i-1] != '\\') {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '&':
			if depth == 0 && i+1 < len(expr) && expr[i+1] == '&' {
				part := strings.TrimSpace(expr[start:i])
				if part != "" {
					out = append(out, part)
				}
				i++
				start = i + 1
			}
		}
	}
	last := strings.TrimSpace(expr[start:])
	if last != "" {
		out = append(out, last)
	}
	return out
}

var (
	rePermCall   = regexp.MustCompile(`^(?:acc|reads|owns|readsAll|ownsAll|accAll)\s*\(`)
	reLenNonNeg  = regexp.MustCompile(`^len\([^)]+\)\s*>=\s*0$`)
	reNonNilOnly = regexp.MustCompile(`^[A-Za-z0-9_.\[\]]+\s*!=\s*nil$`)
	reCapGeLen   = regexp.MustCompile(`^len\([^)]+\)\s*<=\s*cap\([^)]+\)$`)
)

func classifyConjunct(c string) string {
	c = strings.TrimSpace(c)
	// Strip outer balanced parens.
	for strings.HasPrefix(c, "(") && strings.HasSuffix(c, ")") && balancedOuter(c) {
		c = strings.TrimSpace(c[1 : len(c)-1])
	}
	if c == "true" {
		return "true"
	}
	// If it contains implication `==>` check if RHS is purely perm/shape.
	if idx := findTopLevelImpl(c); idx >= 0 {
		rhs := strings.TrimSpace(c[idx+3:])
		rhsAllPermOrShape := true
		for _, rc := range splitTopLevelConjuncts(rhs) {
			k := classifyConjunct(rc)
			if k == "functional" {
				rhsAllPermOrShape = false
				break
			}
		}
		if rhsAllPermOrShape {
			return "framing"
		}
		return "functional"
	}
	if rePermCall.MatchString(c) {
		return "framing"
	}
	if reLenNonNeg.MatchString(c) || reNonNilOnly.MatchString(c) || reCapGeLen.MatchString(c) {
		return "framing"
	}
	return "functional"
}

func balancedOuter(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && i < len(s)-1 {
				return false
			}
		}
	}
	return depth == 0
}

func findTopLevelImpl(s string) int {
	depth := 0
	inStr := false
	for i := 0; i+2 < len(s); i++ {
		c := s[i]
		if c == '"' && (i == 0 || s[i-1] != '\\') {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '=':
			if depth == 0 && s[i:i+3] == "==>" {
				return i
			}
		}
	}
	return -1
}

func classifyFunc(ensures []string, isPure bool) (funcTier, int) {
	trueCls := 0
	hasFunctional := isPure
	hasFraming := false
	for _, e := range ensures {
		if strings.TrimSpace(e) == "true" {
			trueCls++
			continue
		}
		for _, conj := range splitTopLevelConjuncts(e) {
			switch classifyConjunct(conj) {
			case "functional":
				hasFunctional = true
			case "framing":
				hasFraming = true
			}
		}
	}
	if hasFunctional {
		return tierFunctional, trueCls
	}
	if hasFraming {
		return tierFramingOnly, trueCls
	}
	return tierEnsuresTrue, trueCls
}

// classifyPackage derives a package's proof-depth tier mechanically:
//   - Tier 1 (Functional): >= 60% of annotated functions are functional,
//     <= 15% of annotated functions are `ensures true`, AND >= 50% of
//     total target functions are functional.
//   - Tier 3 (Smoke / `ensures true`): >= 50% of annotated functions are
//     `ensures true` (or 0 functional functions and at least one `ensures true`).
//   - Tier 2 (Shape / Framing / Mixed): everything else.
func classifyPackage(pa pkgAudit) string {
	if pa.Annotated == 0 {
		return "Tier 3"
	}
	funcOfAnn := float64(pa.Functional) / float64(pa.Annotated)
	trueOfAnn := float64(pa.EnsuresTrue) / float64(pa.Annotated)
	denom := pa.TargetFuncs
	if denom == 0 {
		denom = pa.Annotated
	}
	funcOfTot := float64(pa.Functional) / float64(denom)

	if trueOfAnn >= 0.50 || (pa.Functional == 0 && pa.EnsuresTrue > 0) {
		return "Tier 3"
	}
	if funcOfAnn >= 0.60 && trueOfAnn <= 0.15 && funcOfTot >= 0.50 {
		return "Tier 1"
	}
	return "Tier 2"
}

func printSummary(title string, audits []pkgAudit) {
	fmt.Printf("=== %s ===\n", title)
	fmt.Printf("%-7s %-36s %5s %5s %5s %5s %5s %5s %5s  %-6s\n",
		"Group", "Package", "TgtFn", "AnnFn", "Func", "Frame", "True", "Ens", "EnsT", "Tier")
	var totTgt, totAnn, totFunc, totFrame, totTrue, totEns, totEnsT int
	tierCounts := map[string]int{}
	byGroup := map[string][2]int{}
	for _, pa := range audits {
		fmt.Printf("%-7s %-36s %5d %5d %5d %5d %5d %5d %5d  %-6s\n",
			pa.Group, pa.Name, pa.TargetFuncs, pa.Annotated,
			pa.Functional, pa.FramingOnly, pa.EnsuresTrue,
			pa.TotalEns, pa.TrueEns, pa.PkgTier)
		totTgt += pa.TargetFuncs
		totAnn += pa.Annotated
		totFunc += pa.Functional
		totFrame += pa.FramingOnly
		totTrue += pa.EnsuresTrue
		totEns += pa.TotalEns
		totEnsT += pa.TrueEns
		tierCounts[pa.PkgTier]++
		g := byGroup[pa.Group]
		g[0] += pa.TargetFuncs
		g[1] += pa.Annotated
		byGroup[pa.Group] = g
	}
	fmt.Println(strings.Repeat("-", 100))
	fmt.Printf("%-7s %-36s %5d %5d %5d %5d %5d %5d %5d\n",
		"TOTAL", fmt.Sprintf("%d packages", len(audits)),
		totTgt, totAnn, totFunc, totFrame, totTrue, totEns, totEnsT)
	fmt.Printf("Package tiers: Tier 1 = %d, Tier 2 = %d, Tier 3 = %d\n",
		tierCounts["Tier 1"], tierCounts["Tier 2"], tierCounts["Tier 3"])
	keys := make([]string, 0, len(byGroup))
	for k := range byGroup {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("Per-group (target funcs / annotated spec funcs):")
	for _, k := range keys {
		fmt.Printf("  %-8s target=%3d  annotated=%3d\n", k, byGroup[k][0], byGroup[k][1])
	}
}
