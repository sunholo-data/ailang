package eval

import (
	"errors"
	"strings"
)

// ErrorText is err's text for data: a value of the program, such as Err(text),
// or a trace. The bytecode VM adds a function and a line to its errors, the
// evaluator does not, and data must not depend on the engine or on where the
// program is installed. An error shown to a user keeps them: use err.Error().
func ErrorText(err error) string {
	var placed interface {
		error
		TextWithoutPlace() string
	}
	if !errors.As(err, &placed) {
		return err.Error()
	}
	return strings.Replace(err.Error(), placed.Error(), placed.TextWithoutPlace(), 1)
}
