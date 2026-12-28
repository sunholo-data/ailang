//go:build !unix

package testutil

func peakResident() uint64 { return 0 }
