package smt

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

const obligationShift = "%shift_nonnegative"

func encodeBV64Shift(op string, args []core.CoreExpr) (string, error) {
	if len(args) != 2 {
		return "", fmt.Errorf("shift %q expects 2 arguments, got %d", op, len(args))
	}
	value, err := EncodeExpr(args[0])
	if err != nil {
		return "", err
	}
	amount, err := EncodeExpr(args[1])
	if err != nil {
		return "", err
	}
	addObligation(obligationShift, fmt.Sprintf("(bvsge %s %s)", amount, bv64Literal(0)))
	return applyBinaryOp(op, value, amount), nil
}

func bv64Arith(op string, operands []string) string {
	wideBits := 1
	switch op {
	case "+":
		op = "bvadd"
	case "-":
		op = "bvsub"
		if len(operands) == 1 {
			op = "bvneg"
		}
	case "*":
		op = "bvmul"
		wideBits = 64
	}
	value := fmt.Sprintf("(%s %s)", op, strings.Join(operands, " "))
	extend := func(term string) string {
		return fmt.Sprintf("((_ sign_extend %d) %s)", wideBits, term)
	}
	wideOperands := make([]string, len(operands))
	for i, term := range operands {
		wideOperands[i] = extend(term)
	}
	addObligation(obligationInt64, fmt.Sprintf("(= (%s %s) %s)", op, strings.Join(wideOperands, " "), extend(value)))
	return value
}
