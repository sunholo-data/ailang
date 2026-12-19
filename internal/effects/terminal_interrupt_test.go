package effects

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestTerminalOfferInterruptLifecycle(t *testing.T) {
	ctx, session, _ := fakeTerminalContext(nil)
	session.state.active = session
	registerTerminalSession(session)
	defer func() { _ = session.close() }()

	// No in-flight readEvent: offer must return false so SIGINT escalates to 130.
	if offerInterruptToActiveSessions() {
		t.Fatal("offered interrupt without an in-flight readEvent")
	}

	// Pre-populate a queued key event to confirm Interrupted preempts without dropping it.
	if err := session.decoder.feed([]byte("a"), time.Now()); err != nil {
		t.Fatal(err)
	}

	// Simulate an in-flight readEvent consumer.
	session.readEventInFlight.Add(1)
	if !offerInterruptToActiveSessions() {
		t.Fatal("expected first SIGINT with in-flight readEvent to be offered")
	}
	// Second SIGINT on the same session must escalate instead of being swallowed.
	if offerInterruptToActiveSessions() {
		t.Fatal("expected second SIGINT on same session to escalate")
	}
	session.readEventInFlight.Add(-1)

	handle := terminalTag("TerminalSession", &eval.IntValue{Value: session.id})
	ev, err := TerminalReadEvent(ctx, []eval.Value{handle, &eval.IntValue{Value: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if ev.String() != "Ok(Interrupted)" {
		t.Fatalf("first readEvent = %v, want Ok(Interrupted)", ev)
	}

	// Queued key event must still be intact after Interrupted delivery.
	ev, err = TerminalReadEvent(ctx, []eval.Value{handle, &eval.IntValue{Value: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if ev.String() != "Ok(Key(Text(a)))" {
		t.Fatalf("second readEvent = %v, want Ok(Key(Text(a)))", ev)
	}
}
