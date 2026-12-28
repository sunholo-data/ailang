package effects

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/fileguard"
)

// Core-4 (v1.8.0): FS metadata, copy, glob, temp files, and bounded streaming folds.
// Every operation routes through ctx.fsBackendFor() (fileguard.Root / os.Root when
// sandboxed, hostFS otherwise) and ctx.fsCheckMutation() for write protection.

const (
	fsCopyBufSize  = 32 * 1024
	fsMaxChunkSize = 64 * 1024 * 1024 // 64 MiB single-chunk safety cap
	fsTempAttempts = 100
)

func init() {
	RegisterOp("FS", "stat", fsStat)
	RegisterOp("FS", "copyFile", fsCopyFile)
	RegisterOp("FS", "glob", fsGlob)
	RegisterOp("FS", "tempDir", fsTempDir)
	RegisterOp("FS", "createTemp", fsCreateTemp)
	RegisterOp("FS", "foldLinesStep", fsFoldLinesStep)
	RegisterOp("FS", "foldChunksStep", fsFoldChunksStep)
}

// fsStat implements FS.stat(path: string) -> Result[FileInfo, string]
// where FileInfo = { size: int, modTimeMs: int, isDir: bool, isRegular: bool, mode: int }.
// mode holds the Unix permission bits (info.Mode().Perm()).
func fsStat(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	p, err := fsPathArg("stat", args, 0, 1)
	if err != nil {
		return nil, err
	}
	b, err := ctx.fsBackendFor()
	if err != nil {
		return nil, err
	}
	info, err := b.Stat(p)
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot stat path: %v", err)), nil
	}
	return fsMakeOk(&eval.RecordValue{
		Fields: map[string]eval.Value{
			"size":      &eval.IntValue{Value: int(info.Size())},
			"modTimeMs": &eval.IntValue{Value: int(info.ModTime().UnixMilli())},
			"isDir":     &eval.BoolValue{Value: info.IsDir()},
			"isRegular": &eval.BoolValue{Value: info.Mode().IsRegular()},
			"mode":      &eval.IntValue{Value: int(info.Mode().Perm())},
		},
	}), nil
}

// fsCopyFile implements FS.copyFile(src: string, dst: string) -> Result[int, string].
// Streams with a 32 KiB buffer without buffering the whole file in memory.
func fsCopyFile(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	src, dst, err := fsRenameArgs("copyFile", args)
	if err != nil {
		return nil, err
	}
	if err := ctx.fsCheckMutation(dst); err != nil {
		return fsMakeErr(fmt.Sprintf("cannot copy file: %v", err)), nil
	}
	b, err := ctx.fsBackendFor()
	if err != nil {
		return nil, err
	}
	srcFile, err := b.Open(src)
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot open source file: %v", err)), nil
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot stat source file: %v", err)), nil
	}
	if srcInfo.IsDir() {
		return fsMakeErr(fmt.Sprintf("cannot copy directory: %s", src)), nil
	}
	if ctx.Env.FSMaxBytes > 0 && srcInfo.Size() > ctx.Env.FSMaxBytes {
		return fsMakeErr(errFSTooLarge(src, srcInfo.Size(), ctx.Env.FSMaxBytes).Error()), nil
	}
	if dstInfo, err := b.Stat(dst); err == nil && os.SameFile(srcInfo, dstInfo) {
		return fsMakeErr(fmt.Sprintf("cannot copy file: source and destination are the same file (%s)", src)), nil
	}

	dstFile, err := b.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot open destination file: %v", err)), nil
	}

	var reader io.Reader = srcFile
	if ctx.Env.FSMaxBytes > 0 {
		reader = io.LimitReader(srcFile, ctx.Env.FSMaxBytes+1)
	}
	buf := make([]byte, fsCopyBufSize)
	n, copyErr := io.CopyBuffer(dstFile, reader, buf)
	closeErr := dstFile.Close()
	if copyErr != nil {
		return fsMakeErr(fmt.Sprintf("cannot copy file: %v", copyErr)), nil
	}
	if ctx.Env.FSMaxBytes > 0 && n > ctx.Env.FSMaxBytes {
		return fsMakeErr(errFSTooLarge(src, -1, ctx.Env.FSMaxBytes).Error()), nil
	}
	if closeErr != nil {
		return fsMakeErr(fmt.Sprintf("cannot close destination file: %v", closeErr)), nil
	}
	return fsMakeOk(&eval.IntValue{Value: int(n)}), nil
}

