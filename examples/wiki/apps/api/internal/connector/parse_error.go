package connector

// ParseError marks failures after the original is available. A failed
// download or a lost grant remains distinguishable when the item is retried.
type ParseError struct{ Cause error }

func (e *ParseError) Error() string { return e.Cause.Error() }
func (e *ParseError) Unwrap() error { return e.Cause }

func parseError(err error) error {
	if err == nil {
		return nil
	}
	return &ParseError{Cause: err}
}
