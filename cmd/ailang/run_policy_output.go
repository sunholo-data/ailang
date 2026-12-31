package main

import (
	"io"
	"sync"
)

// The two pipes have no shared read order. Hold back the last quarter of
// the stdout budget (at most 4 KiB) so a late stderr read can still deliver
// diagnostics written before a stdout flood (#2890). Both streams count
// toward the kill threshold immediately, including any held bytes.
type policyOutput struct {
	limit  int64
	cancel func()

	mu         sync.Mutex
	sent       int64 // bytes committed to either writer, excluding the stdout tail
	stderrSent int64
	tail       []byte
	overCap    bool
}

// claim returns how much of p to forward now and whether to stop reading
// this pipe. Never hold the lock during a potentially blocking write.
func (o *policyOutput) claim(p []byte, stderr bool) (int, bool) {
	if o.limit == 0 {
		return len(p), false
	}
	o.mu.Lock()
	defer o.mu.Unlock()

	free := o.limit - o.sent
	if !o.overCap && int64(len(p)) > free-int64(len(o.tail)) {
		o.overCap = true
		o.cancel()
	}
	if stderr {
		// After cancellation only drain stderr up to the remaining cap.
		n := min(int64(len(p)), free)
		o.sent += n
		o.stderrSent += n
		return int(n), o.overCap && n == free
	}
	if o.overCap {
		return 0, true
	}
	reserve := min(o.limit/4, 4096) - o.stderrSent
	if reserve < 0 {
		reserve = 0
	}
	n := min(int64(len(p)), free-reserve)
	o.sent += n
	o.tail = append(o.tail, p[n:]...)
	return int(n), false
}

// finish runs after both copiers stop. Release unused space to stdout.
func (o *policyOutput) finish(dst io.Writer) {
	if n := min(int64(len(o.tail)), o.limit-o.sent); n > 0 {
		_, _ = dst.Write(o.tail[:n])
	}
}

func (o *policyOutput) copyStream(dst io.Writer, src io.Reader, stderr bool) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			send, stop := o.claim(buf[:n], stderr)
			if send > 0 {
				_, _ = dst.Write(buf[:send])
			}
			if stop {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
