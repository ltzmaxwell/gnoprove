package main

import (
	"bytes"
	"encoding/json"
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
