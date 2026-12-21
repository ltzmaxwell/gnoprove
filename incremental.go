package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// incrementalMode enables per-method incremental verification caching (-incremental).
// Because Viper verifies each method modularly against the file's interface
// skeleton (domains, ADTs, fields, predicates, pure functions, and all method
// headers/contracts without other methods' bodies), any method whose
// (interfaceSkeleton, methodBody) digest already passed under the same backend,
// image digest, Z3 version, and extra args can have its body stripped to blank
// lines (preserving exact line numbers for all remaining uncached methods).
var incrementalMode bool

// isolateMode enables per-method isolated verification (-isolate-methods):
// verifies each uncached method individually so slow or timing-out functions
// are attributed to exact Gno function names and line numbers while all other
// passing functions still produce verdicts and populate the method cache.
var isolateMode bool

// funcFilterFlag restricts verification to a comma-separated list of Gno or
// Viper function/method names (-func). Non-matching methods have their bodies
// stripped to blank lines (keeping their contracts as modular assumptions) so
// developers can iterate on one method in seconds. Refused with -cert.
var funcFilterFlag string

// profileMode runs per-method isolated verification and prints a sorted solver
// timing table (-profile) highlighting slow quantifier/QP hotspots.
var profileMode bool

const methodCacheSchema = "gnoprove/method-verdict/v1"

// methodBodySpan locates one bodied Viper `method` declaration in 0-based line indices.
type methodBodySpan struct {
	Name      string
	HeadLine  int // line with `method Name(...)`
	BodyStart int // line with opening `{`
	BodyEnd   int // line with closing `}` (inclusive)
	BodyText  string
}

// parseMethodBodies locates every bodied top-level `method` in a Viper file.
// Bodiless methods (abstract/external stubs) are omitted.
func parseMethodBodies(vpr string) []methodBodySpan {
	lines := strings.Split(vpr, "\n")
	cleanedLines := strings.Split(stripViperComments(vpr), "\n")
	var out []methodBodySpan
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(cleanedLines[i])
		rest, ok := strings.CutPrefix(trimmed, "method ")
		if !ok {
			continue
		}
		name := rest
		if j := strings.IndexAny(rest, "( \t{"); j >= 0 {
			name = rest[:j]
		}
		if name == "" {
			continue
		}
		// Scan forward through requires/ensures/decreases until `{` or next top-level decl.
		bodyStart := -1
		for j := i; j < len(lines); j++ {
			cTrim := strings.TrimSpace(cleanedLines[j])
			if j > i && isSoundTopLevelDecl(cTrim) {
				break
			}
			if lineOpensMethodBody(cTrim) {
				bodyStart = j
				break
			}
		}
		if bodyStart < 0 {
			continue // bodiless method
		}
		// Match closing `}` tracking brace depth on comment- and string-stripped text.
		depth := 0
		bodyEnd := -1
		for j := bodyStart; j < len(lines); j++ {
			line := cleanedLines[j]
			for k := 0; k < len(line); k++ {
				switch line[k] {
				case '{':
					depth++
				case '}':
					depth--
				}
			}
			if depth <= 0 {
				bodyEnd = j
				break
			}
		}
		if bodyEnd < bodyStart {
			continue
		}
		bodyText := strings.Join(lines[bodyStart:bodyEnd+1], "\n")
		out = append(out, methodBodySpan{
			Name:      name,
			HeadLine:  i,
			BodyStart: bodyStart,
			BodyEnd:   bodyEnd,
			BodyText:  bodyText,
		})
		i = bodyEnd
	}
	return out
}

func isTopLevelViperDecl(line string) bool {
	for _, kw := range []string{"method ", "function ", "predicate ", "domain ", "adt ", "field ", "define "} {
		if strings.HasPrefix(line, kw) {
			return true
		}
	}
	return false
}

func stripViperLineComment(s string) string {
	inStr := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inStr {
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
		} else if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			return s[:i]
		}
	}
	return s
}