// fsGlob implements FS.glob(pattern: string) -> Result[[string], string].
// Matches are sorted deterministically. Sandboxed calls walk fileguard.Root.ReadDir
// segment-by-segment so symlinks escaping the root are rejected by the kernel.
func fsGlob(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	pattern, err := fsPathArg("glob", args, 0, 1)
	if err != nil {
		return nil, err
	}
	if pattern == "" {
		return fsMakeOk(&eval.ListValue{Elements: []eval.Value{}}), nil
	}
	b, err := ctx.fsBackendFor()
	if err != nil {
		return nil, err
	}
	var matches []string
	if ctx.fsSandboxed() {
		r, err := ctx.sandboxRoot()
		if err != nil {
			return nil, err
		}
		matches, err = fsGlobSandboxed(b, r, pattern)
		if err != nil {
			return fsMakeErr(err.Error()), nil
		}
	} else {
		matches, err = filepath.Glob(pattern)
		if err != nil {
			return fsMakeErr(fmt.Sprintf("invalid glob pattern: %v", err)), nil
		}
	}
	sort.Strings(matches)
	elems := make([]eval.Value, len(matches))
	for i, m := range matches {
		elems[i] = &eval.StringValue{Value: m}
	}
	return fsMakeOk(&eval.ListValue{Elements: elems}), nil
}

func fsGlobSandboxed(b fsBackend, r *fileguard.Root, pattern string) ([]string, error) {
	wasAbs := filepath.IsAbs(pattern)
	rel, err := r.Rel(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob escapes sandbox: %w", err)
	}
	relSlash := filepath.ToSlash(rel)
	if relSlash == ".." || strings.HasPrefix(relSlash, "../") {
		return nil, fmt.Errorf("glob escapes sandbox: %s", pattern)
	}
	wantDir := strings.HasSuffix(pattern, "/") || strings.HasSuffix(pattern, string(filepath.Separator))

	rawSegs := strings.Split(relSlash, "/")
	segs := make([]string, 0, len(rawSegs))
	for _, s := range rawSegs {
		if s == "" || s == "." {
			continue
		}
		if _, err := path.Match(s, ""); err != nil {
			return nil, fmt.Errorf("invalid glob pattern: %w", err)
		}
		segs = append(segs, s)
	}
	if len(segs) == 0 {
		if _, err := b.Stat("."); err != nil {
			return nil, nil
		}
		if wasAbs {
			return []string{r.Dir()}, nil
		}
		return []string{"."}, nil
	}

	rawMatches, err := walkGlobSegs(b, "", segs, wantDir)
	if err != nil {
		return nil, err
	}
	if !wasAbs {
		return rawMatches, nil
	}
	out := make([]string, len(rawMatches))
	for i, m := range rawMatches {
		out[i] = filepath.Join(r.Dir(), filepath.FromSlash(m))
	}
	return out, nil
}

func hasGlobMeta(seg string) bool {
	return strings.ContainsAny(seg, "*?[\\")
}

