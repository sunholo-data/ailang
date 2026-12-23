package telemetry

import (
	"context"
	"testing"
)

func TestStartSpan_PureOTel(t *testing.T) {
	tr := Tracer("ops.test")
	ctx, span := StartSpan(context.Background(), tr, "ops.test.span")
	if ctx == nil || span == nil {
		t.Fatal("StartSpan returned nil ctx or span")
	}
	span.End()
}
