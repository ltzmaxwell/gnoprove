// Client contracts for gno.land/p/aib/jsonmd/v0 (Markdown & JSON escaping).

assume pure func jsonmd.Inert(doc string) string
  ensures len(result) >= 0

assume pure func jsonmd.Quote(s string) string
  ensures len(result) >= 2

assume pure func jsonmd.Cell(s string) string
  ensures len(result) >= 0

assume pure func jsonmd.Text(s string) string
  ensures len(result) >= 0
