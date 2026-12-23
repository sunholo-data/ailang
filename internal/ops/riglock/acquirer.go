package riglock

import (
	"context"

	"github.com/sunholo-data/ailang/pkg/riglease"
)

func init() {
	riglease.RegisterAcquirer(riglockAcquirer{})
}

type riglockAcquirer struct{}

func (riglockAcquirer) Acquire(_ context.Context, opts riglease.AcquireOptions) (bool, func(), error) {
	mode := NoWait
	if opts.Wait {
		mode = Wait
	}
	held, rel, err := AcquireAs(mode, opts.Requester)
	return held, func() {
		if rel != nil {
			rel()
		}
	}, err
}

func (riglockAcquirer) RegisterChild(pid int, execPath string) {
	RegisterChild(pid, execPath)
}
