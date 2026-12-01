// Verbatim from gno.land/r/sys/txfees/render.gno, but for the `// @` lines.
// Render reads this realm's own balance from the bank and writes nothing.
package txfees

import (
	"chain/banker"
	"strings"
)

// Render returns the fee bucket's markdown page: its address and the balance
// the bank holds for the calling realm. The rendered text is never empty, and
// the balance is the only chain state it reads.
// @ ensures len(result) > 0
func Render(cur realm, _ string) string {
	banker_ := banker.NewReadonlyBanker()
	realmAddr := cur.Address()
	balance := banker_.GetCoins(realmAddr).String()

	if strings.TrimSpace(balance) == "" {
		balance = "\\<empty\\>"
	}

	var output string
	output += "# Transaction Fees\n"
	output += "Balance: " + balance + "\n\n"

	output += "Bucket address: " + realmAddr.String() + "\n"
	return output
}