// stripMethodBodies replaces the `{ ... }` body of every method whose name is
// in stripNames with the exact same number of blank lines, turning those
// methods into bodiless contracts while keeping EVERY line number in the file
// identical to the original Viper text.
func stripMethodBodies(vpr string, spans []methodBodySpan, stripNames map[string]bool) string {
	if len(stripNames) == 0 {
		return vpr
	}
	stripNames = keepRecursionGroups(spans, stripNames)
	lines := strings.Split(vpr, "\n")
	for _, sp := range spans {
		if !stripNames[sp.Name] {
			continue
		}
		if sp.BodyStart == sp.HeadLine {
			// Opening brace on the signature line: strip from `{` onward.
			if idx := strings.IndexByte(lines[sp.HeadLine], '{'); idx >= 0 {
				lines[sp.HeadLine] = strings.TrimRight(lines[sp.HeadLine][:idx], " \t")
			}
			for j := sp.BodyStart + 1; j <= sp.BodyEnd; j++ {
				lines[j] = ""
			}
		} else {
			for j := sp.BodyStart; j <= sp.BodyEnd; j++ {
				lines[j] = ""
			}
		}
	}
	return strings.Join(lines, "\n")
}

// recursionGroups maps each bodied method in a call cycle of two or more to
// its cycle's members, sorted. Silicon checks a call to decrease only inside
// such a group, so a member cut to its header hides the cycle: lemmas with
// `ensures false; decreases n` calling each other then each verify.
func recursionGroups(spans []methodBodySpan) map[string][]string {
	calls := make(map[string][]string, len(spans))
	for _, a := range spans {
		for _, b := range spans {
			if callsName(a.BodyText, b.Name) {
				calls[a.Name] = append(calls[a.Name], b.Name)
			}
		}
	}
	reach := func(from string) map[string]bool {
		seen := map[string]bool{}
		todo := []string{from}
		for len(todo) > 0 {
			n := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, c := range calls[n] {
				if !seen[c] {
					seen[c] = true
					todo = append(todo, c)
				}
			}
		}
		return seen
	}
	reached := make(map[string]map[string]bool, len(spans))
	for _, sp := range spans {
		reached[sp.Name] = reach(sp.Name)
	}
	groups := map[string][]string{}
	for _, a := range spans {
		var g []string
		for _, b := range spans {
			if a.Name == b.Name || (reached[a.Name][b.Name] && reached[b.Name][a.Name]) {
				g = append(g, b.Name)
			}
		}
		if len(g) > 1 {
			sort.Strings(g)
			groups[a.Name] = g
		}
	}
	return groups
}

// callsName over-approximates "body calls name": any `name(` not preceded by
// an identifier character. A spurious edge only keeps more bodies.
func callsName(body, name string) bool {
	for i := 0; ; {
		j := strings.Index(body[i:], name+"(")
		if j < 0 {
			return false
		}
		j += i
		if j == 0 || !isViperIdentByte(body[j-1]) {
			return true
		}
		i = j + 1
	}
}

