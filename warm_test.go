package main

import (
	"strings"
	"testing"
)

func TestWarmPayloadAndResponseParsing(t *testing.T) {
	payload := string(buildWarmPayload("/opt/z3/bin", []string{"--exhaleMode", "1"}, []byte("method foo() {}\n")))
	nl := strings.IndexByte(payload, '\n')
	if nl < 0 {
		t.Fatalf("missing newline in payload: %q", payload)
	}
	header := payload[:nl]
	wantHeader := "--logLevel\tERROR\t--z3Exe\t/z3new/z3\t--exhaleMode\t1"
	if header != wantHeader {
		t.Errorf("header = %q, want %q", header, wantHeader)
	}
	if payload[nl+1:] != "method foo() {}\n" {
		t.Errorf("body = %q", payload[nl+1:])
	}

	stdout := "Silicon finished verification successfully in 1.23s.\n"
	stderr := "warn line\n"
	raw := []byte("0\n" + "53\n" + stdout + stderr)
	r, err := parseWarmResponse(raw)
	if err != nil {
		t.Fatalf("parseWarmResponse: %v", err)
	}
	if r.code != 0 || r.stderr != stderr || r.text != stdout+stderr {
		t.Errorf("unexpected result: %+v", r)
	}
}

func TestRewriteWarmTempName(t *testing.T) {
	got := rewriteWarmTempName("Assertion might not hold. (warm_42.vpr@12.3--12.9) and /tmp/warm_42.vpr", "vault.vpr")
	want := "Assertion might not hold. (vault.vpr@12.3--12.9) and vault.vpr"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWarmContainerKeyDeterministic(t *testing.T) {
	n1, p1 := warmContainerKey("img@sha256:aaa", "/tmp/z3")
	n2, p2 := warmContainerKey("img@sha256:aaa", "/tmp/z3")
	n3, p3 := warmContainerKey("img@sha256:bbb", "/tmp/z3")
	if n1 != n2 || p1 != p2 {
		t.Errorf("non-deterministic key: (%s,%d) vs (%s,%d)", n1, p1, n2, p2)
	}
	if n1 == n3 && p1 == p3 {
		t.Errorf("expected distinct key for different image")
	}
	if !strings.HasPrefix(n1, "gnoprove-warm-") {
		t.Errorf("unexpected name prefix: %s", n1)
	}
}
