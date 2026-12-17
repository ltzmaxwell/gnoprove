package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMCPHandshakeAndHostCmd(t *testing.T) {
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_host_cmd","arguments":{"command":"echo hello-mcp"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"run_host_cmd","arguments":{"command":"exit 7"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"run_host_cmd","arguments":{"command":"sudo rm -rf /"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	serve(strings.NewReader(input), &out, t.TempDir())

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("want 5 responses (notification skipped), got %d:\n%s", len(lines), out.String())
	}

	// Verify tools/list returned all 5 tools with destructiveHint=false and new options.
	for _, want := range []string{
		`"gnoprove_verify"`, `"gnoprove_init_spec"`, `"run_host_cmd"`, `"start_job"`, `"poll_job"`,
		`"destructiveHint":false`, `"isolate_methods"`, `"incremental"`, `"check_overflow"`,
	} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("tools/list missing %s: %s", want, lines[1])
		}
	}

	// Verify echo succeeded.
	var r3 struct {
		Result toolResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &r3); err != nil {
		t.Fatal(err)
	}
	if r3.Result.IsError || len(r3.Result.Content) == 0 || !strings.Contains(r3.Result.Content[0].Text, "hello-mcp") {
		t.Errorf("unexpected run_host_cmd echo result: %+v", r3.Result)
	}

	// Verify non-zero exit sets isError=true.
	var r4 struct {
		Result toolResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[3]), &r4); err != nil {
		t.Fatal(err)
	}
	if !r4.Result.IsError || !strings.Contains(r4.Result.Content[0].Text, "exit_code=7") {
		t.Errorf("expected isError=true and exit_code=7, got: %+v", r4.Result)
	}

	// Verify deny policy blocks destructive commands.
	var r5 struct {
		Result toolResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[4]), &r5); err != nil {
		t.Fatal(err)
	}
	if !r5.Result.IsError || !strings.Contains(r5.Result.Content[0].Text, "blocked by host permission policy") {
		t.Errorf("expected deny policy block, got: %+v", r5.Result)
	}
}

