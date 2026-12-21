package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// JSON-RPC 2.0 / LSP minimal protocol types (zero external dependencies).
type lspMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *lspError       `json:"error,omitempty"`
}

type lspError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type lspPosition struct {
	Line      int `json:"line"`      // 0-based
	Character int `json:"character"` // 0-based
}

type lspRange struct {
	Start lspPosition `json:"start"`
	End   lspPosition `json:"end"`
}

type lspDiagnostic struct {
	Range    lspRange `json:"range"`
	Severity int      `json:"severity"` // 1=Error, 2=Warning, 3=Info, 4=Hint
	Code     string   `json:"code,omitempty"`
	Source   string   `json:"source"`
	Message  string   `json:"message"`
}

type lspCodeLens struct {
	Range   lspRange    `json:"range"`
	Command *lspCommand `json:"command,omitempty"`
}

type lspCommand struct {
	Title     string `json:"title"`
	Command   string `json:"command"`
	Arguments []any  `json:"arguments,omitempty"`
}

// lspServer serves JSON-RPC 2.0 LSP requests over r/w (stdin/stdout in CLI).
type lspServer struct {
	in       *bufio.Reader
	out      io.Writer
	docs     map[string]string // URI -> latest document text
	shutdown bool
}

func newLSPServer(r io.Reader, w io.Writer) *lspServer {
	return &lspServer{
		in:   bufio.NewReader(r),
		out:  w,
		docs: map[string]string{},
	}
}

func (s *lspServer) run() int {
	for {
		raw, err := readLSPMessage(s.in)
		if err != nil {
			if err == io.EOF {
				return 0
			}
			return 1
		}
		var msg lspMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		if stop := s.handle(msg); stop {
			if s.shutdown {
				return 0
			}
			return 1
		}
	}
}

const maxLSPMessageBytes = 16 << 20 // 16 MiB cap prevents OOM/makeslice panic on malformed Content-Length

func readLSPMessage(r *bufio.Reader) ([]byte, error) {
	contentLen := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < 0 {
				return nil, fmt.Errorf("invalid Content-Length header")
			}
			contentLen = n
		}
	}
	if contentLen < 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}
	if contentLen > maxLSPMessageBytes {
		return nil, fmt.Errorf("Content-Length %d exceeds limit %d", contentLen, maxLSPMessageBytes)
	}
	buf := make([]byte, contentLen)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func writeLSPMessage(w io.Writer, msg lspMessage) error {
	msg.JSONRPC = "2.0"
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return err
}

func (s *lspServer) reply(id json.RawMessage, result any) {
	_ = writeLSPMessage(s.out, lspMessage{ID: id, Result: result})
}

func (s *lspServer) notify(method string, params any) {
	raw, err := json.Marshal(params)
	if err != nil {
		return
	}
	_ = writeLSPMessage(s.out, lspMessage{Method: method, Params: raw})
}

func (s *lspServer) handle(msg lspMessage) bool {
	switch msg.Method {
	case "initialize":
		s.reply(msg.ID, map[string]any{
			"capabilities": map[string]any{
				"textDocumentSync": 1, // Full sync
				"hoverProvider":    true,
				"codeLensProvider": map[string]any{"resolveProvider": false},
			},
			"serverInfo": map[string]any{
				"name":    "gnoprove-lsp",
				"version": proverVersion(),
			},
		})
	case "initialized":
		// no-op
	case "shutdown":
		s.shutdown = true
		s.reply(msg.ID, nil)
	case "exit":
		return true
	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			s.docs[p.TextDocument.URI] = p.TextDocument.Text
			s.publishDiagnostics(p.TextDocument.URI, p.TextDocument.Text)
		}
	case "textDocument/didChange":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if json.Unmarshal(msg.Params, &p) == nil && len(p.ContentChanges) > 0 {
			text := p.ContentChanges[len(p.ContentChanges)-1].Text
			s.docs[p.TextDocument.URI] = text
			s.publishDiagnostics(p.TextDocument.URI, text)
		}
	case "textDocument/didSave":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Text *string `json:"text"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			text := s.docs[p.TextDocument.URI]
			if p.Text != nil {
				text = *p.Text
				s.docs[p.TextDocument.URI] = text
			}
			s.publishDiagnostics(p.TextDocument.URI, text)
		}
	case "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			delete(s.docs, p.TextDocument.URI)
			s.notify("textDocument/publishDiagnostics", map[string]any{
				"uri":         p.TextDocument.URI,
				"diagnostics": []lspDiagnostic{},
			})
		}
	case "textDocument/hover":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Position lspPosition `json:"position"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			s.reply(msg.ID, lspHoverFor(s.docs[p.TextDocument.URI], p.Position))
		} else {
			s.reply(msg.ID, nil)
		}
	case "textDocument/codeLens":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			s.reply(msg.ID, lspCodeLensesFor(p.TextDocument.URI, s.docs[p.TextDocument.URI]))
		} else {
			s.reply(msg.ID, []lspCodeLens{})
		}
	default:
		if len(msg.ID) > 0 {
			s.reply(msg.ID, nil)
		}
	}
	return false
}

func uriToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	return u.Path
}

var lspLineErrRe = regexp.MustCompile(`^(\d+):\s*(.+)$`)

// lspDiagnosticsFor analyzes a single .gno buffer using both the zero-spec
// security scanner (-scan) and fast front-end translation + selfCheck (<200ms).
func lspDiagnosticsFor(uri, text string) []lspDiagnostic {
	diags := []lspDiagnostic{}
	path := uriToPath(uri)
	if !strings.HasSuffix(path, ".gno") || strings.HasSuffix(path, ".spec.gno") {
		return diags
	}

	tmpDir, err := os.MkdirTemp("", "gnoprove-lsp-*")
	if err != nil {
		return diags
	}
	defer os.RemoveAll(tmpDir)
	base := filepath.Base(path)
	if base == "" || base == "." {
		base = "buffer.gno"
	}
	tmpPath := filepath.Join(tmpDir, base)
	if err := os.WriteFile(tmpPath, []byte(text), 0o644); err != nil {
		return diags
	}

	// 1. Fast zero-spec advisory AST heuristics (never Error severity).
	if rep, err := scanTarget(tmpPath); err == nil {
		for _, f := range rep.Findings {
			sev := 3 // Information (LOW)
			if f.Severity == "MEDIUM" {
				sev = 2 // Warning
			}
			line0 := max(f.Line-1, 0)
			msg := f.Message
			if f.Hint != "" {
				msg += "\nHint: " + f.Hint
			}
			diags = append(diags, lspDiagnostic{
				Range:    lspRange{Start: lspPosition{Line: line0, Character: max(f.Column-1, 0)}, End: lspPosition{Line: line0, Character: max(f.Column-1, 0) + 1}},
				Severity: sev,
				Code:     f.RuleID,
				Source:   "gnoprove-scan (advisory)",
				Message:  msg,
			})
		}
	}

	// 2. Fast front-end translation + spec type/syntax check (no Docker).
	vpr, tr, err := translatePackage([]string{tmpPath}, false)
	if err != nil {
		diags = append(diags, lspDiagnostic{
			Range:    lspRange{Start: lspPosition{Line: 0, Character: 0}, End: lspPosition{Line: 0, Character: 1}},
			Severity: 1,
			Code:     "translate_error",
			Source:   "gnoprove",
			Message:  err.Error(),
		})
		return diags
	}
	for _, ref := range tr.refusals() {
		line0, msg := 0, ref
		if m := lspLineErrRe.FindStringSubmatch(ref); m != nil {
			if ln, err := strconv.Atoi(m[1]); err == nil && ln > 0 {
				line0 = ln - 1
			}
			msg = m[2]
		}
		diags = append(diags, lspDiagnostic{
			Range:    lspRange{Start: lspPosition{Line: line0, Character: 0}, End: lspPosition{Line: line0, Character: 80}},
			Severity: 2,
			Code:     "refusal",
			Source:   "gnoprove",
			Message:  msg,
		})
	}
	if len(tr.refusals()) == 0 {
		for _, fault := range selfCheckWithTranslator(vpr, tr) {
			diags = append(diags, lspDiagnostic{
				Range:    lspRange{Start: lspPosition{Line: 0, Character: 0}, End: lspPosition{Line: 0, Character: 1}},
				Severity: 1,
				Code:     "selfcheck",
				Source:   "gnoprove",
				Message:  "internal self-check: " + fault,
			})
		}
	}
	return diags
}

