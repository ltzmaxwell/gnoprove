package main

type cachedTransKey struct {
	realmDir, path string
}

// transResult is what the sweeps read of a translation. It holds no
// *translator: each keeps its syntax trees and type index alive, and one per
// corpus file came to over 20 GB.
type transResult struct {
	vpr            string
	refusals, errs []string
	pure           []string // pureEmitted
	soundFaults    []string // checkEmittedSoundness(vpr, tr)
	untested       []string // the premises no oracle runs (splitPremises)
	err            error
	facts          *vacTypeFactSet
}

var testTransCache = map[cachedTransKey]transResult{}

// cachedTranslate memoizes read-only single-file translations across the
// sweeps of one `go test` process, which all read the same files.
func cachedTranslate(realmDir, path string) transResult {
	if res, ok := testTransCache[cachedTransKey{realmDir, path}]; ok {
		return res
	}
	_, res := sweepTranslate(realmDir, path)
	return res
}

// sweepTranslate translates afresh for a sweep that reads the translator
// itself, and leaves the rest in the cache. Drop the translator after each file.
func sweepTranslate(realmDir, path string) (*translator, transResult) {
	prevFiles, prevSet := realmFiles, realmFileSet
	defer func() { realmFiles, realmFileSet = prevFiles, prevSet }()
	var tr *translator
	var res transResult
	if realmDir == "" {
		realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
	} else {
		_, res.err = loadRealms(realmDir)
	}
	if res.err == nil {
		res.vpr, tr, res.err = translatePackage([]string{path}, false)
	}
	if res.err == nil {
		res.refusals, res.errs, res.pure, res.facts = tr.refusals(), tr.errs, tr.pureEmitted(), tr.vacTypeFacts()
		res.soundFaults = checkEmittedSoundness(res.vpr, tr)
		res.untested, _ = splitPremises(tr.premises, tr.oracleChecked)
	}
	testTransCache[cachedTransKey{realmDir, path}] = res
	return tr, res
}