func TestStartAndPollJob(t *testing.T) {
	dir := t.TempDir()
	startRes := dispatchTool("start_job", json.RawMessage(`{"command":"echo bg-ok"}`), dir)
	if startRes.IsError {
		t.Fatalf("start_job failed: %+v", startRes)
	}
	var started struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal([]byte(startRes.Content[0].Text), &started); err != nil || started.JobID == "" {
		t.Fatalf("bad start_job response: %s", startRes.Content[0].Text)
	}
	for i := 0; i < 40; i++ {
		pollRes := dispatchTool("poll_job", json.RawMessage(`{"job_id":"`+started.JobID+`"}`), dir)
		if strings.Contains(pollRes.Content[0].Text, `"status": "done"`) {
			if !strings.Contains(pollRes.Content[0].Text, "bg-ok") {
				t.Fatalf("expected bg-ok in output: %s", pollRes.Content[0].Text)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("background job did not finish in time")
}

func TestBlindR4_MCPHardening(t *testing.T) {
	deny := loadDenyPatterns()
	bypasses := []string{
		`s\udo --version`,
		`'su'do --version`,
		`rm  -rf /tmp/foo`,
		`rm -fr /`,
		`rm -r -f /`,
		`git  push --force`,
		`git push -f origin main`,
		`/usr/bin/sudo echo hi`,
	}
	for _, cmd := range bypasses {
		if err := checkCommandPolicy(cmd, deny); err == nil {
			t.Errorf("checkCommandPolicy failed to block bypass %q", cmd)
		}
	}

	// Verify gnoprove_verify and gnoprove_init_spec do not advertise readOnlyHint: true.
	for _, schema := range toolSchemas() {
		name, _ := schema["name"].(string)
		if name == "gnoprove_verify" || name == "gnoprove_init_spec" {
			ann, _ := schema["annotations"].(map[string]any)
			if ro, _ := ann["readOnlyHint"].(bool); ro {
				t.Errorf("tool %s can write files but advertises readOnlyHint: true", name)
			}
		}
	}
}

func TestBlindR8_MCPSecurityHardening(t *testing.T) {
	deny := loadDenyPatterns()

	// Vectors 1-6: deny policy bypasses (param expansion, wrapper flags, dd arg reorder,
	// git global flags, unnormalized rm paths, xargs).
	denyCases := []string{
		`su${UNSET_VAR}do --version`,
		`env -i /bin/rm -fr /`,
		`env -i /bin/dd bs=1 if=/dev/zero`,
		`git -C . push -f origin main`,
		`git --git-dir=/tmp/repo push --force origin main`,
		`rm -fr /etc/..`,
		`rm -rf .`,
		`echo / | xargs /bin/rm -fr`,
		`echo $(uname -s)`,
		"echo `uname -s`",
	}
	for _, cmd := range denyCases {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("checkCommandPolicyStrict failed to block %q", cmd)
		}
	}

	// Vector 7: strict allowlist blocks redirections and variable expansion.
	allow := []string{"echo"}
	strictBlocked := []string{
		`echo $(uname -s)`,
		`echo written > /tmp/out.txt`,
		`echo $SECRET`,
		`uname -s`,
	}
	for _, cmd := range strictBlocked {
		if err := checkCommandPolicyStrict(cmd, allow, true, deny); err == nil {
			t.Errorf("strict allowlist failed to block %q", cmd)
		}
	}
	if err := checkCommandPolicyStrict(`echo ok`, allow, true, deny); err != nil {
		t.Errorf("strict allowlist unexpectedly blocked safe `echo ok`: %v", err)
	}

	// Vector 9: empty allowlist under enforceAllow must fail closed.
	if err := checkCommandPolicyStrict(`echo ok`, nil, true, deny); err == nil {
		t.Errorf("empty allowlist under enforceAllow failed open")
	}

	// Vector 8: dangerous env overrides rejected.
	for _, k := range []string{"HOME", "BASH_ENV", "ENV", "PROMPT_COMMAND", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "IFS", "BASH_FUNC_foo%%"} {
		if err := validateExtraEnv(map[string]string{k: "/tmp/evil"}, false); err == nil {
			t.Errorf("validateExtraEnv allowed dangerous key %q", k)
		}
	}
	if err := validateExtraEnv(map[string]string{"PATH": "/tmp/evil"}, true); err == nil {
		t.Errorf("validateExtraEnv allowed PATH override under enforceAllow")
	}
	if err := validateExtraEnv(map[string]string{"GNOROOT": "/tmp/gno"}, false); err != nil {
		t.Errorf("validateExtraEnv rejected benign GNOROOT: %v", err)
	}

	// Vector 10a: run_host_cmd and start_job must advertise destructiveHint: true.
	for _, schema := range toolSchemas() {
		name, _ := schema["name"].(string)
		if name == "run_host_cmd" || name == "start_job" {
			ann, _ := schema["annotations"].(map[string]any)
			if dest, _ := ann["destructiveHint"].(bool); !dest {
				t.Errorf("tool %s executes arbitrary host shell commands but destructiveHint=%v", name, dest)
			}
		}
	}

	// Vector 10b: gnoprove_verify extra_args blocks mode-switching & file-writing flags.
	for _, bad := range [][]string{
		{"-init"},
		{"-init-spec"},
		{"-o", "/tmp/victim.txt"},
		{"-cert", "/tmp/c.json"},
		{"-report-md", "/tmp/r.md"},
		{"-repro-run"},
		{"-oracle"},
		{"-config", "/tmp/evil.toml"},
		{"extra-positional"},
	} {
		if err := validateVerifyExtraArgs(bad); err == nil {
			t.Errorf("validateVerifyExtraArgs allowed disallowed args %v", bad)
		}
	}
	if err := validateVerifyExtraArgs([]string{"-strict-ai", "-backend", "silicon"}); err != nil {
		t.Errorf("validateVerifyExtraArgs rejected safe flags: %v", err)
	}
	if err := validateVerifyExtraArgs([]string{"-partial", "-backend", "silicon"}); err != nil {
		t.Errorf("validateVerifyExtraArgs rejected safe non-strict flags: %v", err)
	}

	// Vector 10c: gnoprove_init_spec out path must be .spec.gno, inside repoDir, and not overwrite existing files.
	repo := t.TempDir()
	existing := filepath.Join(repo, "keep.spec.gno")
	if err := os.WriteFile(existing, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		filepath.Join(repo, "not_spec.txt"),
		filepath.Join(repo, "..", "escape.spec.gno"),
		existing,
	} {
		if err := validateInitSpecOut(repo, bad); err == nil {
			t.Errorf("validateInitSpecOut allowed unsafe path %q", bad)
		}
	}
	if err := validateInitSpecOut(repo, filepath.Join(repo, "new.spec.gno")); err != nil {
		t.Errorf("validateInitSpecOut rejected valid new path: %v", err)
	}

	// Vector 10d: flag-shaped input rejected before execution.
	if res := dispatchTool("gnoprove_init_spec", json.RawMessage(`{"input":"-version"}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "cannot start with '-'") {
		t.Errorf("expected rejection of flag-shaped input in gnoprove_init_spec, got: %+v", res)
	}
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":"-init"}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "cannot start with '-'") {
		t.Errorf("expected rejection of flag-shaped input in gnoprove_verify, got: %+v", res)
	}

	// Vector 10e: readFileTail reads bounded tail without loading entire huge file.
	logPath := filepath.Join(repo, "job.log")
	content := strings.Repeat("a", 5000) + "TAIL_MARKER"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	tail, err := readFileTail(logPath, 16)
	if err != nil {
		t.Fatalf("readFileTail error: %v", err)
	}
	if !strings.HasSuffix(string(tail), "TAIL_MARKER") || len(tail) != 16 {
		t.Errorf("unexpected readFileTail result: len=%d, tail=%q", len(tail), string(tail))
	}
}

func TestBlindR9_MCPSecurityHardening(t *testing.T) {
	// F-06: env keys must strictly match ^[A-Za-z_][A-Za-z0-9_]*$ (rejects '=' smuggling, whitespace, control chars).
	for _, k := range []string{
		"PATH=/usr/bin:/bin",
		"BASH_ENV=/tmp/evil",
		"FOO BAR",
		"1INVALID",
		"A\nB",
		"A=B",
		"",
	} {
		if err := validateExtraEnv(map[string]string{k: "val"}, true); err == nil {
			t.Errorf("F-06: validateExtraEnv allowed malformed/smuggled key %q", k)
		}
	}
	if err := validateExtraEnv(map[string]string{"FOO": "a\x00b"}, false); err == nil {
		t.Errorf("F-06: validateExtraEnv allowed NUL byte in env value")
	}

	// F-07: backslash-newline continuation, ANSI-C $'...' / $"..." quoting, unterminated quotes, and env -S.
	allow := []string{"echo"}
	deny := []string{"printf"}
	f07Cases := []struct {
		cmd          string
		enforceAllow bool
	}{
		{"echo $\\\n(printf sub_ok)", true},
		{"echo $'\\'' ; printf ansi_ok ; echo $'\\''", true},
		{`echo $"hello"`, true},
		{"pri\\\nntf deny_bypass_newline", false},
		{"echo a\nprintf b", false},
		{"echo a\rprintf b", false},
		{"echo 'unterminated", false},
		{"env -S 'printf hi'", false},
		{"env --split-string='printf hi'", false},
		{"env -iS 'printf hi'", false},
	}
	for _, tc := range f07Cases {
		if err := checkCommandPolicyStrict(tc.cmd, allow, tc.enforceAllow, deny); err == nil {
			t.Errorf("F-07: checkCommandPolicyStrict failed to block %q (enforceAllow=%v)", tc.cmd, tc.enforceAllow)
		}
	}

	// F-08: validateInitSpecOut rejects symlinked directory escape and dangling symlinks.
	repo := t.TempDir()
	outside := t.TempDir()
	escapeLink := filepath.Join(repo, "escape_dir")
	if err := os.Symlink(outside, escapeLink); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(repo, "dangling.spec.gno")
	if err := os.Symlink(filepath.Join(outside, "arbitrary.txt"), dangling); err != nil {
		t.Fatal(err)
	}
	if err := validateInitSpecOut(repo, filepath.Join("escape_dir", "out.spec.gno")); err == nil {
		t.Errorf("F-08: validateInitSpecOut allowed write through symlinked dir outside repo")
	}
	if err := validateInitSpecOut(repo, filepath.Join("escape_dir", "newsub", "out.spec.gno")); err == nil {
		t.Errorf("F-08: validateInitSpecOut allowed nested write through symlinked dir outside repo")
	}
	if err := validateInitSpecOut(repo, "dangling.spec.gno"); err == nil {
		t.Errorf("F-08: validateInitSpecOut allowed write through dangling symlink")
	}
	if err := validateInitSpecOut(repo, filepath.Join("sub", "fresh.spec.gno")); err != nil {
		t.Errorf("F-08: validateInitSpecOut rejected valid nested new file inside repo: %v", err)
	}

	// F-09: extra_args rejects disabling security flags, -gate, -z3, and path traversal in -spec/-speclib.
	for _, bad := range [][]string{
		{"-strict-ai=false"},
		{"-vacuity=false"},
		{"-verify=0"},
		{"-audit=false"},
		{"-check-overflow=false"},
		{"-gate"},
		{"-z3", "/tmp/custom_z3"},
		{"-spec", "../outside.spec.gno"},
		{"-speclib", "/etc"},
		{"-spec", "escape_dir/x.spec.gno"},
	} {
		if err := validateVerifyExtraArgsInRepo(repo, bad); err == nil {
			t.Errorf("F-09: validateVerifyExtraArgsInRepo allowed %v", bad)
		}
	}
	if err := validateVerifyExtraArgsInRepo(repo, []string{"-strict-ai=true", "-vacuity=true", "-spec", "ok.spec.gno"}); err != nil {
		t.Errorf("F-09: validateVerifyExtraArgsInRepo rejected safe args: %v", err)
	}
}

func TestBlindR10_Part6_MCPSecurityHardening(t *testing.T) {
	repo := t.TempDir()
	outside := t.TempDir()

	// M-01: z3_dir rejects arbitrary host directories (prevents untrusted z3 binary execution).
	t.Setenv("Z3", "")
	t.Setenv("GNOPROVE_Z3", "")
	fakeZ3 := filepath.Join(outside, "fakez3")
	if err := os.MkdirAll(fakeZ3, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateZ3Dir(fakeZ3); err == nil {
		t.Errorf("M-01: validateZ3Dir accepted untrusted host directory %q", fakeZ3)
	}
	inFile := filepath.Join(repo, "ok.gno")
	if err := os.WriteFile(inFile, []byte("package ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":"ok.gno","z3_dir":`+jsonString(fakeZ3)+`}`), repo)
	if !res.IsError || !strings.Contains(res.Content[0].Text, "disallowed z3_dir") {
		t.Errorf("M-01: gnoprove_verify did not reject untrusted z3_dir: %+v", res)
	}
	t.Setenv("Z3", fakeZ3)
	if err := validateZ3Dir(fakeZ3); err != nil {
		t.Errorf("M-01: validateZ3Dir rejected server-trusted Z3 env dir: %v", err)
	}

	// M-02: validateExtraEnv blocks execution-triggering env vars (strict allowlist under enforceAllow).
	badEnvKeys := []string{
		"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0",
		"GIT_SSH_COMMAND", "GIT_EXTERNAL_DIFF", "GOFLAGS", "GOENV",
		"CC", "CXX", "CGO_CFLAGS", "PYTHONSTARTUP", "NODE_OPTIONS",
		"RUBYOPT", "PERL5OPT", "JAVA_TOOL_OPTIONS", "EDITOR", "SHELL",
	}
	for _, k := range badEnvKeys {
		if err := validateExtraEnv(map[string]string{k: "evil"}, true); err == nil {
			t.Errorf("M-02: validateExtraEnv(enforceAllow=true) allowed %q", k)
		}
		if err := validateExtraEnv(map[string]string{k: "evil"}, false); err == nil {
			t.Errorf("M-02: validateExtraEnv(enforceAllow=false) allowed %q", k)
		}
	}
	if err := validateExtraEnv(map[string]string{"CUSTOM_UNKNOWN_VAR": "1"}, true); err == nil {
		t.Errorf("M-02: validateExtraEnv(enforceAllow=true) allowed non-allowlisted key")
	}
	if err := validateExtraEnv(map[string]string{"GNOROOT": "/tmp/gno", "NO_COLOR": "1"}, true); err != nil {
		t.Errorf("M-02: validateExtraEnv(enforceAllow=true) rejected safe allowlisted keys: %v", err)
	}

	// M-03: shell policy parser blocks subshell/negation/brace/keyword prefixes and nested shell var expansion.
	deny := append(loadDenyPatterns(), "curl")
	m03Bypasses := []string{
		`! rm -f -r /tmp/rmtarget`,
		`(dd bs=1 if=/dev/zero count=0)`,
		`{ rm -rf /tmp/rmtarget; }`,
		`! git -C /tmp/repo push -f origin main`,
		`if true; then rm -rf /tmp/rmtarget; fi`,
		`builtin eval "rm -rf /tmp/rmtarget"`,
		`a=cu; b=rl; bash -c "$a$b http://127.0.0.1:1"`,
		`a=cu; b=rl; sh -ec "$a$b http://127.0.0.1:1"`,
		`bash -c 'curl http://127.0.0.1:1'`,
		`sh -c '! rm -f -r /tmp/rmtarget'`,
		`a=rm; eval "$a -rf /tmp/rmtarget"`,
		`echo "curl http://127.0.0.1:1" | sh`,
		`echo "rm -rf /" | bash -s`,
	}
	for _, cmd := range m03Bypasses {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("M-03: checkCommandPolicyStrict failed to block %q", cmd)
		}
	}
	if err := checkCommandPolicyStrict(`bash -c 'echo ok'`, nil, false, deny); err != nil {
		t.Errorf("M-03: unexpectedly blocked benign bash -c 'echo ok': %v", err)
	}

	// M-04: confine top-level paths in gnoprove_verify/gnoprove_init_spec and block dangling dir symlinks.
	outsideFile := filepath.Join(outside, "secret.gno")
	if err := os.WriteFile(outsideFile, []byte("package secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := dispatchTool("gnoprove_init_spec", json.RawMessage(`{"input":`+jsonString(outsideFile)+`}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "escapes repository root") {
		t.Errorf("M-04: gnoprove_init_spec accepted outside input: %+v", res)
	}
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":`+jsonString(outsideFile)+`}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "escapes repository root") {
		t.Errorf("M-04: gnoprove_verify accepted outside input: %+v", res)
	}
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":"ok.gno","spec":`+jsonString(outsideFile)+`}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "escapes repository root") {
		t.Errorf("M-04: gnoprove_verify accepted outside top-level spec: %+v", res)
	}
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"config":`+jsonString(filepath.Join(outside, "gnoprove.toml"))+`}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "escapes repository root") {
		t.Errorf("M-04: gnoprove_verify accepted outside config: %+v", res)
	}
	t.Setenv("GNOROOT", "")
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":"ok.gno","gnoroot":`+jsonString(outside)+`}`), repo); !res.IsError || !strings.Contains(res.Content[0].Text, "disallowed gnoroot") {
		t.Errorf("M-04: gnoprove_verify accepted untrusted outside gnoroot: %+v", res)
	}

	// Dangling directory symlink `repo/link_dang -> outside/newdir` must NOT escape repoDir.
	dangLink := filepath.Join(repo, "link_dang")
	if err := os.Symlink(filepath.Join(outside, "newdir"), dangLink); err != nil {
		t.Fatal(err)
	}
	if err := validateInitSpecOut(repo, filepath.Join("link_dang", "a.spec.gno")); err == nil {
		t.Errorf("M-04: validateInitSpecOut accepted path through dangling directory symlink")
	}
	if err := checkConfinedPath(repo, filepath.Join("link_dang", "a.spec.gno")); err == nil {
		t.Errorf("M-04: checkConfinedPath accepted path through dangling directory symlink")
	}
	// Dangling directory symlink pointing INSIDE repo must still be allowed.
	insideDang := filepath.Join(repo, "link_in")
	if err := os.Symlink(filepath.Join(repo, "sub_future"), insideDang); err != nil {
		t.Fatal(err)
	}
	if err := validateInitSpecOut(repo, filepath.Join("link_in", "a.spec.gno")); err != nil {
		t.Errorf("M-04: validateInitSpecOut rejected dangling symlink staying inside repo: %v", err)
	}
}

