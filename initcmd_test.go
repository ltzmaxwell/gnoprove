package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunInitScaffoldsAndPreservesExisting(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	if err := runInit(dir, &buf); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	wf := filepath.Join(dir, ".github", "workflows", "gnoprove-audit.yml")
	sk := filepath.Join(dir, ".gnoprove", "SKILL.md")
	b1, err := os.ReadFile(wf)
	if err != nil || !strings.Contains(string(b1), "gnoprove -audit -sarif") {
		t.Fatalf("unexpected workflow: %v\n%s", err, string(b1))
	}
	b2, err := os.ReadFile(sk)
	if err != nil || !strings.Contains(string(b2), "gnoprove-realm") {
		t.Fatalf("unexpected skill: %v\n%s", err, string(b2))
	}
	cfgPath := filepath.Join(dir, "gnoprove.toml")
	if _, err := loadProjectConfig(cfgPath); err != nil {
		t.Fatalf("scaffolded gnoprove.toml failed to parse: %v", err)
	}
	// Second call must skip without overwriting.
	var buf2 bytes.Buffer
	if err := runInit(dir, &buf2); err != nil {
		t.Fatalf("second runInit: %v", err)
	}
	if !strings.Contains(buf2.String(), "skipped") {
		t.Errorf("expected skipped notice on second run, got:\n%s", buf2.String())
	}
}
