// The standard errors package: errors.New allocates a fresh non-nil error
// without mutating any caller state. Restated and run on the GnoVM by
// oracle/errors_new.

assume func errors.New(text string) error
  ensures result != nil
