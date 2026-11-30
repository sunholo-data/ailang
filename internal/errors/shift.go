package errors

// NegativeShiftError is RT_SHIFT. Both engines keep the offending count
// available to callers while retaining the existing diagnostic text.
type NegativeShiftError struct {
	Amount int64
}

func (e *NegativeShiftError) Error() string { return "[RT_SHIFT] negative shift amount" }

// Code returns the RT_SHIFT diagnostic code.
func (e *NegativeShiftError) Code() string { return "RT_SHIFT" }

// CheckShiftAmount rejects negative counts. Counts at or above the bit width
// are valid and go through the usual Go shift semantics.
func CheckShiftAmount(amount int64) error {
	if amount < 0 {
		return &NegativeShiftError{Amount: amount}
	}
	return nil
}
