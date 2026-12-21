package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// A verdict is keyed by everything that determines it: the image digest, the
// Z3 version, the extra backend arguments and the exact Viper text. A stored
// answer is replayed only when all four still match, and only a definite
// answer is ever stored.
const cacheSchema = "gnoprove/verdict/v1"

// noCache is set by -no-cache: run even on a hit, and still store the answer.
var noCache bool

// cacheOut carries the replay and damage lines; tests redirect it.
var cacheOut io.Writer = os.Stderr

var cacheHits, cacheRuns atomic.Int64

// cacheOnly is set by -cache-only: a miss ends the run without proving.
var cacheOnly bool

// printCacheSummary is the line a measure and a re-check end with.
func printCacheSummary() {
	fmt.Printf("cache: %d hits, %d runs\n", cacheHits.Load(), cacheRuns.Load())
}

// cacheDir is $GNOPROVE_CACHE, else ~/.gnoprove/verdicts; "off" disables it.
func cacheDir() string {
	dir := os.Getenv("GNOPROVE_CACHE")
	if dir == "off" {
		return ""
	}
	if dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gnoprove", "verdicts")
}

// imageDigest is the digest that pins an image, or "" if unknown. A locally
// built image may have no RepoDigests, so dockerDigest falls back to its Id.
func imageDigest(ref string) string {
	if strings.HasPrefix(ref, "local-jar:sha256:") {
		return ref // -local: the host's jar, named by its content
	}
	if hasDigest(ref) {
		return digestOf(ref)
	}
	if d := dockerDigest(ref); hasDigest(d) {
		return digestOf(d)
	}
	return ""
}

// verdictInputs are the values a key is made of, kept so a store can record
// them without asking docker or Z3 a second time.
type verdictInputs struct {
	key, image, z3, vprDigest, backend string
	args                               []string
	warm                               bool
}

func cacheField(h io.Writer, s string) {
	fmt.Fprintf(h, "%d\n%s\n", len(s), s)
}

// verdictKeyFor hashes everything that determines a verdict: the backend, the
// image digest, the Z3 version, the extra backend arguments, the warm-mode
// isolation bit, and the exact Viper text. It says why when any of them cannot
// be pinned.
func verdictKeyFor(backend, imageRef string, vpr []byte, z3dir string, extra []string) (verdictInputs, bool) {
	img := imageDigest(imageRef)
	if img == "" {
		return verdictInputs{}, false
	}
	z3, ok := z3Version(z3dir)
	if !ok {
		return verdictInputs{}, false
	}
	warm := warmMode && backend == "silicon"
	h := sha256.New()
	cacheField(h, cacheSchema)
	cacheField(h, backend)
	cacheField(h, img)
	cacheField(h, z3)
	if warm {
		cacheField(h, "warm")
	}
	fmt.Fprintf(h, "%d\n", len(extra))
	for _, a := range extra {
		cacheField(h, a)
	}
	cacheField(h, string(vpr))
	sum := sha256.Sum256(vpr)
	return verdictInputs{
		key:       hex.EncodeToString(h.Sum(nil)),
		image:     img,
		z3:        z3,
		vprDigest: "sha256:" + hex.EncodeToString(sum[:]),
		args:      append([]string{}, extra...),
		backend:   backend,
		warm:      warm,
	}, true
}

// cacheEntry is the small JSON stored under the key. TextDigest catches a
// file edited after it was written; the key alone would not.
type cacheEntry struct {
	Schema      string   `json:"schema"`
	Key         string   `json:"key"`
	Backend     string   `json:"backend,omitempty"`
	Warm        bool     `json:"warm,omitempty"`
	Image       string   `json:"image"`
	Z3          string   `json:"z3"`
	Args        []string `json:"args"`
	VprDigest   string   `json:"vprDigest"`
	TextDigest  string   `json:"textDigest"`
	EntryDigest string   `json:"entryDigest"`
	Text        string   `json:"text"`
	Code        int      `json:"code"`
	TimedOut    bool     `json:"timedOut"`
	StoredAt    string   `json:"storedAt"`
}

func textDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// entryDigest covers every verdict-determining and metadata field of cacheEntry
// so post-write tampering of Code, TimedOut, Image, Z3, Args, VprDigest, Warm,
// or Text is detected and treated as a damaged entry.
func entryDigest(e cacheEntry) string {
	h := sha256.New()
	cacheField(h, e.Schema)
	cacheField(h, e.Key)
	cacheField(h, e.Backend)
	if e.Warm {
		cacheField(h, "warm")
	}
	cacheField(h, e.Image)
	cacheField(h, e.Z3)
	fmt.Fprintf(h, "%d\n", len(e.Args))
	for _, a := range e.Args {
		cacheField(h, a)
	}
	cacheField(h, e.VprDigest)
	fmt.Fprintf(h, "%d\n%t\n", e.Code, e.TimedOut)
	cacheField(h, e.Text)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// loadVerdict returns a hit only from an intact entry for this key.
func loadVerdict(in verdictInputs) (siliconResult, bool) {
	dir := cacheDir()
	if dir == "" {
		return siliconResult{}, false
	}
	data, err := os.ReadFile(filepath.Join(dir, in.key))
	if err != nil {
		return siliconResult{}, false
	}
	var e cacheEntry
	if err := json.Unmarshal(data, &e); err != nil {
		fmt.Fprintf(cacheOut, "cache: entry %s damaged (unreadable); re-running\n", in.key[:12])
		return siliconResult{}, false
	}
	if e.Key != in.key {
		fmt.Fprintf(cacheOut, "cache: entry %s damaged (names another key); re-running\n", in.key[:12])
		return siliconResult{}, false
	}
	if e.Schema != cacheSchema || e.Backend != in.backend || e.Warm != in.warm || e.Image != in.image ||
		e.Z3 != in.z3 || !slices.Equal(e.Args, in.args) || e.VprDigest != in.vprDigest {
		fmt.Fprintf(cacheOut, "cache: entry %s damaged (metadata mismatch); re-running\n", in.key[:12])
		return siliconResult{}, false
	}
	if e.Text == "" || e.TextDigest != textDigest(e.Text) {
		fmt.Fprintf(cacheOut, "cache: entry %s damaged (text digest mismatch); re-running\n", in.key[:12])
		return siliconResult{}, false
	}
	if e.EntryDigest == "" || e.EntryDigest != entryDigest(e) {
		fmt.Fprintf(cacheOut, "cache: entry %s damaged (entry digest mismatch); re-running\n", in.key[:12])
		return siliconResult{}, false
	}
	res := siliconResult{text: e.Text, code: e.Code, timedOut: e.TimedOut}
	if !definiteResult(res) {
		fmt.Fprintf(cacheOut, "cache: entry %s damaged (non-definite verdict); re-running\n", in.key[:12])
		return siliconResult{}, false
	}
	return res, true
}

// storeVerdict writes atomically: a half-written entry is worse than a miss.
func storeVerdict(in verdictInputs, r siliconResult) {
	dir := cacheDir()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	e := cacheEntry{
		Schema:     cacheSchema,
		Key:        in.key,
		Backend:    in.backend,
		Warm:       in.warm,
		Image:      in.image,
		Z3:         in.z3,
		Args:       in.args,
		VprDigest:  in.vprDigest,
		TextDigest: textDigest(r.text),
		Text:       r.text,
		Code:       r.code,
		TimedOut:   r.timedOut,
		StoredAt:   time.Now().UTC().Format(time.RFC3339),
	}
	e.EntryDigest = entryDigest(e)
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".verdict-*")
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
	if err := os.Rename(name, filepath.Join(dir, in.key)); err != nil {
		os.Remove(name)
	}
}

var backendFoundRe = regexp.MustCompile(`(?i)(?:silicon|carbon) found (\d+) error`)

// definiteResult says whether the backend reached an answer: success or a list
// of verification errors. A timeout, a crash, an unreachable docker, an
// internal error or silence is not an answer and is never cached.
func definiteResult(r siliconResult) bool {
	if r.timedOut || strings.TrimSpace(r.text) == "" {
		return false
	}
	if exceptionLine(r.text) != "" {
		return false
	}
	low := strings.ToLower(r.text)
	for _, bad := range []string{"internal error", "parse error", "interaction with prover yielded null"} {
		if strings.Contains(low, bad) {
			return false
		}
	}
	if backendVerified(r) {
		return true
	}
	if m := backendFoundRe.FindStringSubmatch(r.text); m != nil {
		n, err := strconv.Atoi(m[1])
		return err == nil && n > 0
	}
	return false
}

// runProver is backendRun's one door to docker; tests replace it.
var runProver = runDocker
