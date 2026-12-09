// Opt-in contracts for gno.land/p/nt/fqname/v0 identifier construction,
// parsing, and markdown link rendering (used by r/nt/grc20reg/v0).
// Every clause is restated in oracle/fqname and run on the real GnoVM.

assume pure func fqname.Construct(pkgpath string, name string) string
  ensures name == "" ==> result == pkgpath
  ensures name != "" ==> result == pkgpath + "." + name

assume func fqname.Parse(s string) (string, string)
  ensures len(result0) >= 0 && len(result1) >= 0

assume pure func fqname.RenderLink(pkgPath string, slug string) string
  ensures len(result) >= 0
