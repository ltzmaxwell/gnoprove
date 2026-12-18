package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// localSolver enables native host-JVM Silicon execution (-local), bypassing
// Docker completely when Java, a Silicon/Gobra JAR, and a native host Z3 are
// installed (see `sh get-solver.sh` and `gnoprove -doctor`).
var localSolver bool

// localRunner is runLocalSilicon's test hook.
var localRunner = execLocalJava

var (
	jarDigestMu    sync.Mutex
	jarDigestCache = map[string]string{}
)

// defaultSiliconJar locates a host Silicon/Gobra JAR from $GNOPROVE_SILICON_JAR,
// ~/.gnoprove/silicon/gobra.jar, or ~/.gnoprove/silicon/silicon.jar.
func defaultSiliconJar() string {
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("GNOPROVE_SILICON_JAR")); env != "" {
		candidates = append(candidates, env)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".gnoprove", "silicon", "gobra.jar"),
			filepath.Join(home, ".gnoprove", "silicon", "silicon.jar"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// defaultHostZ3Exe locates a native host Z3 executable for -local mode.
// On Linux, ~/.gnoprove/z3/bin/z3 is also usable natively; on macOS/Windows it
// prefers $GNOPROVE_HOST_Z3, ~/.gnoprove/z3-host/bin/z3, or `z3` on PATH.
func defaultHostZ3Exe(z3dir string) string {
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("GNOPROVE_HOST_Z3")); env != "" {
		candidates = append(candidates, env)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".gnoprove", "z3-host", "bin", "z3"))
		if runtime.GOOS == "linux" {
			candidates = append(candidates, filepath.Join(home, ".gnoprove", "z3", "bin", "z3"))
		}
	}
	if runtime.GOOS == "linux" && z3dir != "" {
		candidates = append(candidates, filepath.Join(z3dir, "z3"))
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath("z3"); err == nil {
		return p
	}
	return ""
}

