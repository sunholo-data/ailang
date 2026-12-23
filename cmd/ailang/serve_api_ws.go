package main

import (
	"flag"

	apiservercli "github.com/sunholo-data/ailang/internal/apiserver/cli"
	"github.com/sunholo-data/ailang/internal/effects"
)

type serveAPIWSFlags struct {
	inner *apiservercli.WSFlags
}

func registerServeAPIWSFlags(fs *flag.FlagSet) *serveAPIWSFlags {
	return &serveAPIWSFlags{inner: apiservercli.RegisterWSFlags(fs)}
}

func (f *serveAPIWSFlags) apply(effCtx *effects.EffContext) error {
	return f.inner.Apply(effCtx)
}
