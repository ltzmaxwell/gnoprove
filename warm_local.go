package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The native warm prover: one host JVM per prover slot, running the same
// WarmSilicon server the Docker warm mode runs, so a file skips JVM and
// Silicon start-up. Only the slot's holder talks to its JVM, so there is no
// race over starting, using or killing it.

const warmLocalBasePort = 18900

// warmLocalState is what slot-<n>.json records about the slot's JVM.
type warmLocalState struct {
	Pid   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token,omitempty"`
	Sig   string `json:"sig"` // jar, z3, heap and server source: any change restarts it
}

func warmLocalDir() string {
	if d := os.Getenv("GNOPROVE_WARM_DIR"); d != "" {
		return d
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".gnoprove", "warm-local")
	}
	return filepath.Join(os.TempDir(), "gnoprove-warm-local")
}

// warmLocalHeap caps each warm JVM so several fit; GNOPROVE_JVM_HEAP overrides.
func warmLocalHeap() string {
	if v := os.Getenv("GNOPROVE_JVM_HEAP"); v != "" {
		return v
	}
	return "4g"
}

func warmLocalSig(jar, z3Exe string) string {
	h := sha256.New()
	for _, p := range []string{jar, z3Exe} {
		st, err := os.Stat(p)
		if err != nil {
			return ""
		}
		fmt.Fprintf(h, "%s|%d|%d\n", p, st.Size(), st.ModTime().UnixNano())
	}
	fmt.Fprintf(h, "%s\n%s", warmLocalHeap(), warmSiliconJava)
	return hex.EncodeToString(h.Sum(nil))
}

func readWarmLocalState(path string) (warmLocalState, bool) {
	var st warmLocalState
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &st) != nil {
		return st, false
	}
	return st, true
}

// stopWarmLocal kills a slot's JVM and the solvers it started.
func stopWarmLocal(statePath string) {
	if st, ok := readWarmLocalState(statePath); ok && st.Pid > 0 {
		killPidGroup(st.Pid)
	}
	_ = os.Remove(statePath)
}

// ensureWarmLocal returns the port and auth token of slot's healthy JVM, starting one if needed.
func ensureWarmLocal(slot int, jar, z3Exe string) (int, string, error) {
	dir := warmLocalDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, "", err
	}
	statePath := filepath.Join(dir, "slot-"+strconv.Itoa(slot)+".json")
	sig := warmLocalSig(jar, z3Exe)
	if st, ok := readWarmLocalState(statePath); ok {
		if st.Sig == sig && st.Token != "" && pidAlive(st.Pid) && warmLocalHealthy(st.Port, st.Token) {
			return st.Port, st.Token, nil
		}
		stopWarmLocal(statePath)
	}
	javaPath := filepath.Join(dir, "WarmSilicon.java")
	if err := os.WriteFile(javaPath, []byte(warmSiliconJava), 0o644); err != nil {
		return 0, "", err
	}
	javaBin, err := exec.LookPath("java")
	if err != nil {
		return 0, "", errors.New("`java` not found on PATH (install JDK 17+)")
	}
	port := warmLocalBasePort + slot
	token := newWarmToken()
	logf, err := os.Create(filepath.Join(dir, "slot-"+strconv.Itoa(slot)+".log"))
	if err != nil {
		return 0, "", err
	}
	defer logf.Close()
	cmd := exec.Command(javaBin, "-Xss128m", "-Xmx"+warmLocalHeap(), "-cp", jar, javaPath, strconv.Itoa(port), "127.0.0.1")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GNOPROVE_WARM_TOKEN="+token)
	cmd.Stdout, cmd.Stderr = logf, logf
	ownGroup(cmd)
	cmd.Cancel = nil // a server with no deadline; stopWarmLocal kills its group
	if err := cmd.Start(); err != nil {
		return 0, "", fmt.Errorf("start warm JVM: %v", err)
	}
	st := warmLocalState{Pid: cmd.Process.Pid, Port: port, Token: token, Sig: sig}
	b, _ := json.Marshal(st)
	if err := os.WriteFile(statePath, b, 0o600); err != nil {
		killPidGroup(st.Pid)
		return 0, "", err
	}
	go func() { _ = cmd.Wait() }() // reap it if it dies while this process runs
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); {
		if warmHealthOK(port, token) {
			return port, token, nil
		}
		if !pidAlive(st.Pid) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	stopWarmLocal(statePath)
	return 0, "", errors.New("warm JVM did not become healthy (see " + logf.Name() + ")")
}

