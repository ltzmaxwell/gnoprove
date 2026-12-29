package unsafe

func OriginCaller(p *int) address {
	*p = 5
	return ""
}
