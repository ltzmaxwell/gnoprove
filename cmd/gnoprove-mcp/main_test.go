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
	if err := validateVerifyExtraArgs([]string{"-strict-ai", "-partial", "-backend", "silicon"}); err != nil {
		t.Errorf("validateVerifyExtraArgs rejected safe flags: %v", err)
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

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
