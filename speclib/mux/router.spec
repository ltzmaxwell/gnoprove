// Opt-in contracts for gno.land/p/nt/mux/v0 router, request, and response
// writer used by rendering realms (r/gnoland/coins).
// Every clause is restated in oracle/mux and run on the real GnoVM.

predicate QuerySlice(s []string) { accAll(s, 1/2) }

pure func muxQueryKey(r *mux.Request, s []string) string

contract MuxHandler(res *mux.ResponseWriter, req *mux.Request)
  requires res != nil && req != nil && reads(req.Query, 1/2)
  requires forall qk string :: {has(req.Query, qk)} has(req.Query, qk) ==> req.Query[qk] != nil && muxQueryKey(req, req.Query[qk]) == qk && acc(QuerySlice(req.Query[qk]))
  ensures  true

assume func mux.NewRouter() *mux.Router
  ensures result != nil && acc(result.NotFoundHandler)

assume func (r *mux.Router) HandleFunc(pattern string, fn mux.HandlerFunc)
  requires fn is MuxHandler
  ensures  true

assume func (r *mux.Router) Render(reqPath string) string
  ensures len(result) >= 0

assume func (rw *mux.ResponseWriter) Write(data string)
  ensures true

assume func (rw *mux.ResponseWriter) Output() string
  ensures len(result) >= 0

assume func (r *mux.Request) GetVar(key string) string
  ensures len(result) >= 0
