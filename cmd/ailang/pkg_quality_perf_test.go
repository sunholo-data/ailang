package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestMeasureBytecodeAndPerf_EndToEnd(t *testing.T) {
	dir := t.TempDir()
	toml := `[package]
name = "demo/perfpkg"
version = "0.1.0"
edition = "1"
ailang = ">=1.8.0"

[exports]
modules = ["demo/perfpkg/core"]

[effects]
max = ["IO"]
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(toml), 0644); err != nil {
		t.Fatal(err)
	}

	src := `module demo/perfpkg/core

import std/io (println)

export pure func addOne(x: int) -> int = x + 1

export pure func sumNonTail(xs: [int]) -> int =
  match xs {
    [] => 0,
    x :: rest => x + sumNonTail(rest)
  }

export pure func badAppend(xs: [int], acc: [int]) -> [int] =
  match xs {
    [] => acc,
    x :: rest => badAppend(rest, acc ++ [x])
  }

export func pollLoop(n: int) -> () ! {IO} =
  if n <= 0 then () else {
    println("tick")
    pollLoop(n - 1)
  }
`
	srcFile := filepath.Join(dir, "core.ail")
	if err := os.WriteFile(srcFile, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	manifest, err := pkg.LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}

	var in pkg.QualityInputs
	in.CompileOK = true
	in.CompileFiles = 1
	measureBytecodeAndPerf(dir, []string{srcFile}, &in)

	if in.KernelEligibility == nil || in.KernelEligibility.Total == 0 {
		t.Fatalf("expected non-empty KernelEligibility, got %+v", in.KernelEligibility)
	}
	if in.KernelEligibility.Eligible < 1 {
		t.Errorf("expected at least 1 kernel-eligible function (addOne), got %+v", in.KernelEligibility)
	}
	if len(in.KernelEligibility.Reasons) == 0 {
		t.Errorf("expected grouped refusal reasons for non-kernel functions (pollLoop), got %+v", in.KernelEligibility)
	}

	report := pkg.BuildQualityReport(manifest, pkg.ModePublisher, in, false)
	if report.Kernels == nil || len(report.Kernels.Reasons) == 0 {
		t.Errorf("report.Kernels missing refusal breakdown: %+v", report.Kernels)
	}
	if report.Perf == nil {
		t.Fatalf("expected report.Perf section to be populated")
	}
	if len(report.Perf.NonTailLinear) == 0 {
		t.Errorf("expected PUB040 non-tail linear finding for sumNonTail")
	}
	if len(report.Perf.QuadraticLoops) == 0 {
		t.Errorf("expected PUB041 quadratic loop finding for badAppend")
	}
	if len(report.Perf.UnboundedEffect) == 0 {
		t.Errorf("expected PUB042 unbounded effect recursion finding for pollLoop")
	}

	badgeCodes := map[string]bool{}
	for _, b := range report.Badges {
		badgeCodes[b.Code] = true
	}
	for _, want := range []string{"PUB032", "PUB040", "PUB041", "PUB042"} {
		if !badgeCodes[want] {
			t.Errorf("missing expected badge %s in %+v", want, report.Badges)
		}
	}
}
