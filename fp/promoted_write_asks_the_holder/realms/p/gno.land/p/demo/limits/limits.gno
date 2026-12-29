package limits

type Span struct{ From, To int }

type Limits struct{ Day Span }