// runLocalWarm verifies one file in slot's warm JVM. A run past the deadline
// kills the JVM and its solvers, as the cold path does; a JVM that died
// mid-run is restarted once.
func runLocalWarm(slot int, vprPath string, vpr []byte, z3dir string, extra ...string) siliconResult {
	jar := defaultSiliconJar()
	z3Exe := defaultHostZ3Exe(z3dir)
	if jar == "" || z3Exe == "" {
		return runLocalSilicon(vprPath, z3dir, extra...) // it says what is missing
	}
	statePath := filepath.Join(warmLocalDir(), "slot-"+strconv.Itoa(slot)+".json")
	args := append([]string{"--logLevel", "ERROR", "--z3Exe", z3Exe}, extra...)
	var payload bytes.Buffer
	payload.WriteString(strings.Join(args, "\t"))
	payload.WriteByte('\n')
	payload.Write(vpr)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		port, token, err := ensureWarmLocal(slot, jar, z3Exe)
		if err != nil {
			return siliconResult{code: -1, stderr: err.Error(), text: err.Error()}
		}
		ctx, cancel := context.WithTimeout(context.Background(), siliconLimit())
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/verify", port), bytes.NewReader(payload.Bytes()))
		if err != nil {
			cancel()
			return siliconResult{code: -1, stderr: err.Error(), text: err.Error()}
		}
		req.Header.Set("X-Gnoprove-Token", token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			stopWarmLocal(statePath)
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return siliconResult{code: -1, timedOut: true, stderr: err.Error(),
					text: "Interaction with prover timed out after " + siliconLimit().String() + "\n"}
			}
			lastErr = err
			continue
		}
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
		cancel()
		if timedOut {
			stopWarmLocal(statePath)
			return siliconResult{code: -1, timedOut: true,
				text: "Interaction with prover timed out after " + siliconLimit().String() + "\n"}
		}
		if readErr != nil {
			lastErr = readErr
			stopWarmLocal(statePath)
			continue
		}
		if resp.StatusCode != 200 {
			msg := fmt.Sprintf("warm silicon HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
			return siliconResult{code: -1, stderr: msg, text: msg}
		}
		r, err := parseWarmResponse(raw)
		if err != nil {
			return siliconResult{code: -1, stderr: err.Error(), text: err.Error()}
		}
		base := filepath.Base(vprPath)
		r.text = rewriteWarmTempName(r.text, base)
		r.stderr = rewriteWarmTempName(r.stderr, base)
		return r
	}
	return siliconResult{code: -1, stderr: lastErr.Error(), text: lastErr.Error()}
}

// stopAllWarmLocal stops every slot's warm JVM; it returns how many it found.
func stopAllWarmLocal() int {
	paths, _ := filepath.Glob(filepath.Join(warmLocalDir(), "slot-*.json"))
	for _, p := range paths {
		stopWarmLocal(p)
	}
	return len(paths)
}

// warmLocalHealthy gives a live JVM a few seconds: one stalled by a GC or a
// swapping machine is worth more than a cold start.
func warmLocalHealthy(port int, token string) bool {
	for i := 0; i < 5; i++ {
		if warmHealthOK(port, token) {
			return true
		}
		time.Sleep(time.Second)
	}
	return false
}