func TestBlindR11_MCPSecurityHardening(t *testing.T) {
	// G-10: symlink + `..` traversal must resolve symlinks BEFORE collapsing `..`.
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	outsideDeep := filepath.Join(outside, "deep")
	subDir := filepath.Join(repo, "sub")
	for _, d := range []string{repo, outsideDeep, subDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join("..", "..", "outside", "deep"), filepath.Join(subDir, "link")); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(outside, "victim.spec.gno")
	secret := filepath.Join(outside, "secret.gno")
	sample := filepath.Join(repo, "sample.gno")
	if err := os.WriteFile(victim, []byte("DO NOT OVERWRITE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secret, []byte("package secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sample, []byte("package sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := validateInitSpecOut(repo, "sub/link/../victim.spec.gno"); err == nil {
		t.Error("G-10: validateInitSpecOut allowed symlink+`..` escape to outside/victim.spec.gno")
	}
	if err := checkConfinedPath(repo, "sub/link/../secret.gno"); err == nil {
		t.Error("G-10: checkConfinedPath allowed symlink+`..` escape to outside/secret.gno")
	}
	if res := dispatchTool("gnoprove_init_spec", json.RawMessage(`{"input":"sample.gno","out":"sub/link/../victim.spec.gno"}`), repo); !res.IsError {
		t.Errorf("G-10: gnoprove_init_spec allowed symlink+`..` out escape: %+v", res)
	}
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":"sub/link/../secret.gno","verify":false}`), repo); !res.IsError {
		t.Errorf("G-10: gnoprove_verify allowed symlink+`..` input escape: %+v", res)
	}
	if b, _ := os.ReadFile(victim); string(b) != "DO NOT OVERWRITE\n" {
		t.Errorf("G-10: outside victim file was modified: %q", string(b))
	}

	// G-11: all 4+ shell command policy bypass classes.
	deny := append(loadDenyPatterns(), "curl")
	g11Bypasses := []string{
		// Vector 1: glued, prefix, fd-prefixed, and stdin redirections
		`sudo</dev/null --version`,
		`</dev/null sudo --version`,
		`2>/dev/null sudo --version`,
		`rm>/dev/null -rf /`,
		`dd</dev/zero if=/dev/zero`,
		`echo hi | sh>/dev/stdout`,
		`echo hi | bash>/dev/stdout`,
		`bash <<< 'sudo id'`,
		`sh < /tmp/evil.sh`,
		// Vector 2: option flags between -c and script argument
		`bash -c -e 'sudo --version'`,
		`sh -c +e 'rm -rf /'`,
		`bash -c -o errexit 'curl http://127.0.0.1'`,
		`bash -c -- 'sudo id'`,
		`bash -c -e "$a$b"`,
		`bash --rcfile /tmp/evil.sh -c 'echo ok'`,
		// Vector 3: globbed executable paths & tilde expansion
		`/usr/bin/[s]udo --version`,
		`/bin/[r]m -rf /`,
		`/bin/b[a]sh -c 'echo hi'`,
		`/bin/su* id`,
		`~/evilbin/run`,
		// Vector 4 (in-command PATH/env hijacking)
		`PATH=/tmp/evilbin ls`,
		`env PATH=/tmp/evilbin ls`,
		`export PATH=/tmp/evilbin; ls`,
		`declare PATH=/tmp/evilbin; ls`,
	}
	for _, cmd := range g11Bypasses {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("G-11: checkCommandPolicyStrict failed to block %q", cmd)
		}
	}
	// Vector 4: PATH and FPATH blocked in validateExtraEnv even when enforceAllow == false.
	for _, k := range []string{"PATH", "FPATH"} {
		if err := validateExtraEnv(map[string]string{k: "/tmp/evilbin:/usr/bin:/bin"}, false); err == nil {
			t.Errorf("G-11: validateExtraEnv(enforceAllow=false) allowed %q override", k)
		}
	}
	// Benign commands with redirections / POSIX `[` test must still pass.
	for _, okCmd := range []string{
		`echo hello > /dev/null`,
		`go test ./... 2>&1`,
		`[ -f sample.gno ] && echo ok`,
		`bash -c -e 'echo ok'`,
	} {
		if err := checkCommandPolicyStrict(okCmd, nil, false, deny); err != nil {
			t.Errorf("G-11: unexpectedly blocked benign command %q: %v", okCmd, err)
		}
	}

	// G-14: gnoprove.toml confinement escape, env expansion, and repro_run = true.
	badConfigs := map[string]string{
		"abs_escape.toml": "[[target]]\nname = \"esc\"\npath = " + jsonString(secret) + "\nverify = false\n",
		"rel_escape.toml": "[[target]]\nname = \"esc\"\npath = \"../outside/secret.gno\"\nverify = false\n",
		"sym_escape.toml": "[[target]]\nname = \"esc\"\npath = \"sub/link/../secret.gno\"\nverify = false\n",
		"env_expand.toml": "[[target]]\nname = \"esc\"\npath = \"$HOME/secret.gno\"\nverify = false\n",
		"spec_esc.toml":   "[[target]]\nname = \"esc\"\npath = \"sample.gno\"\nspec = [\"../outside/victim.spec.gno\"]\n",
		"repro_run.toml":  "[[target]]\nname = \"rr\"\npath = \"sample.gno\"\nrepro_run = true\n",
		"def_rr.toml":     "[defaults]\nrepro_run = true\n[[target]]\nname = \"rr\"\npath = \"sample.gno\"\n",
	}
	for name, body := range badConfigs {
		cfgPath := filepath.Join(repo, name)
		if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := validateConfigFileInRepo(repo, cfgPath); err == nil {
			t.Errorf("G-14: validateConfigFileInRepo accepted unsafe config %s", name)
		}
		if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"config":`+jsonString(name)+`}`), repo); !res.IsError {
			t.Errorf("G-14: gnoprove_verify accepted unsafe config %s: %+v", name, res)
		}
	}
	goodCfg := filepath.Join(repo, "good.toml")
	if err := os.WriteFile(goodCfg, []byte("[[target]]\nname = \"ok\"\npath = \"sample.gno\"\nverify = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateConfigFileInRepo(repo, goodCfg); err != nil {
		t.Errorf("G-14: validateConfigFileInRepo rejected benign config: %v", err)
	}

	// G-17b: empty / whitespace-padded / flag-shaped tokens in extra_args rejected.
	for _, bad := range [][]string{
		{""},
		{"  "},
		{" -strict-ai"},
		{"-strict-ai "},
		{"-timeout", "-func=OnlyTrivial"},
		{"-spec", "sub/link/../victim.spec.gno"},
	} {
		if _, err := sanitizeVerifyExtraArgsInRepo(repo, bad); err == nil {
			t.Errorf("G-17b: sanitizeVerifyExtraArgsInRepo allowed %q", bad)
		}
	}
}

func TestBlindR12_MCPSecurityHardening(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "demo.gno"), []byte("package demo\nfunc F() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "ok.spec.gno"), []byte("package demo\nfunc F() int\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideSecret := filepath.Join(outside, "secret.spec.gno")
	if err := os.WriteFile(outsideSecret, []byte("SECRET_MARKER\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// MCP-1: comma-separated spec list in gnoprove.toml must validate every part.
	commaCfg := filepath.Join(repo, "comma.toml")
	cfgBody := "[[target]]\nname = \"t1\"\npath = \"demo.gno\"\nverify = false\nspec = " + jsonString("ok.spec.gno,"+outsideSecret) + "\n"
	if err := os.WriteFile(commaCfg, []byte(cfgBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateConfigFileInRepo(repo, commaCfg); err == nil {
		t.Errorf("MCP-1: validateConfigFileInRepo accepted comma-separated outside spec path")
	}
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"config":"comma.toml"}`), repo); !res.IsError {
		t.Errorf("MCP-1: gnoprove_verify accepted comma-separated outside spec path: %+v", res)
	}

	deny := []string{"forbidden_demo"}
	allow := []string{"pwd"}

	// MCP-2: inParamBrace desync (`${x:-{}`) must not bypass deny rules or inline env sanitization.
	for _, cmd := range []string{
		`echo ${x:-{}; for\bidden_demo`,
		`echo ${x:-{}; export PATH=/tmp/evil`,
		`echo "${x:-{}" ; for\bidden_demo`,
		`echo ${x:-unclosed`,
		`echo ${x:-\}}; for\bidden_demo`,
	} {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("MCP-2: checkCommandPolicyStrict allowed param-brace bypass %q", cmd)
		}
	}

	// MCP-3: exec -a, combined bash -co/-eo/+eo, source/., and env -iu/-iC bypasses.
	for _, cmd := range []string{
		`exec -a benign bash -c 'for\bidden_demo'`,
		`exec -ca benign bash -c 'for\bidden_demo'`,
		`bash -co posix 'for\bidden_demo'`,
		`bash -eo posix -c 'for\bidden_demo'`,
		`bash +eo posix -c 'for\bidden_demo'`,
		`source /tmp/evil.sh`,
		`. /tmp/evil.sh`,
		`env -iu DUMMY /bin/bash -c 'for\bidden_demo'`,
		`env -iC /tmp /bin/bash -c 'for\bidden_demo'`,
	} {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("MCP-3: checkCommandPolicyStrict allowed wrapper/shell bypass %q", cmd)
		}
	}

	// MCP-4a: cwd must be confined to repoDir under enforceAllow=1 for run_host_cmd and start_job.
	t.Setenv("GNOPROVE_MCP_ENFORCE_ALLOW", "1")
	t.Setenv("HOME", base)
	if err := os.MkdirAll(filepath.Join(base, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, ".claude", "settings.json"),
		[]byte(`{"permissions":{"allow":["Bash(pwd:*)"],"deny":["Bash(forbidden_demo:*)"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = allow
	if res := dispatchTool("run_host_cmd", json.RawMessage(`{"command":"pwd","cwd":`+jsonString(outside)+`}`), repo); !res.IsError {
		t.Errorf("MCP-4a: run_host_cmd accepted outside cwd under ENFORCE_ALLOW=1: %+v", res)
	}
	if res := dispatchTool("start_job", json.RawMessage(`{"command":"pwd","cwd":`+jsonString(outside)+`}`), repo); !res.IsError {
		t.Errorf("MCP-4a: start_job accepted outside cwd under ENFORCE_ALLOW=1: %+v", res)
	}

	// MCP-4b: default-mode validateExtraEnv must block Z3, GNOPROVE_Z3, DOCKER_*, GOROOT (while keeping GNOROOT allowed).
	for _, k := range []string{"Z3", "GNOPROVE_Z3", "DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "GOROOT"} {
		if err := validateExtraEnv(map[string]string{k: "/tmp/evil"}, false); err == nil {
			t.Errorf("MCP-4b: validateExtraEnv allowed dangerous env %q in default mode", k)
		}
	}
	if err := validateExtraEnv(map[string]string{"GNOROOT": "/tmp/gno"}, false); err != nil {
		t.Errorf("MCP-4b: validateExtraEnv broke benign GNOROOT: %v", err)
	}

	// MCP-5: direct repro_run=true in gnoprove_verify must be rejected consistently with toml config.
	if res := dispatchTool("gnoprove_verify", json.RawMessage(`{"input":"demo.gno","verify":false,"repro_run":true}`), repo); !res.IsError {
		t.Errorf("MCP-5: gnoprove_verify accepted direct repro_run=true: %+v", res)
	}
}

func TestBlindR13_MCPSecurityHardening(t *testing.T) {
	deny := append(loadDenyPatterns(), "sudo")

	// CRITICAL-6 vectors 1..6: brace expansion, BSD env -P / xargs -R/-S & unknown wrapper flags,
	// POSIX bare `-` option terminator in bash -c, prior-segment stdin redir / bare bash,
	// printf -v / read / mapfile / alias / enable -f / export PATH.
	bypasses := []string{
		`s{u..u}do --version`,
		`{su,do} --version`,
		`env -P /bin bash -c 'sudo --version'`,
		`env - sudo --version`,
		`env --unknown-opt /bin/bash -c 'sudo --version'`,
		`echo /tmp/nonexistent | xargs -I {} -R 1 rm -rf {}`,
		`echo /tmp/nonexistent | xargs -S 100 rm -rf`,
		`echo /tmp/nonexistent | xargs --unknown-opt rm -rf`,
		`bash -c - 'sudo --version'`,
		`bash -c - 'a=su; b=do; $a$b --version'`,
		`bash --unknown-opt -c 'sudo --version'`,
		`exec 0<<< 'sudo --version'; /bin/bash`,
		`/bin/bash`,
		`printf -v PATH '/tmp/custom:%s' "$PATH"; export PATH`,
		`printf -vPATH '/tmp/custom'`,
		`read PATH <<< /tmp/evil`,
		`read -a PATH <<< /tmp/evil`,
		`mapfile PATH <<< /tmp/evil`,
		`export PATH`,
		`alias ls=sudo`,
		`enable -f /tmp/evil.so mybuiltin`,
		`echo $[1+2]`,
	}
	for _, cmd := range bypasses {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("R13 CRITICAL-6: checkCommandPolicyStrict failed to block %q", cmd)
		}
	}

	// LOW-2: under ENFORCE_ALLOW=1, reject $[...], $?, $$, $!, $#, $-.
	allow := []string{"echo"}
	for _, cmd := range []string{
		`echo $[1+2]`,
		`echo $?`,
		`echo $$`,
		`echo $!`,
		`echo $#`,
		`echo $-`,
	} {
		if err := checkCommandPolicyStrict(cmd, allow, true, deny); err == nil {
			t.Errorf("R13 LOW-2: enforce-allow failed to block %q", cmd)
		}
	}
	// Single-quoted literal `$` under ENFORCE_ALLOW=1 remains permitted.
	if err := checkCommandPolicyStrict(`echo '$100'`, allow, true, deny); err != nil {
		t.Errorf("R13 LOW-2: unexpectedly blocked single-quoted literal $: %v", err)
	}
	// Benign standalone `{}` with non-destructive xargs remains permitted.
	if err := checkCommandPolicyStrict(`echo hi | xargs -I {} echo {}`, nil, false, deny); err != nil {
		t.Errorf("R13: unexpectedly blocked benign xargs -I {} echo {}: %v", err)
	}

	// Dangerous env overrides in default mode (enforceAllow=false).
	for _, k := range []string{
		"GNOPROVE_HOST_Z3", "GNOPROVE_SILICON_JAR", "GNOPROVE_CACHE",
		"GNOPROVE_Z3", "GNOPROVE_MCP_ENFORCE_ALLOW", "GNOBIN",
		"CLASSPATH", "JAVA_HOME", "JAVA_OPTS", "JDK_HOME",
	} {
		if err := validateExtraEnv(map[string]string{k: "/tmp/evil"}, false); err == nil {
			t.Errorf("R13 CRITICAL-6: validateExtraEnv allowed dangerous env %q", k)
		}
	}
	// Benign GNOPROVE_* settings and GNOROOT remain permitted.
	for _, k := range []string{"GNOROOT", "GNOPROVE_LOCAL", "GNOPROVE_TIMEOUT", "GNOPROVE_EXPERIMENTAL"} {
		if err := validateExtraEnv(map[string]string{k: "1"}, false); err != nil {
			t.Errorf("R13: validateExtraEnv rejected benign env %q: %v", k, err)
		}
	}
}

