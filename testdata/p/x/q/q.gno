package q

// Contract-less foreign shapes: a container whose elements are interfaces.

type T struct {
	X int
}

type IfaceHolder struct {
	V any
}

func SetIfaceFieldPtr(h *IfaceHolder) { h.V.(*T).X = 7 }

func SetIfaceFieldVal(h IfaceHolder) { h.V.(*T).X = 7 }

func SetSliceOfIface(s []any) { s[0].(*T).X = 7 }

func SetMapOfIface(m map[string]any) { m["k"].(*T).X = 7 }

func SetArrayOfIface(a [2]any) { a[0].(*T).X = 7 }

func SetSliceIfaceElem(s []any) { s[0].([]int)[0] = 7 }

func SetMapIfaceElem(m map[string]any) { m["k"].(map[string]int)["k"] = 7 }

type ArrH struct {
	A [2]*T
}

func SetArrFieldPtr(h *ArrH) { h.A[0].X = 7 }

func SetArrFieldVal(h ArrH) { h.A[0].X = 7 }
