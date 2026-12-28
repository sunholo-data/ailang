package effects

import (
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestSelectEventsFold_Semantics(t *testing.T) {
	t.Run("AllSourcesClosed_AccumulatesInOrder", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Stream = NewStreamContext()
		src := newMockSource("s", 1, 10)
		src.Send(streamEvent{kind: "message", text: "a"})
		src.Send(streamEvent{kind: "message", text: "b"})
		src.Send(streamEvent{kind: "message", text: "c"})
		src.Close()
		id := ctx.Stream.AcquireSource(src)

		ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
			acc := args[0].(*eval.StringValue).Value
			evt := args[1].(*eval.TaggedValue)
			if evt.CtorName == "Message" {
				msg := evt.Fields[0].(*eval.StringValue).Value
				return &eval.TupleValue{Elements: []eval.Value{
					&eval.StringValue{Value: acc + msg},
					&eval.BoolValue{Value: true},
				}}, nil
			}
			return &eval.TupleValue{Elements: []eval.Value{args[0], &eval.BoolValue{Value: true}}}, nil
		}

		res, err := StreamSelectEventsFold(ctx, []eval.Value{
			&eval.ListValue{Elements: []eval.Value{makeStreamSource(id)}},
			makeSelectOptionsRec(0, 0),
			&eval.StringValue{Value: ""},
			&eval.UnitValue{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		tup := res.(*eval.TupleValue)
		if got := tup.Elements[0].(*eval.StringValue).Value; got != "abc" {
			t.Errorf("acc = %q, want %q", got, "abc")
		}
		if got := tup.Elements[1].(*eval.TaggedValue).CtorName; got != "AllSourcesClosed" {
			t.Errorf("reason = %q, want AllSourcesClosed", got)
		}
	})

	t.Run("HandlerStopped_CommitsNextAcc", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Stream = NewStreamContext()
		src := newMockSource("s", 1, 10)
		src.Send(streamEvent{kind: "message", text: "one"})
		src.Send(streamEvent{kind: "message", text: "two"})
		src.Close()
		id := ctx.Stream.AcquireSource(src)

		ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
			n := args[0].(*eval.IntValue).Value + 1
			return &eval.TupleValue{Elements: []eval.Value{
				&eval.IntValue{Value: n},
				&eval.BoolValue{Value: n < 1}, // stop immediately after committing 1
			}}, nil
		}

		res, err := StreamSelectEventsFold(ctx, []eval.Value{
			&eval.ListValue{Elements: []eval.Value{makeStreamSource(id)}},
			makeSelectOptionsRec(0, 0),
			&eval.IntValue{Value: 0},
			&eval.UnitValue{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		tup := res.(*eval.TupleValue)
		if got := tup.Elements[0].(*eval.IntValue).Value; got != 1 {
			t.Errorf("acc = %d, want 1", got)
		}
		if got := tup.Elements[1].(*eval.TaggedValue).CtorName; got != "HandlerStopped" {
			t.Errorf("reason = %q, want HandlerStopped", got)
		}
	})

	t.Run("HandlerError_ReturnsLastCommittedAcc", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Stream = NewStreamContext()
		src := newMockSource("s", 1, 10)
		src.Send(streamEvent{kind: "message", text: "ok1"})
		src.Send(streamEvent{kind: "message", text: "ok2"})
		src.Send(streamEvent{kind: "message", text: "boom"})
		src.Send(streamEvent{kind: "message", text: "never"})
		src.Close()
		id := ctx.Stream.AcquireSource(src)

		calls := 0
		ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
			calls++
			acc := args[0].(*eval.StringValue).Value
			evt := args[1].(*eval.TaggedValue)
			msg := evt.Fields[0].(*eval.StringValue).Value
			if msg == "boom" {
				return nil, errors.New("kaboom")
			}
			return &eval.TupleValue{Elements: []eval.Value{
				&eval.StringValue{Value: acc + msg + ","},
				&eval.BoolValue{Value: true},
			}}, nil
		}

		res, err := StreamSelectEventsFold(ctx, []eval.Value{
			&eval.ListValue{Elements: []eval.Value{makeStreamSource(id)}},
			makeSelectOptionsRec(0, 0),
			&eval.StringValue{Value: ""},
			&eval.UnitValue{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != 3 {
			t.Errorf("handler invoked %d times, want 3 (no re-invoke on HandlerError)", calls)
		}
		tup := res.(*eval.TupleValue)
		if got := tup.Elements[0].(*eval.StringValue).Value; got != "ok1,ok2," {
			t.Errorf("last committed acc = %q, want %q", got, "ok1,ok2,")
		}
		reason := tup.Elements[1].(*eval.TaggedValue)
		if reason.CtorName != "HandlerError" || reason.Fields[0].(*eval.StringValue).Value != "kaboom" {
			t.Errorf("reason = %+v, want HandlerError(kaboom)", reason)
		}
	})

	t.Run("IdleTimedOut_PreservesAcc", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Stream = NewStreamContext()
		src := newMockSource("s", 1, 10)
		src.Send(streamEvent{kind: "message", text: "first"})
		id := ctx.Stream.AcquireSource(src)

		ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
			acc := args[0].(*eval.StringValue).Value
			evt := args[1].(*eval.TaggedValue)
			if evt.CtorName == "Message" {
				return &eval.TupleValue{Elements: []eval.Value{
					&eval.StringValue{Value: acc + evt.Fields[0].(*eval.StringValue).Value},
					&eval.BoolValue{Value: true},
				}}, nil
			}
			return &eval.TupleValue{Elements: []eval.Value{args[0], &eval.BoolValue{Value: false}}}, nil
		}

		res, err := StreamSelectEventsFold(ctx, []eval.Value{
			&eval.ListValue{Elements: []eval.Value{makeStreamSource(id)}},
			makeSelectOptionsRec(40, 0),
			&eval.StringValue{Value: ""},
			&eval.UnitValue{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		tup := res.(*eval.TupleValue)
		if got := tup.Elements[0].(*eval.StringValue).Value; got != "first" {
			t.Errorf("acc = %q, want %q", got, "first")
		}
		if got := tup.Elements[1].(*eval.TaggedValue).CtorName; got != "IdleTimedOut" {
			t.Errorf("reason = %q, want IdleTimedOut", got)
		}
	})
}
