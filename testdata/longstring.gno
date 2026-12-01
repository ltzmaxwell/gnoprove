package longstring

// A page realm's markdown: over 256 bytes, so only its length is stated.
const page = "Gno is a deterministic smart contract language. Gno is a deterministic smart contract language. Gno is a deterministic smart contract language. Gno is a deterministic smart contract language. Gno is a deterministic smart contract language. Gno is a deterministic smart contract language. Gno is a deterministic smart contract language. "

// @ ensures len(res0) == 336
func Render() string { return page }

// @ ensures len(res0) == 337
func RenderLine() string { return page + "\n" }

// @ ensures res0 == "ab"
func Short() string { return "ab" }

// @ ensures len(res0) == 2 && res0[0] == 'a'
func ShortByte() string { return "ab" }

// A contract that names a long constant compares helper with helper; a
// 300-byte inline sequence on the contract side is what timed out.
const named = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN"

// @ ensures res0 == named
func Named() string { return named }

// @ ensures res0 == named
func NamedVar() string {
	s := named
	return s
}
