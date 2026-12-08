package main

import (
	"os"
	"testing"
)

// proverBuildTag and corpusBuildTag are flipped on by the `prover` and
// `corpus` build tags (see testgate_prover_test.go and testgate_corpus_test.go).
//
// Default `go test ./...` runs the fast unit + testdata/examples suite with no
// Docker and completes in seconds. Opt in to the full 480-file upstream corpus
// sweep with `-tags corpus` (or GNOPROVE_CORPUS=1), and to live Docker/Silicon
// prover tests with `-tags prover` (or GNOPROVE_PROVER=1).
var (
	proverBuildTag bool
	corpusBuildTag bool
)

func wantProver() bool {
	if testing.Short() {
		return false
	}
	return proverBuildTag || os.Getenv("GNOPROVE_PROVER") != ""
}

func requireProver(t *testing.T) {
	t.Helper()
	if !wantProver() {
		t.Skip("skipping live prover test (run with -tags prover or GNOPROVE_PROVER=1)")
	}
}

func wantCorpus() bool {
	if testing.Short() {
		return false
	}
	return corpusBuildTag || os.Getenv("GNOPROVE_CORPUS") != ""
}

func requireCorpus(t *testing.T) {
	t.Helper()
	if !wantCorpus() {
		t.Skip("skipping full-corpus test (run with -tags corpus or GNOPROVE_CORPUS=1)")
	}
}
