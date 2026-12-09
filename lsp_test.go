package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func lspFrame(body string) string {
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
}

func TestLSPFullLifecycleDiagnosticsHoverAndCodeLens(t *testing.T) {
	sample := `package demo

// @ rule nonneg: count >= 0
var count int

// @ requires v != nil
func Unsafe(v any) int {
	return v.(int)
}
`
	uri := "file:///tmp/demo.gno"

	didOpenParams, _ := json.Marshal(map[string]any{
		"textDocument": map[string]any{"uri": uri, "text": sample},
	})
	hoverParams, _ := json.Marshal(map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 2, "character": 7}, // on "rule"
	})
	lensParams, _ := json.Marshal(map[string]any{
		"textDocument": map[string]any{"uri": uri},
	})

	var in bytes.Buffer
	in.WriteString(lspFrame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	in.WriteString(lspFrame(`{"jsonrpc":"2.0","method":"initialized","params":{}}`))
	in.WriteString(lspFrame(fmt.Sprintf(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":%s}`, didOpenParams)))
	in.WriteString(lspFrame(fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"textDocument/hover","params":%s}`, hoverParams)))
	in.WriteString(lspFrame(fmt.Sprintf(`{"jsonrpc":"2.0","id":3,"method":"textDocument/codeLens","params":%s}`, lensParams)))
	in.WriteString(lspFrame(`{"jsonrpc":"2.0","id":4,"method":"shutdown","params":null}`))
	in.WriteString(lspFrame(`{"jsonrpc":"2.0","method":"exit","params":null}`))

	var out bytes.Buffer
	rc := newLSPServer(&in, &out).run()
	if rc != 0 {
		t.Fatalf("LSP exit code = %d, want 0", rc)
	}

	// Read every framed JSON-RPC message emitted by the server.
	r := bufio.NewReader(&out)
	var msgs []lspMessage
	for {
		raw, err := readLSPMessage(r)
		if err != nil {
			break
		}
		var m lspMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("invalid LSP JSON: %v", err)
		}
		msgs = append(msgs, m)
	}
	if len(msgs) < 5 {
		t.Fatalf("expected >=5 LSP messages (init, publishDiagnostics, hover, codeLens, shutdown), got %d", len(msgs))
	}

	// Verify initialize capabilities, publishDiagnostics finding, hover doc, and CodeLens.
	var sawInit, sawDiag, sawHover, sawLens bool
	for _, m := range msgs {
		b, _ := json.Marshal(m)
		s := string(b)
		if string(m.ID) == "1" && strings.Contains(s, "gnoprove-lsp") && strings.Contains(s, "codeLensProvider") {
			sawInit = true
		}
		if m.Method == "textDocument/publishDiagnostics" && strings.Contains(s, "unchecked_type_assert") {
			sawDiag = true
		}
		if string(m.ID) == "2" && strings.Contains(s, "Parametric entry rule") {
			sawHover = true
		}
		if string(m.ID) == "3" && strings.Contains(s, "gnoprove verify Unsafe") && strings.Contains(s, "gnoprove.verifyFunc") {
			sawLens = true
		}
	}
	if !sawInit || !sawDiag || !sawHover || !sawLens {
		t.Fatalf("missing expected LSP responses: init=%v diag=%v hover=%v lens=%v\nraw:\n%s",
			sawInit, sawDiag, sawHover, sawLens, out.String())
	}
}
