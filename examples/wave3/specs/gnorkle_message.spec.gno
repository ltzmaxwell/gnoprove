package message

// @ use "std/slicesplit"

// @ ensures len(result) >= 0 && len(result2) >= 0
func ParseFunc(rawMsg string) (FuncType, string)

// @ ensures len(result) >= 0 && len(result2) >= 0
func ParseID(rawMsg string) (string, string)

// @ ensures len(result) >= 0 && len(result2) >= 0
func parseFirstToken(rawMsg string) (string, string)