func (s *lspServer) publishDiagnostics(uri, text string) {
	s.notify("textDocument/publishDiagnostics", map[string]any{
		"uri":         uri,
		"diagnostics": lspDiagnosticsFor(uri, text),
	})
}

var lspKeywordDocs = map[string]string{
	"requires":  "**`// @ requires <expr>`** — Precondition the caller must satisfy on entry (permissions and value constraints).",
	"ensures":   "**`// @ ensures <expr>`** — Postcondition guaranteed on normal return. May use `result` and `old(...)`.",
	"invariant": "**`// @ invariant <expr>`** — Package-level realm invariant (margin column 0, owed by `init` and preserved by every exported entry) or loop invariant (indented above `for`).",
	"rule":      "**`// @ rule <name>: <expr>`** — Parametric entry rule automatically enforced as a postcondition on every exported entry point (Certora-style).",
	"owns":      "**`owns(x)`** — Full write permission (`acc(x, write)`) to a struct field, slice header, map, or predicate.",
	"reads":     "**`reads(x [, frac])`** — Shared read permission (`acc(x, 1/2)` or explicit fraction).",
	"ownsAll":   "**`ownsAll(s)`** — Full write permission to slice header `s` and all elements `s[0..cap)`.",
	"readsAll":  "**`readsAll(s [, frac])`** — Shared read permission to slice header `s` and all elements.",
	"nopanic":   "**`// @ nopanic [if <cond>]`** — Proves the function cannot panic (checks explicit panics, div/0, nil derefs, bounds, type assertions).",
	"decreases": "**`// @ decreases <measure>`** — Proves termination by naming a non-negative integer/sequence measure that strictly decreases on every recursive call or loop iteration.",
	"use":       "**`// @ use \"<module>\"`** — Imports a GnoVM-oracle-verified specification module from `speclib/` (run `gnoprove -speclist`).",
	"callerOf":  "**`callerOf(cur)`** — Pure helper from `std/realm` equal to `cur.Previous().Address()`.",
	"old":       "**`old(<expr>)`** — Evaluates `<expr>` in the method's entry state inside an `ensures` or `rule` clause.",
}

func lspHoverFor(text string, pos lspPosition) any {
	lines := strings.Split(text, "\n")
	if pos.Line < 0 || pos.Line >= len(lines) {
		return nil
	}
	line := lines[pos.Line]
	if !strings.Contains(line, "// @") && !strings.Contains(line, "//@") {
		return nil
	}
	word := wordAt(line, pos.Character)
	if doc, ok := lspKeywordDocs[word]; ok {
		return map[string]any{
			"contents": map[string]any{
				"kind":  "markdown",
				"value": doc,
			},
		}
	}
	return nil
}

func wordAt(line string, col int) string {
	if col < 0 || col >= len(line) {
		return ""
	}
	isIdent := func(c byte) bool {
		return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
	}
	if !isIdent(line[col]) {
		return ""
	}
	l, r := col, col
	for l > 0 && isIdent(line[l-1]) {
		l--
	}
	for r+1 < len(line) && isIdent(line[r+1]) {
		r++
	}
	return line[l : r+1]
}

// lspCodeLensesFor emits a clickable verification CodeLens above every function
// and method declaration in a .gno file.
func lspCodeLensesFor(uri, text string) []lspCodeLens {
	var lenses []lspCodeLens
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, uriToPath(uri), text, 0)
	if err != nil {
		return lenses
	}
	filePath := uriToPath(uri)
	for _, d := range af.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name == nil {
			continue
		}
		fnName := fd.Name.Name
		if fd.Recv != nil && len(fd.Recv.List) > 0 {
			if rn := recvTypeName(fd.Recv.List[0].Type); rn != "" {
				fnName = rn + "." + fnName
			}
		}
		line0 := max(fset.Position(fd.Pos()).Line-1, 0)
		lenses = append(lenses, lspCodeLens{
			Range: lspRange{
				Start: lspPosition{Line: line0, Character: 0},
				End:   lspPosition{Line: line0, Character: 0},
			},
			Command: &lspCommand{
				Title:     "▶ gnoprove verify " + fnName,
				Command:   "gnoprove.verifyFunc",
				Arguments: []any{filePath, fnName},
			},
		})
	}
	return lenses
}
