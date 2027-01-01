package num

type Giver interface{ Give() func() }

func Go(v any) { v.(Giver).Give()() }
