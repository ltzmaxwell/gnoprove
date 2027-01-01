package num

func Quiet(v any) {
	defer func() { recover() }()
	v.(error).Error()
}