func walkGlobSegs(b fsBackend, dir string, segs []string, wantDir bool) ([]string, error) {
	if len(segs) == 0 {
		if wantDir {
			info, err := b.Stat(dir)
			if err != nil || !info.IsDir() {
				return nil, nil
			}
		}
		return []string{dir}, nil
	}
	seg := segs[0]
	rest := segs[1:]
	if !hasGlobMeta(seg) {
		next := seg
		if dir != "" {
			next = dir + "/" + seg
		}
		info, err := b.Stat(next)
		if err != nil {
			if fileguard.IsEscape(err) {
				return nil, fmt.Errorf("glob escapes sandbox: %w", err)
			}
			return nil, nil
		}
		if len(rest) > 0 && !info.IsDir() {
			return nil, nil
		}
		return walkGlobSegs(b, next, rest, wantDir)
	}

	readPath := dir
	if readPath == "" {
		readPath = "."
	}
	entries, err := b.ReadDir(readPath)
	if err != nil {
		if fileguard.IsEscape(err) {
			return nil, fmt.Errorf("glob escapes sandbox: %w", err)
		}
		return nil, nil
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		matched, err := path.Match(seg, name)
		if err != nil {
			return nil, fmt.Errorf("invalid glob pattern: %w", err)
		}
		if !matched {
			continue
		}
		next := name
		if dir != "" {
			next = dir + "/" + name
		}
		if len(rest) == 0 {
			if wantDir {
				info, err := b.Stat(next)
				if err != nil || !info.IsDir() {
					continue
				}
			}
			out = append(out, next)
			continue
		}
		info, err := b.Stat(next)
		if err != nil || !info.IsDir() {
			continue
		}
		sub, err := walkGlobSegs(b, next, rest, wantDir)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return out, nil
}

// fsTempDir implements FS.tempDir() -> string (unit-argument model).
// Returns the sandbox root when AILANG_FS_SANDBOX is active, else os.TempDir().
func fsTempDir(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("tempDir: expected 1 unit argument, got %d", len(args))
	}
	if _, ok := args[0].(*eval.UnitValue); !ok {
		return nil, fmt.Errorf("tempDir: expected unit argument, got %T", args[0])
	}
	if ctx.fsSandboxed() {
		r, err := ctx.sandboxRoot()
		if err != nil {
			return nil, err
		}
		return &eval.StringValue{Value: r.Dir()}, nil
	}
	return &eval.StringValue{Value: os.TempDir()}, nil
}

