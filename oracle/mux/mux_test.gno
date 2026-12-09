package muxoracle

import (
	"testing"

	"gno.land/p/nt/mux/v0"
)

func TestMuxContracts(t *testing.T) {
	// assume func mux.NewRouter() *mux.Router
	//   ensures result != nil && acc(result.NotFoundHandler)
	if r := mux.NewRouter(); r == nil {
		t.Fatal("NewRouter nil")
	}

	r := mux.NewRouter()
	h := func(res *mux.ResponseWriter, req *mux.Request) {
		// assume func (r *mux.Request) GetVar(key string) string
		//   ensures len(result) >= 0
		if v := req.GetVar("addr"); len(v) < 0 {
			t.Fatal("GetVar negative len")
		}
		// assume func (rw *mux.ResponseWriter) Write(data string)
		//   ensures true
		if func() bool { res.Write("ok:" + req.GetVar("addr")); return false }() {
			t.Fatal("unreachable")
		}
		// assume func (rw *mux.ResponseWriter) Output() string
		//   ensures len(result) >= 0
		if out := res.Output(); len(out) < 0 {
			t.Fatal("Output negative len")
		}
	}
	// assume func (r *mux.Router) HandleFunc(pattern string, fn mux.HandlerFunc)
	//   requires fn is MuxHandler
	//   ensures  true
	if func() bool { r.HandleFunc("u/{addr}", h); return false }() {
		t.Fatal("unreachable")
	}

	// assume func (r *mux.Router) Render(reqPath string) string
	//   ensures len(result) >= 0
	if out := r.Render("u/alice"); out != "ok:alice" {
		t.Fatalf("Render = %q, want ok:alice", out)
	}
}
