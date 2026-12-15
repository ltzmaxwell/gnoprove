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
