package innerowner

// @ ensures inn != nil && acc(inn.N) && inn.N == 0
func init()

// @ ensures result == inn
func GetInner() *p_closurecap.Inner