// localJarDigest returns a deterministic content digest for a local Silicon JAR
// so local-JVM verdicts are cached cleanly without colliding with Docker digests.
func localJarDigest(jarPath string) string {
	if jarPath == "" {
		return ""
	}
	jarDigestMu.Lock()
	if d, ok := jarDigestCache[jarPath]; ok {
		jarDigestMu.Unlock()
		return d
	}
	jarDigestMu.Unlock()

	f, err := os.Open(jarPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	d := "local-jar:sha256:" + hex.EncodeToString(h.Sum(nil))
	jarDigestMu.Lock()
	jarDigestCache[jarPath] = d
	jarDigestMu.Unlock()
	return d
}

// localSiliconArgs builds the host `java` argument list for running Silicon natively.
func localSiliconArgs(vprPath, jarPath, z3Exe string, extra ...string) []string {
	args := []string{
		"-Xss128m",
		"-cp", jarPath,
		"viper.silicon.SiliconRunner",
		"--logLevel", "ERROR",
	}
	if z3Exe != "" {
		args = append(args, "--z3Exe", z3Exe)
	}
	args = append(args, extra...)
	args = append(args, vprPath)
	return args
}

func execLocalJava(args []string) siliconResult {
	javaBin, err := exec.LookPath("java")
	if err != nil {
		return siliconResult{
			text: "local solver error: `java` not found on PATH (install JDK 17+ or run without -local to use Docker)\n",
			code: -1,
		}
	}
	return runGroup(javaBin, args)
}

// runGroup runs bin under siliconLimit and, however it ends, kills what it
// left behind: a JVM killed on the deadline leaves its Z3 children running.
func runGroup(bin string, args []string) siliconResult {
	ctx, cancel := context.WithTimeout(context.Background(), siliconLimit())
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	ownGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	killGroup(cmd)
	if ctx.Err() == context.DeadlineExceeded {
		return siliconResult{text: buf.String(), code: -1, timedOut: true}
	}
	code := 0
	if err != nil {
		code = 1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	return siliconResult{text: buf.String(), code: code}
}

func runLocalSilicon(vprPath, z3dir string, extra ...string) siliconResult {
	jar := defaultSiliconJar()
	if jar == "" {
		return siliconResult{
			text: "local solver error: silicon/gobra JAR not found (run `sh get-solver.sh` or set GNOPROVE_SILICON_JAR)\n",
			code: -1,
		}
	}
	z3Exe := defaultHostZ3Exe(z3dir)
	if z3Exe == "" {
		return siliconResult{
			text: "local solver error: native host `z3` binary not found (run `sh get-solver.sh` or set GNOPROVE_HOST_Z3)\n",
			code: -1,
		}
	}
	args := localSiliconArgs(vprPath, jar, z3Exe, extra...)
	return localRunner(args)
}

// runDoctor inspects the local machine for every dependency used by gnoprove
// (Go, Docker + pinned Silicon image, Linux Z3, native no-Docker JVM/Silicon/Z3,
// gno binary, GNOROOT, and Lean 4) and prints actionable 1-line fixes.
func runDoctor(z3dir, gnoBin string, w io.Writer) int {
	fmt.Fprintf(w, "gnoprove doctor (%s, %s/%s)\n\n", proverVersion(), runtime.GOOS, runtime.GOARCH)

	checkLine := func(ok bool, warn bool, name, detail, fix string) {
		tag := "[OK]  "
		if !ok && warn {
			tag = "[WARN]"
		} else if !ok {
			tag = "[MISS]"
		}
		fmt.Fprintf(w, "  %s %-22s %s\n", tag, name, detail)
		if !ok && fix != "" {
			fmt.Fprintf(w, "         fix: %s\n", fix)
		}
	}

	// 1. Go
	if goPath, err := exec.LookPath("go"); err == nil {
		out, _ := exec.Command(goPath, "version").CombinedOutput()
		checkLine(true, false, "Go toolchain", strings.TrimSpace(string(out)), "")
	} else {
		checkLine(false, true, "Go toolchain", "not on PATH", "install Go 1.25+ from https://go.dev/dl/")
	}

	// 2. Docker + pinned Silicon image
	dockerOK := false
	if dk, err := exec.LookPath("docker"); err == nil {
		if err := exec.Command(dk, "info").Run(); err == nil {
			if exec.Command(dk, "image", "inspect", image).Run() == nil {
				dockerOK = true
				checkLine(true, false, "Docker + Silicon", "daemon running, pinned image present", "")
			} else {
				checkLine(false, true, "Docker + Silicon", "daemon running, pinned image not yet pulled", "docker pull "+image)
			}
		} else {
			checkLine(false, true, "Docker + Silicon", "docker found, daemon not running", "start Docker Desktop or use -local mode (`sh get-solver.sh`)")
		}
	} else {
		checkLine(false, true, "Docker + Silicon", "docker not found on PATH", "install Docker or use -local mode (`sh get-solver.sh`)")
	}

	// 3. Pinned Linux Z3 (for Docker container)
	if z3dir != "" {
		checkLine(true, false, "Container Z3 (-z3)", fmt.Sprintf("%s (%s)", z3dir, z3Label(z3dir)), "")
	} else {
		checkLine(false, true, "Container Z3 (-z3)", "not installed (container falls back to Z3 4.16)", "sh get-z3.sh")
	}

	// 4. Native No-Docker solver (-local)
	javaPath, javaErr := exec.LookPath("java")
	jarPath := defaultSiliconJar()
	hostZ3 := defaultHostZ3Exe(z3dir)
	localOK := javaErr == nil && jarPath != "" && hostZ3 != ""
	if localOK {
		checkLine(true, false, "Local solver (-local)", fmt.Sprintf("java + %s + %s", filepath.Base(jarPath), hostZ3), "")
	} else {
		var missing []string
		if javaErr != nil {
			missing = append(missing, "java")
		}
		if jarPath == "" {
			missing = append(missing, "silicon/gobra JAR")
		}
		if hostZ3 == "" {
			missing = append(missing, "host z3")
		}
		checkLine(false, true, "Local solver (-local)", "missing: "+strings.Join(missing, ", "), "sh get-solver.sh")
	}
	_ = javaPath

	// 5. gno CLI + GNOROOT
	if g := findGnoBinary(gnoBin); g != "" {
		checkLine(true, false, "gno CLI (-repro-run)", g, "")
	} else {
		checkLine(false, true, "gno CLI (-repro-run)", "not found (optional; needed only for -repro-run)", "set GNOBIN=/path/to/gno or install gno on PATH")
	}
	if root := os.Getenv("GNOROOT"); root != "" {
		checkLine(true, false, "GNOROOT", root, "")
	} else {
		checkLine(false, true, "GNOROOT", "unset (only needed when importing gno.land/... packages outside a gno checkout)", "export GNOROOT=/path/to/gno")
	}

	// 6. Lean 4 (optional companion proofs)
	if lp, err := exec.LookPath("lean"); err == nil {
		out, _ := exec.Command(lp, "--version").CombinedOutput()
		first := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
		checkLine(true, false, "Lean 4 (companion)", first, "")
	} else {
		checkLine(false, true, "Lean 4 (companion)", "not on PATH (optional; for lean/ hybrid bit-level proofs & -lean-manifest)", "install elan from https://elan.lean-lang.org/")
	}

	fmt.Fprintln(w)
	switch {
	case dockerOK && localOK:
		fmt.Fprintln(w, "Summary: READY (both Docker and no-Docker -local verification available).")
		return 0
	case dockerOK:
		fmt.Fprintln(w, "Summary: READY (Docker verification available; run `sh get-solver.sh` to also enable -local no-Docker mode).")
		return 0
	case localOK:
		fmt.Fprintln(w, "Summary: READY (no-Docker -local verification available).")
		return 0
	default:
		fmt.Fprintln(w, "Summary: NOT READY — install Docker or run `sh get-solver.sh` for -local mode.")
		return 1
	}
}
