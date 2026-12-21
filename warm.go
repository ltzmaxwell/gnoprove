package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// warmMode reuses a persistent Docker container running an in-JVM HTTP wrapper
// around SiliconFrontend so repeated verifications skip Docker container
// creation and JVM/Scala startup (~3-4x faster on warm runs).
var warmMode bool

const warmContainerPort = 18765

const warmSiliconJava = `
import com.sun.net.httpserver.HttpServer;
import com.sun.net.httpserver.HttpExchange;
import viper.silicon.SiliconFrontend;
import viper.silicon.SiliconRunner$;
import viper.silver.reporter.StdIOReporter;
import java.io.*;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.concurrent.atomic.AtomicLong;

public class WarmSilicon {
    private static final Object LOCK = new Object();
    private static final AtomicLong SEQ = new AtomicLong(0);
    private static final String TOKEN = System.getenv("GNOPROVE_WARM_TOKEN") != null ? System.getenv("GNOPROVE_WARM_TOKEN") : "";

    private static boolean authOK(HttpExchange ex) throws IOException {
        if (TOKEN.isEmpty()) {
            ex.sendResponseHeaders(403, -1);
            return false;
        }
        String got = ex.getRequestHeaders().getFirst("X-Gnoprove-Token");
        if (got == null || !java.security.MessageDigest.isEqual(
                TOKEN.getBytes(StandardCharsets.UTF_8),
                got.getBytes(StandardCharsets.UTF_8))) {
            ex.sendResponseHeaders(403, -1);
            return false;
        }
        return true;
    }

    // One stream for the JVM's life, pointed at the current request's buffer:
    // Silicon's worker threads keep the stream they first saw, so a stream
    // per request would send later requests' errors to a closed one.
    static final class Switch extends OutputStream {
        volatile OutputStream to = OutputStream.nullOutputStream();
        public void write(int b) throws IOException { to.write(b); }
        public void write(byte[] b, int o, int n) throws IOException { to.write(b, o, n); }
    }
    private static final Switch OUT = new Switch(), ERR = new Switch();
    private static final PrintStream POUT = new PrintStream(OUT, true, StandardCharsets.UTF_8);
    private static final PrintStream PERR = new PrintStream(ERR, true, StandardCharsets.UTF_8);

    public static void main(String[] args) throws Exception {
        int port = Integer.parseInt(args.length > 0 ? args[0] : "18765");
        String bind = args.length > 1 ? args[1] : "0.0.0.0";
        PrintStream console = System.out;
        System.setOut(POUT);
        System.setErr(PERR);
        HttpServer srv = HttpServer.create(new InetSocketAddress(bind, port), 32);
        srv.createContext("/health", ex -> {
            if (!authOK(ex)) return;
            byte[] ok = "ok\n".getBytes(StandardCharsets.UTF_8);
            ex.sendResponseHeaders(200, ok.length);
            try (OutputStream os = ex.getResponseBody()) { os.write(ok); }
        });
        srv.createContext("/verify", WarmSilicon::handleVerify);
        srv.setExecutor(java.util.concurrent.Executors.newFixedThreadPool(4)); // /health answers while a proof runs
        srv.start();
        console.println("WarmSilicon listening on " + bind + ":" + port);
        console.flush();
    }

    private static void handleVerify(HttpExchange ex) throws IOException {
        if (!authOK(ex)) return;
        if (!"POST".equalsIgnoreCase(ex.getRequestMethod())) {
            ex.sendResponseHeaders(405, -1);
            return;
        }
        byte[] raw = ex.getRequestBody().readAllBytes();
        String body = new String(raw, StandardCharsets.UTF_8);
        int nl = body.indexOf('\n');
        if (nl < 0) {
            byte[] err = "bad request: missing header line\n".getBytes(StandardCharsets.UTF_8);
            ex.sendResponseHeaders(400, err.length);
            try (OutputStream os = ex.getResponseBody()) { os.write(err); }
            return;
        }
        String header = body.substring(0, nl);
        String vpr = body.substring(nl + 1);
        List<String> argList = new ArrayList<>();
        for (String tok : header.split("\t")) {
            if (!tok.isEmpty()) argList.add(tok);
        }

        long id = SEQ.incrementAndGet();
        Path tmp = Files.createTempFile("warm_" + id + "_", ".vpr");
        Files.writeString(tmp, vpr, StandardCharsets.UTF_8);
        argList.add(tmp.toString());
        String[] sArgs = argList.toArray(new String[0]);

        ByteArrayOutputStream outBuf = new ByteArrayOutputStream();
        ByteArrayOutputStream errBuf = new ByteArrayOutputStream();
        int code = 0;
        synchronized (LOCK) {
            OUT.to = outBuf;
            ERR.to = errBuf;
            try {
                // The code is Silicon's own verdict, as the command line exits
                // with it: text lost on the way cannot turn a failure into a pass.
                code = scala.Console$.MODULE$.withOut(POUT, () -> scala.Console$.MODULE$.withErr(PERR, () -> {
                    var fe = new SiliconFrontend(StdIOReporter.apply("silicon", true), SiliconRunner$.MODULE$.logger());
                    try {
                        fe.execute(scala.Predef$.MODULE$.wrapRefArray(sArgs).toSeq(), scala.Option$.MODULE$.empty());
                        fe.specifyAppExitCode();
                        return fe.appExitCode();
                    } finally {
                        if (fe.verifier() != null) fe.verifier().stop(); // its Z3 processes, as an exit would
                    }
                }));
                POUT.flush();
                PERR.flush();
            } catch (Throwable t) {
                code = 1;
                t.printStackTrace(new PrintStream(errBuf, true, StandardCharsets.UTF_8));
            } finally {
                OUT.to = OutputStream.nullOutputStream();
                ERR.to = OutputStream.nullOutputStream();
                try { Files.deleteIfExists(tmp); } catch (IOException ignored) {}
            }
        }

        byte[] outBytes = outBuf.toByteArray();
        byte[] errBytes = errBuf.toByteArray();
        byte[] hdr = (code + "\n" + outBytes.length + "\n").getBytes(StandardCharsets.UTF_8);
        byte[] respBytes = new byte[hdr.length + outBytes.length + errBytes.length];
        System.arraycopy(hdr, 0, respBytes, 0, hdr.length);
        System.arraycopy(outBytes, 0, respBytes, hdr.length, outBytes.length);
        System.arraycopy(errBytes, 0, respBytes, hdr.length + outBytes.length, errBytes.length);
        ex.getResponseHeaders().set("Content-Type", "text/plain; charset=utf-8");
        ex.sendResponseHeaders(200, respBytes.length);
        try (OutputStream os = ex.getResponseBody()) { os.write(respBytes); }
    }
}
`