// fsCreateTemp implements FS.createTemp(dir: string, prefix: string) -> Result[string, string].
// Creates a unique 0600 file inside dir (or sandbox root / os.TempDir() when dir == "").
// An optional '*' in prefix is replaced with 16 random hex chars; otherwise they are appended.
func fsCreateTemp(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	dir, prefix, err := fsRenameArgs("createTemp", args)
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(prefix, `/\`) || strings.Contains(prefix, "..") {
		return fsMakeErr(fmt.Sprintf("invalid temp prefix %q: must not contain path separators or '..'", prefix)), nil
	}
	lead, trail, hasStar := strings.Cut(prefix, "*")
	if !hasStar {
		lead, trail = prefix, ""
	}

	targetDir, displayDir := dir, dir
	if targetDir == "" {
		if ctx.fsSandboxed() {
			r, err := ctx.sandboxRoot()
			if err != nil {
				return nil, err
			}
			targetDir = "."
			displayDir = r.Dir()
		} else {
			targetDir = os.TempDir()
			displayDir = targetDir
		}
	}
	if err := ctx.fsCheckMutation(targetDir); err != nil {
		return fsMakeErr(fmt.Sprintf("cannot create temp file: %v", err)), nil
	}
	b, err := ctx.fsBackendFor()
	if err != nil {
		return nil, err
	}
	// Check targetDir before generating a random filename so missing-directory
	// errors are deterministic across VM and evaluator traces on all OSes.
	info, err := b.Stat(targetDir)
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot create temp file: %v", err)), nil
	}
	if !info.IsDir() {
		return fsMakeErr(fmt.Sprintf("cannot create temp file: %s is not a directory", targetDir)), nil
	}

	var rnd [8]byte
	for range fsTempAttempts {
		if _, err := rand.Read(rnd[:]); err != nil {
			return fsMakeErr(fmt.Sprintf("cannot generate temp filename: %v", err)), nil
		}
		name := lead + hex.EncodeToString(rnd[:]) + trail
		candidate := filepath.Join(targetDir, name)
		if err := ctx.fsCheckMutation(candidate); err != nil {
			return fsMakeErr(fmt.Sprintf("cannot create temp file: %v", err)), nil
		}
		f, err := b.OpenFile(candidate, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return fsMakeErr(fmt.Sprintf("cannot create temp file: %v", err)), nil
		}
		if cerr := f.Close(); cerr != nil {
			return fsMakeErr(fmt.Sprintf("cannot close temp file: %v", cerr)), nil
		}
		return fsMakeOk(&eval.StringValue{Value: filepath.Join(displayDir, name)}), nil
	}
	return fsMakeErr("cannot create temp file: exhausted unique filename attempts"), nil
}

// fsFoldStepResult unpacks a FoldStep[a] value returned by a fold callback.
func fsFoldStepResult(stepVal eval.Value) (acc eval.Value, stop bool, err error) {
	tagged, ok := stepVal.(*eval.TaggedValue)
	if !ok || len(tagged.Fields) != 1 {
		return nil, false, fmt.Errorf("handler must return FoldStep[a] (Continue(acc)|Stop(acc)), got %T", stepVal)
	}
	switch tagged.CtorName {
	case "Stop":
		return tagged.Fields[0], true, nil
	case "Continue":
		return tagged.Fields[0], false, nil
	}
	return nil, false, fmt.Errorf("handler returned unknown FoldStep constructor %q (expected Continue or Stop)", tagged.CtorName)
}

// fsFoldLinesStep implements FS.foldLinesStep(path: string, init: a, step: (a, string) -> FoldStep[a]) -> Result[a, string].
// Streams line-by-line via bufio.Reader without loading the entire file into RAM.
func fsFoldLinesStep(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("foldLinesStep: expected 3 arguments, got %d", len(args))
	}
	pVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("foldLinesStep: expected String for path, got %T", args[0])
	}
	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("foldLinesStep: FnCallerN not set (evaluator not wired)")
	}
	b, err := ctx.fsBackendFor()
	if err != nil {
		return nil, err
	}
	f, err := b.Open(pVal.Value)
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot open file: %v", err)), nil
	}
	defer f.Close()

	reader := bufio.NewReader(f)
	acc := args[1]
	handler := args[2]
	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			line = strings.ToValidUTF8(line, "\uFFFD")
			stepVal, callErr := ctx.FnCallerN(handler, []eval.Value{acc, &eval.StringValue{Value: line}})
			if callErr != nil {
				return fsMakeErr("fold handler error: " + eval.ErrorText(callErr)), nil
			}
			next, stop, stepErr := fsFoldStepResult(stepVal)
			if stepErr != nil {
				return fsMakeErr("fold handler error: " + stepErr.Error()), nil
			}
			acc = next
			if stop {
				return fsMakeOk(acc), nil
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fsMakeErr(fmt.Sprintf("cannot read file: %v", readErr)), nil
		}
	}
	return fsMakeOk(acc), nil
}

// fsFoldChunksStep implements FS.foldChunksStep(path: string, chunkSize: int, init: a, step: (a, bytes) -> FoldStep[a]) -> Result[a, string].
// Streams fixed-size byte chunks (last chunk may be shorter) without loading the entire file into RAM.
func fsFoldChunksStep(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("foldChunksStep: expected 4 arguments, got %d", len(args))
	}
	pVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("foldChunksStep: expected String for path, got %T", args[0])
	}
	sizeVal, ok := args[1].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("foldChunksStep: expected Int for chunkSize, got %T", args[1])
	}
	if sizeVal.Value <= 0 || sizeVal.Value > fsMaxChunkSize {
		return fsMakeErr(fmt.Sprintf("foldChunksStep: chunkSize must be in [1, %d], got %d", fsMaxChunkSize, sizeVal.Value)), nil
	}
	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("foldChunksStep: FnCallerN not set (evaluator not wired)")
	}
	b, err := ctx.fsBackendFor()
	if err != nil {
		return nil, err
	}
	f, err := b.Open(pVal.Value)
	if err != nil {
		return fsMakeErr(fmt.Sprintf("cannot open file: %v", err)), nil
	}
	defer f.Close()

	buf := make([]byte, sizeVal.Value)
	acc := args[2]
	handler := args[3]
	for {
		n, readErr := io.ReadFull(f, buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			stepVal, callErr := ctx.FnCallerN(handler, []eval.Value{acc, &eval.BytesValue{Value: chunk}})
			if callErr != nil {
				return fsMakeErr("fold handler error: " + eval.ErrorText(callErr)), nil
			}
			next, stop, stepErr := fsFoldStepResult(stepVal)
			if stepErr != nil {
				return fsMakeErr("fold handler error: " + stepErr.Error()), nil
			}
			acc = next
			if stop {
				return fsMakeOk(acc), nil
			}
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			return fsMakeErr(fmt.Sprintf("cannot read file: %v", readErr)), nil
		}
	}
	return fsMakeOk(acc), nil
}
