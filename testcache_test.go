package main

type cachedTransKey struct {
	realmDir string
	path     string
}

type cachedTransResult struct {
	vpr string
	tr  *translator
	err error
}

var testTransCache = map[cachedTransKey]cachedTransResult{}

// cachedTranslate memoizes read-only single-file corpus translations across
// tests in the same `go test` process. TestProbesAreWellFormed, TestGolden,
// TestRefusalsAreStable, TestResolverInnermost, TestTypeBoundSuperset, and
// TestLaunderAssertionsAreRef all translate the same ~480 files read-only;
// caching avoids repeating identical translations 6x per run.
func cachedTranslate(realmDir, path string) (string, *translator, error) {
	key := cachedTransKey{realmDir: realmDir, path: path}
	if res, ok := testTransCache[key]; ok {
		return res.vpr, res.tr, res.err
	}
	prevFiles, prevSet := realmFiles, realmFileSet
	defer func() { realmFiles, realmFileSet = prevFiles, prevSet }()
	if realmDir != "" {
		if _, err := loadRealms(realmDir); err != nil {
			res := cachedTransResult{err: err}
			testTransCache[key] = res
			return "", nil, err
		}
	} else {
		realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	res := cachedTransResult{vpr: vpr, tr: tr, err: err}
	testTransCache[key] = res
	return vpr, tr, err
}