func warmContainerKey(img, z3dir string) (name string, hostPort int) {
	absZ3 := ""
	if z3dir != "" {
		if a, err := filepath.Abs(z3dir); err == nil {
			absZ3 = a
		}
	}
	sum := sha256.Sum256([]byte(img + "|" + absZ3))
	tag := hex.EncodeToString(sum[:6])
	// Deterministic port in [18765, 19764] per (image, z3dir) pair.
	offset := (int(sum[0])<<8 | int(sum[1])) % 1000
	return "gnoprove-warm-" + tag, warmContainerPort + offset
}

func newWarmToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())))
		return hex.EncodeToString(sum[:])
	}
	return hex.EncodeToString(b[:])
}

func warmHealthOK(port int, token string) bool {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/health", port), nil)
	if err != nil {
		return false
	}
	if token != "" {
		req.Header.Set("X-Gnoprove-Token", token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == 200
}

func warmContainerRunning(name string) bool {
	out, err := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", name).Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

func ensureWarmContainer(img, z3dir string) (string, int, string, error) {
	name, port := warmContainerKey(img, z3dir)
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	warmDir := filepath.Join(cacheDir, "gnoprove-warm")
	tokenPath := filepath.Join(warmDir, name+".token")
	if b, err := os.ReadFile(tokenPath); err == nil {
		tok := strings.TrimSpace(string(b))
		if tok != "" && warmContainerRunning(name) && warmHealthOK(port, tok) {
			return name, port, tok, nil
		}
	}
	// Remove any stopped/stale container with the same name.
	_ = exec.Command("docker", "rm", "-f", name).Run()

	// Write WarmSilicon.java into user cache dir so Docker can bind-mount it cleanly.
	if err := os.MkdirAll(warmDir, 0o700); err != nil {
		return "", 0, "", err
	}
	javaPath := filepath.Join(warmDir, "WarmSilicon.java")
	if err := os.WriteFile(javaPath, []byte(warmSiliconJava), 0o644); err != nil {
		return "", 0, "", err
	}
	token := newWarmToken()
	if err := os.WriteFile(tokenPath, []byte(token+"\n"), 0o600); err != nil {
		return "", 0, "", err
	}

	// Clear any stale/exited container with the same name and wait for
	// Docker's async --rm teardown to finish before starting fresh.
	_ = exec.Command("docker", "rm", "-f", name).Run()
	for waitEnd := time.Now().Add(5 * time.Second); time.Now().Before(waitEnd); {
		if err := exec.Command("docker", "inspect", name).Run(); err != nil {
			break
		}
		_ = exec.Command("docker", "rm", "-f", name).Run()
		time.Sleep(250 * time.Millisecond)
	}

	args := []string{
		"run", "-d", "--rm",
		"--name", name,
		"--platform", "linux/amd64",
		"-e", "GNOPROVE_WARM_TOKEN=" + token,
		"-p", fmt.Sprintf("127.0.0.1:%d:%d", port, warmContainerPort),
		"-v", warmDir + ":/warm:ro",
	}
	if z3dir != "" {
		abs, err := filepath.Abs(z3dir)
		if err != nil {
			return "", 0, "", err
		}
		args = append(args, "-v", abs+":/z3new:ro")
	}
	args = append(args,
		"--entrypoint", "java",
		img,
		"-Xss128m", "-cp", "/gobra/gobra.jar",
		"/warm/WarmSilicon.java", strconv.Itoa(warmContainerPort),
	)
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		return "", 0, "", fmt.Errorf("start warm silicon container: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if warmHealthOK(port, token) {
			return name, port, token, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	_ = exec.Command("docker", "rm", "-f", name).Run()
	return "", 0, "", errors.New("warm silicon container did not become healthy within 30s")
}

// parseWarmResponse decodes WarmSilicon's `<code>\n<outLen>\n<stdout><stderr>` payload.
func parseWarmResponse(raw []byte) (siliconResult, error) {
	s := string(raw)
	nl1 := strings.IndexByte(s, '\n')
	if nl1 < 0 {
		return siliconResult{}, errors.New("malformed warm response: missing exit code")
	}
	code, err := strconv.Atoi(strings.TrimSpace(s[:nl1]))
	if err != nil {
		return siliconResult{}, fmt.Errorf("malformed warm exit code: %w", err)
	}
	rest := s[nl1+1:]
	nl2 := strings.IndexByte(rest, '\n')
	if nl2 < 0 {
		return siliconResult{}, errors.New("malformed warm response: missing stdout length")
	}
	outLen, err := strconv.Atoi(strings.TrimSpace(rest[:nl2]))
	if err != nil || outLen < 0 || nl2+1+outLen > len(rest) {
		return siliconResult{}, errors.New("malformed warm stdout length")
	}
	stdout := rest[nl2+1 : nl2+1+outLen]
	stderr := rest[nl2+1+outLen:]
	return siliconResult{
		text:   stdout + stderr,
		stderr: stderr,
		code:   code,
	}, nil
}

// buildWarmPayload builds the `arg1\targ2\t...\n<vpr>` request body.
func buildWarmPayload(z3dir string, extra []string, vpr []byte) []byte {
	z3exe := "/usr/bin/z3"
	if z3dir != "" {
		z3exe = "/z3new/z3"
	}
	args := []string{"--logLevel", "ERROR", "--z3Exe", z3exe}
	args = append(args, extra...)
	var buf bytes.Buffer
	buf.WriteString(strings.Join(args, "\t"))
	buf.WriteByte('\n')
	buf.Write(vpr)
	return buf.Bytes()
}

func runWarmSilicon(vprPath string, vpr []byte, z3dir string, extra ...string) siliconResult {
	payload := buildWarmPayload(z3dir, extra, vpr)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		name, port, token, err := ensureWarmContainer(image, z3dir)
		if err != nil {
			return siliconResult{code: -1, stderr: err.Error(), text: err.Error(), z3: z3dir}
		}
		ctx, cancel := context.WithTimeout(context.Background(), siliconLimit())
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/verify", port), bytes.NewReader(payload))
		if err != nil {
			cancel()
			return siliconResult{code: -1, stderr: err.Error(), text: err.Error(), z3: z3dir}
		}
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		req.Header.Set("X-Gnoprove-Token", token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				// Kill the hung warm container so subsequent runs start clean.
				_ = exec.Command("docker", "rm", "-f", name).Run()
				return siliconResult{
					code:     -1,
					timedOut: true,
					text:     "Interaction with prover timed out after " + siliconLimit().String() + "\n",
					stderr:   err.Error(),
					z3:       z3dir,
				}
			}
			// A long warm session can OOM/crash the JVM mid-request (EOF / reset).
			// Tear down the dead container and retry once in a fresh warm container.
			lastErr = err
			_ = exec.Command("docker", "rm", "-f", name).Run()
			continue
		}
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			_ = exec.Command("docker", "rm", "-f", name).Run()
			continue
		}
		if resp.StatusCode != 200 {
			msg := fmt.Sprintf("warm silicon HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
			return siliconResult{code: -1, stderr: msg, text: msg, z3: z3dir}
		}
		r, err := parseWarmResponse(raw)
		if err != nil {
			return siliconResult{code: -1, stderr: err.Error(), text: err.Error(), z3: z3dir}
		}
		// Rewrite temporary container path `/tmp/warm_<n>.vpr` back to the caller's basename
		// so line/file diagnostics match cold docker runs identically.
		base := filepath.Base(vprPath)
		r.text = rewriteWarmTempName(r.text, base)
		r.stderr = rewriteWarmTempName(r.stderr, base)
		r.z3 = z3dir
		return r
	}
	return siliconResult{code: -1, stderr: lastErr.Error(), text: lastErr.Error(), z3: z3dir}
}

// warmTempRe is the server's temporary file, with any folder before it.
var warmTempRe = regexp.MustCompile(`(?:[^\s()]*/)?\bwarm_\d+(?:_\d+)?\.vpr`)

// rewriteWarmTempName names the caller's file where the server named its copy.
func rewriteWarmTempName(s, base string) string {
	return warmTempRe.ReplaceAllLiteralString(s, base)
}

func stopWarmContainers() (int, error) {
	out, err := exec.Command("docker", "ps", "-a", "--filter", "name=^/gnoprove-warm-", "--format", "{{.Names}}").Output()
	if err != nil {
		return 0, err
	}
	names := strings.Fields(string(out))
	if len(names) == 0 {
		return 0, nil
	}
	args := append([]string{"rm", "-f"}, names...)
	if err := exec.Command("docker", args...).Run(); err != nil {
		return 0, err
	}
	return len(names), nil
}
