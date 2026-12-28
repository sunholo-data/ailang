package testutil

import (
	"fmt"
	"os"
	"runtime/metrics"
	"time"
)

// MemoryLimit is the usual limit: the largest package used 1.1 GB on 2026-12-28.
const MemoryLimit = 4 << 30

// LimitMemory ends this test process when it has used more than limit bytes, or
// four times that under -race, which makes everything larger.
// Call it from TestMain in a package whose tests make random programs, build
// large values or keep machine code: a -timeout limits time only. On 2026-12-25
// three copies of one test took about 100 GB each, and the machine went down
// with everything on it.
//
// The process exits at once. A failing test would go on, and use more.
func LimitMemory(limit uint64) {
	if RaceEnabled {
		limit *= 4
	}
	go func() {
		for {
			if used := memoryUsed(); used > limit {
				fmt.Fprintf(os.Stderr, "\nFAIL: this test process used %d MB, more than its limit of %d MB (testutil.LimitMemory)\n", used>>20, limit>>20)
				os.Exit(1)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
}

// memoryUsed is the larger of the peak that was resident and what Go holds now.
// Neither is enough: machine code is mapped outside Go, and on a machine that is
// short of memory the system compresses or swaps out what is not in use.
func memoryUsed() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(s)
	return max(peakResident(), s[0].Value.Uint64()-s[1].Value.Uint64())
}