func isViperIdentByte(c byte) bool {
	return c == '_' || c == '$' || c == '\'' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// keepRecursionGroups returns strip minus every method whose recursion group
// has a member that keeps its body, so a verified body always sees its cycle.
func keepRecursionGroups(spans []methodBodySpan, strip map[string]bool) map[string]bool {
	groups := recursionGroups(spans)
	if len(groups) == 0 {
		return strip
	}
	out := make(map[string]bool, len(strip))
	for n, v := range strip {
		out[n] = v
	}
	for _, sp := range spans {
		if strip[sp.Name] {
			continue
		}
		for _, m := range groups[sp.Name] {
			delete(out, m)
		}
	}
	return out
}

// groupBodyText is what a method's cache key covers: its body, or for a
// member of a recursion group every member's body, since all were checked.
func groupBodyText(sp methodBodySpan, spans []methodBodySpan, groups map[string][]string) string {
	g := groups[sp.Name]
	if len(g) == 0 {
		return sp.BodyText
	}
	by := make(map[string]string, len(spans))
	for _, o := range spans {
		by[o.Name] = o.BodyText
	}
	var b strings.Builder
	b.WriteString("recursion-group/v1\n")
	for _, n := range g {
		fmt.Fprintf(&b, "%s\x00%s\x00", n, by[n])
	}
	return b.String()
}

// interfaceSkeleton returns a canonical signature/contract skeleton of the
// Viper file with ALL bodied methods' bodies removed (omitting body lines so
// adding or removing lines inside one method's body does not invalidate other
// methods' cache keys). Any change to domains, ADTs, fields, predicates, pure
// functions, or ANY method's signature/requires/ensures changes this skeleton.
func interfaceSkeleton(vpr string, spans []methodBodySpan) string {
	if len(spans) == 0 {
		return vpr
	}
	lines := strings.Split(vpr, "\n")
	skip := make([]bool, len(lines))
	for _, sp := range spans {
		if sp.BodyStart == sp.HeadLine {
			if idx := strings.IndexByte(lines[sp.HeadLine], '{'); idx >= 0 {
				lines[sp.HeadLine] = strings.TrimRight(lines[sp.HeadLine][:idx], " \t")
			}
			for j := sp.BodyStart + 1; j <= sp.BodyEnd; j++ {
				skip[j] = true
			}
		} else {
			for j := sp.BodyStart; j <= sp.BodyEnd; j++ {
				skip[j] = true
			}
		}
	}
	var out []string
	for i, l := range lines {
		if !skip[i] {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

type methodCacheEntry struct {
	Schema      string `json:"schema"`
	Key         string `json:"key"`
	Method      string `json:"method"`
	Warm        bool   `json:"warm,omitempty"`
	EntryDigest string `json:"entryDigest"`
	StoredAt    string `json:"storedAt"`
}

func methodEntryDigest(e methodCacheEntry) string {
	h := sha256.New()
	cacheField(h, e.Schema)
	cacheField(h, e.Key)
	cacheField(h, e.Method)
	if e.Warm {
		cacheField(h, "warm")
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func methodCacheDir() string {
	base := cacheDir()
	if base == "" {
		return ""
	}
	return filepath.Join(base, "methods")
}

func methodVerdictKey(backendName, imageRef, z3dir string, extra []string, skeletonDigest, methodName, bodyText string) (string, bool) {
	img := imageDigest(imageRef)
	if img == "" {
		return "", false
	}
	z3, ok := z3Version(z3dir)
	if !ok {
		return "", false
	}
	warm := warmMode && backendName == "silicon"
	h := sha256.New()
	cacheField(h, methodCacheSchema)
	cacheField(h, backendName)
	cacheField(h, img)
	cacheField(h, z3)
	if warm {
		cacheField(h, "warm")
	}
	fmt.Fprintf(h, "%d\n", len(extra))
	for _, a := range extra {
		cacheField(h, a)
	}
	cacheField(h, skeletonDigest)
	cacheField(h, methodName)
	cacheField(h, bodyText)
	return hex.EncodeToString(h.Sum(nil)), true
}

func hasMethodCacheHit(key, methodName string) bool {
	if noCache || key == "" || methodName == "" {
		return false
	}
	dir := methodCacheDir()
	if dir == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, key))
	if err != nil {
		return false
	}
	var e methodCacheEntry
	if err := json.Unmarshal(data, &e); err != nil {
		return false
	}
	wantWarm := warmMode && backend == "silicon"
	return e.Schema == methodCacheSchema &&
		e.Key == key &&
		e.Method == methodName &&
		e.Warm == wantWarm &&
		e.EntryDigest != "" &&
		e.EntryDigest == methodEntryDigest(e)
}

func storeMethodCacheHit(key, methodName string) {
	if key == "" {
		return
	}
	dir := methodCacheDir()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	e := methodCacheEntry{
		Schema:   methodCacheSchema,
		Key:      key,
		Method:   methodName,
		Warm:     warmMode && backend == "silicon",
		StoredAt: time.Now().UTC().Format(time.RFC3339),
	}
	e.EntryDigest = methodEntryDigest(e)
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".mverdict-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Rename(name, filepath.Join(dir, key)); err != nil {
		os.Remove(name)
	}
}

// runBackendIncremental runs the Viper backend over only the bodied methods
// that missed the per-method proof cache, stripping cached method bodies to
// blank lines (exact line numbers preserved). Any uncached method that had no
// errors in a definite backend run is stored in the per-method cache.
func runBackendIncremental(vprPath, vpr, z3dir string, extra ...string) siliconResult {
	spans := parseMethodBodies(vpr)
	if len(spans) == 0 {
		return backendRun(vprPath, z3dir, extra...)
	}

	skel := interfaceSkeleton(vpr, spans)
	skelSum := sha256.Sum256([]byte(skel))
	skelDigest := hex.EncodeToString(skelSum[:])
	imgRef := backendImage()

	keys := make(map[string]string, len(spans))
	cached := make(map[string]bool)
	var uncached []string
	groups := recursionGroups(spans)

	for _, sp := range spans {
		k, ok := methodVerdictKey(backend, imgRef, z3dir, extra, skelDigest, sp.Name, groupBodyText(sp, spans, groups))
		if !ok {
			// Cannot pin image or Z3; fall back cleanly to normal full run.
			return backendRun(vprPath, z3dir, extra...)
		}
		keys[sp.Name] = k
		if hasMethodCacheHit(k, sp.Name) {
			cached[sp.Name] = true
		} else {
			uncached = append(uncached, sp.Name)
		}
	}

	if len(uncached) == 0 {
		fmt.Fprintf(cacheOut, "incremental: all %d methods cached; skipping prover\n", len(spans))
		cacheHits.Add(1)
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}

	runPath := vprPath
	if len(cached) > 0 {
		fmt.Fprintf(cacheOut, "incremental: %d/%d methods cached, verifying %d (%s)\n",
			len(cached), len(spans), len(uncached), strings.Join(uncached, ", "))
		stripped := stripMethodBodies(vpr, spans, cached)
		incPath := strings.TrimSuffix(vprPath, ".vpr") + ".inc.vpr"
		if err := writeVpr(incPath, []byte(stripped)); err != nil {
			return backendRun(vprPath, z3dir, extra...)
		}
		defer os.Remove(incPath)
		runPath = incPath
	}

	res := backendRun(runPath, z3dir, extra...)
	if res.timedOut && len(uncached) > 1 {
		fmt.Fprintf(cacheOut, "incremental: batch timed out with %d methods; isolating per method...\n", len(uncached))
		return runBackendIsolated(vprPath, vpr, z3dir, extra...)
	}
	if !definiteResult(res) {
		return res
	}

	// Determine which methods had errors in res.text (using original line ranges,
	// since line numbers are 100% preserved by stripMethodBodies).
	// If ANY error falls outside a bodied method (e.g. a failing `pure func`,
	// predicate, or axiom), do NOT persist any sibling method cache entries:
	// an inconsistent pure function (ensures false) can poison sibling proofs.
	failed := map[string]bool{}
	if !backendVerified(res) {
		ranges := methodRanges(vpr)
		nonMethodErr := false
		for _, line := range strings.Split(res.text, "\n") {
			if isViperWarningLine(line) {
				continue
			}
			if m := posRe.FindStringSubmatch(line); m != nil {
				if name := methodAt(ranges, atoiOr(m[1])); name != "" {
					failed[name] = true
				} else {
					nonMethodErr = true
				}
			}
		}
		if len(failed) == 0 || nonMethodErr {
			return res
		}
	}

	for _, name := range uncached {
		if !failed[name] {
			storeMethodCacheHit(keys[name], name)
		}
	}
	return res
}

// methodIsolationStat records one method's isolated verification outcome.
type methodIsolationStat struct {
	Name       string
	Status     string // "cached" | "passed" | "failed" | "timeout" | "error"
	DurationMs int64
}

// runBackendIsolated verifies each bodied method individually (stripping all
// other methods to blank lines so exact line numbers are preserved). Passing
// methods are stored in the per-method cache; failing and timing-out methods
// are reported with exact `<file>.vpr@<line>.1` positions so downstream CLI,
// JSON, and SARIF diagnostics pinpoint the exact Gno function.
func runBackendIsolated(vprPath, vpr, z3dir string, extra ...string) siliconResult {
	spans := parseMethodBodies(vpr)
	if len(spans) == 0 {
		return backendRun(vprPath, z3dir, extra...)
	}

	skel := interfaceSkeleton(vpr, spans)
	skelSum := sha256.Sum256([]byte(skel))
	skelDigest := hex.EncodeToString(skelSum[:])
	imgRef := backendImage()
	baseName := filepath.Base(vprPath)

	var stats []methodIsolationStat
	var errorLines []string
	var errCount int
	var cachedCount, passedCount, failedCount, timeoutCount int
	groups := recursionGroups(spans)

	for _, sp := range spans {
		key, keyOK := methodVerdictKey(backend, imgRef, z3dir, extra, skelDigest, sp.Name, groupBodyText(sp, spans, groups))
		if keyOK && hasMethodCacheHit(key, sp.Name) {
			cachedCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "cached"})
			continue
		}

		// Strip every bodied method EXCEPT sp.Name (exact line numbers preserved).
		strip := make(map[string]bool, len(spans))
		for _, other := range spans {
			if other.Name != sp.Name {
				strip[other.Name] = true
			}
		}
		singleVpr := stripMethodBodies(vpr, spans, strip)
		singlePath := strings.TrimSuffix(vprPath, ".vpr") + ".iso_" + sanitizeIdent(sp.Name) + ".vpr"
		if err := writeVpr(singlePath, []byte(singleVpr)); err != nil {
			return backendRun(vprPath, z3dir, extra...)
		}

		start := time.Now()
		res := backendRun(singlePath, z3dir, extra...)
		durMs := time.Since(start).Milliseconds()
		_ = os.Remove(singlePath)

		switch {
		case res.timedOut:
			timeoutCount++
			errCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "timeout", DurationMs: durMs})
			errorLines = append(errorLines, fmt.Sprintf(
				"  [%d] Verification of %s timed out after %dms. (%s@%d.1--%d.1)",
				errCount-1, sp.Name, durMs, baseName, sp.HeadLine+1, sp.HeadLine+1))
		case definiteResult(res) && backendVerified(res):
			passedCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "passed", DurationMs: durMs})
			if keyOK {
				storeMethodCacheHit(key, sp.Name)
			}
		case definiteResult(res):
			failedCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "failed", DurationMs: durMs})
			for _, line := range strings.Split(res.text, "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "Silicon found ") || strings.HasPrefix(trimmed, "Carbon found ") {
					continue
				}
				// Rewrite isolated filename back to original vprPath basename so posRe / error reporting matches.
				line = strings.ReplaceAll(line, filepath.Base(singlePath), baseName)
				errorLines = append(errorLines, line)
				if posRe.MatchString(line) {
					errCount++
				}
			}
		default:
			failedCount++
			errCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "error", DurationMs: durMs})
			errorLines = append(errorLines, fmt.Sprintf(
				"  [%d] Backend did not report a definite result for %s (%dms). (%s@%d.1--%d.1)",
				errCount-1, sp.Name, durMs, baseName, sp.HeadLine+1, sp.HeadLine+1))
		}
	}

	var slowNotes []string
	for _, st := range stats {
		if st.Status == "timeout" || st.Status == "failed" || st.Status == "error" {
			slowNotes = append(slowNotes, fmt.Sprintf("%s=%s(%dms)", st.Name, st.Status, st.DurationMs))
		}
	}
	if len(slowNotes) > 0 {
		fmt.Fprintf(cacheOut, "isolate: %d passed, %d cached, %d failed, %d timed out [%s]\n",
			passedCount, cachedCount, failedCount, timeoutCount, strings.Join(slowNotes, ", "))
	} else {
		fmt.Fprintf(cacheOut, "isolate: %d passed, %d cached, 0 failed, 0 timed out\n",
			passedCount, cachedCount)
	}

	if failedCount == 0 && timeoutCount == 0 {
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	if errCount == 0 {
		errCount = failedCount + timeoutCount
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Silicon found %d errors.\n", errCount)
	for _, l := range errorLines {
		out.WriteString(l)
		out.WriteByte('\n')
	}
	return siliconResult{text: out.String(), code: 1}
}

// parseFuncFilter splits a comma-separated -func list into normalized lookup
// keys (supporting both Gno "Type.Method" and Viper "Type_Method" spellings).
func parseFuncFilter(raw string) map[string]bool {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		out[p] = true
		// Also accept Type.Method <-> Type_Method transparently.
		if strings.Contains(p, ".") {
			out[strings.ReplaceAll(p, ".", "_")] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// matchesFuncFilter reports whether a Viper method name matches any entry in filter.
// Matches exact Viper name (e.g. "Dec_Add"), Gno dotted name ("Dec.Add"), or
// unqualified method suffix when unambiguous ("Add" matches "Dec_Add" if requested).
func matchesFuncFilter(viperName string, filter map[string]bool) bool {
	if len(filter) == 0 {
		return true
	}
	if filter[viperName] {
		return true
	}
	// Strip package/receiver suffix match for short method names, e.g. filter["Add"] -> "Dec_Add".
	if idx := strings.LastIndexByte(viperName, '_'); idx > 0 {
		if filter[viperName[idx+1:]] {
			return true
		}
	}
	return false
}

// isAuxMethod reports whether a Viper method is a compiler-synthesized helper
// (closure literal litN, callback fit check fit_*, or nopanic wrapper npif_*).
func isAuxMethod(name string) bool {
	if strings.HasPrefix(name, "fit_") || strings.HasPrefix(name, "npif_") {
		return true
	}
	return isLitMethod(name)
}

// litClosureOwners scans each bodied method's BodyText for closure allocations
// (`closureTag(...) == N`) and maps each lifted closure name (`litN`) to the
// method(s) that allocate it.
func litClosureOwners(spans []methodBodySpan) map[string][]string {
	owners := map[string][]string{}
	for _, sp := range spans {
		if !strings.Contains(sp.BodyText, "closureTag(") {
			continue
		}
		for _, line := range strings.Split(sp.BodyText, "\n") {
			idx := strings.Index(line, "closureTag(")
			if idx < 0 {
				continue
			}
			rest := line[idx+len("closureTag("):]
			eq := strings.Index(rest, ") == ")
			if eq < 0 {
				continue
			}
			num := strings.TrimSpace(rest[eq+len(") == "):])
			// Take leading digits only.
			end := 0
			for end < len(num) && num[end] >= '0' && num[end] <= '9' {
				end++
			}
			if end == 0 {
				continue
			}
			litName := "lit" + num[:end]
			owners[litName] = append(owners[litName], sp.Name)
		}
	}
	return owners
}

// filterViperMethods strips the bodies of every method NOT matched by filter
// (preserving exact line numbers). When includeAux is true, lifted closures
// (litN) owned by matched methods (or unowned/top-level closures) and callback
// fit checks (fit_*) are kept alongside matched methods so mutations inside a
// function that owns a closure are still checked soundly, while closures owned
// exclusively by excluded methods are omitted.
func filterViperMethods(vpr string, filter map[string]bool, includeAux bool) (string, []string, int) {
	spans := parseMethodBodies(vpr)
	if len(spans) == 0 || len(filter) == 0 {
		names := make([]string, 0, len(spans))
		for _, sp := range spans {
			names = append(names, sp.Name)
		}
		return vpr, names, len(spans)
	}
	keep := make(map[string]bool, len(spans))
	for _, sp := range spans {
		if matchesFuncFilter(sp.Name, filter) {
			keep[sp.Name] = true
		}
	}
	if includeAux {
		owners := litClosureOwners(spans)
		for _, sp := range spans {
			if !isAuxMethod(sp.Name) {
				continue
			}
			if !isLitMethod(sp.Name) || len(owners[sp.Name]) == 0 {
				keep[sp.Name] = true
			}
		}
		// Transitively keep any lifted closure owned by a kept method (handles nested closures).
		for changed := true; changed; {
			changed = false
			for _, sp := range spans {
				if keep[sp.Name] || !isLitMethod(sp.Name) {
					continue
				}
				for _, owner := range owners[sp.Name] {
					if keep[owner] {
						keep[sp.Name] = true
						changed = true
						break
					}
				}
			}
		}
	}
	strip := make(map[string]bool, len(spans))
	for _, sp := range spans {
		if !keep[sp.Name] {
			strip[sp.Name] = true
		}
	}
	strip = keepRecursionGroups(spans, strip)
	var kept []string
	for _, sp := range spans {
		if !strip[sp.Name] {
			kept = append(kept, sp.Name)
		}
	}
	if len(strip) == 0 {
		return vpr, kept, len(spans)
	}
	return stripMethodBodies(vpr, spans, strip), kept, len(spans)
}

// runBackendFiltered runs the backend over ONLY the methods matching filter,
// keeping all other methods as bodiless contracts with exact line numbers.
func runBackendFiltered(vprPath, vpr, z3dir string, filter map[string]bool, extra ...string) siliconResult {
	filtered, kept, total := filterViperMethods(vpr, filter, true)
	if len(kept) == 0 {
		return siliconResult{
			code: 1,
			text: fmt.Sprintf("Silicon found 1 errors.\n  [0] -func filter matched 0 of %d methods (%s@1.1--1.1)\n", total, filepath.Base(vprPath)),
		}
	}
	fmt.Fprintf(cacheOut, "FILTERED (-func %s): verifying %d of %d methods (%s) — partial check, full package not proved\n",
		funcFilterFlag, len(kept), total, strings.Join(kept, ", "))
	filtPath := strings.TrimSuffix(vprPath, ".vpr") + ".func.vpr"
	if err := writeVpr(filtPath, []byte(filtered)); err != nil {
		return backendRun(vprPath, z3dir, extra...)
	}
	defer os.Remove(filtPath)
	res := backendRun(filtPath, z3dir, extra...)
	baseName := filepath.Base(vprPath)
	res.text = strings.ReplaceAll(res.text, filepath.Base(filtPath), baseName)
	res.stderr = strings.ReplaceAll(res.stderr, filepath.Base(filtPath), baseName)
	return res
}

// runBackendProfiled verifies each (optionally filtered) bodied method
// individually and prints a slowest-first per-method solver timing breakdown,
// highlighting slow quantifier/QP hotspots (>= 5000ms).
func runBackendProfiled(vprPath, vpr, z3dir string, filter map[string]bool, extra ...string) siliconResult {
	spans := parseMethodBodies(vpr)
	if len(spans) == 0 {
		return backendRun(vprPath, z3dir, extra...)
	}
	var target []methodBodySpan
	for _, sp := range spans {
		if len(filter) == 0 || matchesFuncFilter(sp.Name, filter) {
			target = append(target, sp)
		}
	}
	if len(target) == 0 {
		return siliconResult{
			code: 1,
			text: fmt.Sprintf("Silicon found 1 errors.\n  [0] -func filter matched 0 of %d methods (%s@1.1--1.1)\n", len(spans), filepath.Base(vprPath)),
		}
	}

	baseName := filepath.Base(vprPath)
	var stats []methodIsolationStat
	var errorLines []string
	var errCount, failedCount, timeoutCount int
	var totalMs int64

	for _, sp := range target {
		strip := make(map[string]bool, len(spans))
		for _, other := range spans {
			if other.Name != sp.Name {
				strip[other.Name] = true
			}
		}
		singleVpr := stripMethodBodies(vpr, spans, strip)
		singlePath := strings.TrimSuffix(vprPath, ".vpr") + ".prof_" + sanitizeIdent(sp.Name) + ".vpr"
		if err := writeVpr(singlePath, []byte(singleVpr)); err != nil {
			return backendRun(vprPath, z3dir, extra...)
		}
		start := time.Now()
		res := backendRun(singlePath, z3dir, extra...)
		durMs := time.Since(start).Milliseconds()
		totalMs += durMs
		_ = os.Remove(singlePath)

		switch {
		case res.timedOut:
			timeoutCount++
			errCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "timeout", DurationMs: durMs})
			errorLines = append(errorLines, fmt.Sprintf(
				"  [%d] Verification of %s timed out after %dms. (%s@%d.1--%d.1)",
				errCount-1, sp.Name, durMs, baseName, sp.HeadLine+1, sp.HeadLine+1))
		case definiteResult(res) && backendVerified(res):
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "passed", DurationMs: durMs})
		case definiteResult(res):
			failedCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "failed", DurationMs: durMs})
			for _, line := range strings.Split(res.text, "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "Silicon found ") || strings.HasPrefix(trimmed, "Carbon found ") {
					continue
				}
				line = strings.ReplaceAll(line, filepath.Base(singlePath), baseName)
				errorLines = append(errorLines, line)
				if posRe.MatchString(line) {
					errCount++
				}
			}
		default:
			failedCount++
			errCount++
			stats = append(stats, methodIsolationStat{Name: sp.Name, Status: "error", DurationMs: durMs})
			errorLines = append(errorLines, fmt.Sprintf(
				"  [%d] Backend did not report a definite result for %s (%dms). (%s@%d.1--%d.1)",
				errCount-1, sp.Name, durMs, baseName, sp.HeadLine+1, sp.HeadLine+1))
		}
	}

	sort.Slice(stats, func(i, j int) bool {
		if stats[i].DurationMs != stats[j].DurationMs {
			return stats[i].DurationMs > stats[j].DurationMs
		}
		return stats[i].Name < stats[j].Name
	})
	fmt.Fprintf(cacheOut, "\n=== Solver Profile (%d methods, %dms total) ===\n", len(stats), totalMs)
	fmt.Fprintf(cacheOut, "  %-32s  %-8s  %9s  %s\n", "METHOD", "STATUS", "TIME", "NOTE")
	for _, st := range stats {
		note := ""
		if st.Status == "timeout" {
			note = "TIMEOUT (check quantifiers/triggers)"
		} else if st.DurationMs >= 5000 {
			note = "HOTSPOT (>=5s)"
		}
		fmt.Fprintf(cacheOut, "  %-32s  %-8s  %7dms  %s\n", st.Name, st.Status, st.DurationMs, note)
	}
	fmt.Fprintln(cacheOut)

	if failedCount == 0 && timeoutCount == 0 {
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	if errCount == 0 {
		errCount = failedCount + timeoutCount
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Silicon found %d errors.\n", errCount)
	for _, l := range errorLines {
		out.WriteString(l)
		out.WriteByte('\n')
	}
	return siliconResult{text: out.String(), code: 1}
}
