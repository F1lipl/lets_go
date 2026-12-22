package consumer

import "errors"

// Keep the broad categories for errors.Is, and a stable code for DLQ consumers.
type deadLetterError struct {
	code   string
	kind   error
	reason string
}

func (e *deadLetterError) Error() string { return e.reason }
func (e *deadLetterError) Unwrap() error { return e.kind }

var (
	ErrInvalidEvent = errors.New("invalid event")
	ErrInvalidType  = errors.New("invalid count type")
	ErrInvalidCount = errors.New("invalid counter")

	ErrEmptyPayload     = &deadLetterError{"empty_payload", ErrInvalidEvent, "empty event payload"}
	ErrInvalidJSON      = &deadLetterError{"invalid_json", ErrInvalidEvent, "malformed JSON"}
	ErrInvalidField     = &deadLetterError{"invalid_field", ErrInvalidEvent, "unexpected JSON type or out-of-range value"}
	ErrMissingEventID   = &deadLetterError{"missing_event_id", ErrInvalidEvent, "missing or blank event_id"}
	ErrMissingContentID = &deadLetterError{"missing_content_id", ErrInvalidEvent, "missing or blank content_id"}
	ErrInvalidDelta     = &deadLetterError{"invalid_delta", ErrInvalidEvent, "delta must be a nonzero integer"}
	ErrMissingCountType = &deadLetterError{"missing_count_type", ErrInvalidType, "missing or blank count_type"}
	ErrUnknownCountType = &deadLetterError{"unknown_count_type", ErrInvalidType, "unsupported count_type"}

	ErrCounterWrongType = &deadLetterError{"counter_wrong_type", ErrInvalidCount, "content key is not a Redis hash"}
	ErrCounterFormat    = &deadLetterError{"counter_format", ErrInvalidCount, "stored counter is not a nonnegative integer"}
	ErrCounterOverflow  = &deadLetterError{"counter_overflow", ErrInvalidCount, "counter exceeds int64 range"}
	ErrCounterNegative  = &deadLetterError{"counter_negative", ErrInvalidCount, "delta would make counter negative"}
)

func shouldDeadLetter(err error) bool {
	var failure *deadLetterError
	return errors.As(err, &failure)
}