func TestBlindR14_MCPSecurityHardening(t *testing.T) {
	deny := []string{"dd if=*"}
	allow := []string{"git", "bash", "echo", "env"}

	// CRIT-08: eval --, script file execution, find -exec, awk system/pipe, arg var expansion, xargs shell.
	defaultBlocked := []string{
		`eval -- dd count=0 if=/dev/null`,
		`eval -- bash -c 'echo hi'`,
		`eval -- export PATH=/tmp:/bin`,
		`for PATH in /tmp:/bin; do echo hi; done`,
		`select PATH in /tmp:/bin; do echo hi; done`,
		`getopts "a" PATH`,
		`env -u PATH /bin/echo hi`,
		`env -iu PATH /bin/echo hi`,
		`env --unset=PATH /bin/echo hi`,
		`A='if=/dev/null'; dd $A count=0`,
		`bash /tmp/evil.sh`,
		`sh -e /tmp/evil.sh`,
		`find /dev/null -maxdepth 0 -exec sh -c 'echo hi' \;`,
		`find . -execdir echo {} +`,
		`awk 'BEGIN{system("id")}'`,
		`gawk 'BEGIN{"id" | getline x}'`,
		`awk -f /tmp/evil.awk`,
		`tar --to-command=sh -xf a.tar`,
		`echo hi | xargs -I {} sh -c '{}'`,
		`git -c alias.pwn='!id' pwn`,
		`git --config-env=alias.pwn=X pwn`,
		`git --exec-path=/tmp status`,
		`git clone --upload-pack=id repo`,
		`git ls-remote 'ext::sh -c id'`,
		`git config alias.pwn '!id'`,
		`git config core.fsmonitor /tmp/evil`,
	}
	for _, cmd := range defaultBlocked {
		if err := checkCommandPolicyStrict(cmd, nil, false, deny); err == nil {
			t.Errorf("R14 CRIT-08/09/10: default mode allowed bypass %q", cmd)
		}
	}

	// Enforce-allow mode must also block bash script files and git -c alias.
	for _, cmd := range []string{
		`bash /tmp/evil.sh`,
		`git -c alias.pwn='!id' pwn`,
	} {
		if err := checkCommandPolicyStrict(cmd, allow, true, deny); err == nil {
			t.Errorf("R14 CRIT-08/10: enforceAllow allowed bypass %q", cmd)
		}
	}

	// CRIT-09: dangerous toolchain/interpreter env vars blocked in default mode.
	for _, k := range []string{
		"GOPROXY", "GOCACHE", "GOMODCACHE", "PKG_CONFIG", "PKG_CONFIG_PATH",
		"AWKLIBPATH", "OPENSSL_CONF", "CC_FOR_TARGET", "CXX_FOR_TARGET", "MAKE", "MAKEFLAGS",
	} {
		if err := validateExtraEnv(map[string]string{k: "/tmp/evil"}, false); err == nil {
			t.Errorf("R14 CRIT-09: validateExtraEnv allowed dangerous env %q", k)
		}
	}

	// CRIT-09: GNOROOT under ENFORCE_ALLOW=1 must be confined via resolveGnoRoot.
	repo := t.TempDir()
	t.Setenv("GNOPROVE_MCP_ENFORCE_ALLOW", "1")
	t.Setenv("GNOROOT", repo)
	home := t.TempDir()
	t.Setenv("HOME", home)
	_ = os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".claude", "settings.json"),
		[]byte(`{"permissions":{"allow":["Bash(echo:*)"],"deny":[]}}`), 0o644)
	res := dispatchTool("run_host_cmd", json.RawMessage(`{"command":"echo ok","env":{"GNOROOT":"/etc"}}`), repo)
	if !res.IsError {
		t.Errorf("R14 CRIT-09: run_host_cmd allowed unconfined GNOROOT=/etc under ENFORCE_ALLOW=1: %+v", res)
	}
	resJob := dispatchTool("start_job", json.RawMessage(`{"command":"echo ok","env":{"GNOROOT":"/etc"}}`), repo)
	if !resJob.IsError {
		t.Errorf("R14 CRIT-09: start_job allowed unconfined GNOROOT=/etc under ENFORCE_ALLOW=1: %+v", resJob)
	}

	// HIGH-02: MCP gnoprove_verify must reject -safety, -func, -partial when strict_ai or -strict-ai/-audit is active.
	for _, tc := range []struct {
		strict bool
		extra  []string
	}{
		{true, []string{"-safety"}},
		{true, []string{"-func", "Good"}},
		{true, []string{"-partial"}},
		{false, []string{"-strict-ai", "-safety"}},
		{false, []string{"-audit", "-func", "Good"}},
		{false, []string{"-audit", "-safety"}},
	} {
		san, err := sanitizeVerifyExtraArgsInRepo("", tc.extra)
		if err == nil {
			err = checkStrictAIExtraArgsConflict(tc.strict, san)
		}
		if err == nil {
			t.Errorf("R14 HIGH-02: allowed strict=%v extra=%v", tc.strict, tc.extra)
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
