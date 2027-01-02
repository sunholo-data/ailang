package apiserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/httpjson"
	"github.com/sunholo-data/ailang/pkg/embed"
)

// callOpts controls per-route behavior for callFunction.
type callOpts struct {
	Raw          bool     // @raw: pass full HttpRequest record instead of parsed args
	Nowrap       bool     // @nowrap: skip FunctionCallResponse envelope, return raw JSON
	ParamNames   []string // parameter names for named JSON binding
	ParamTypes   []string // parameter type strings for zero-value padding
	ParamSchemas []ParamSchema
	ParamZeros   []any // declared-record zeros (param_zero.go)
}

// callFunction executes an AILANG function and writes the response.
// Shared by both the catch-all handler and custom route handlers.
func (s *Server) callFunction(w http.ResponseWriter, r *http.Request, modulePath, funcName string, opts ...callOpts) {
	if os.Getenv("DEBUG_CONCURRENCY") == "1" {
		log.Printf("[CONCURRENCY] callFunction entered: %s/%s (goroutine %d)", modulePath, funcName, goroutineID())
	}
	// Parse arguments based on content type
	var args []interface{}
	var opt callOpts
	if len(opts) > 0 {
		opt = opts[0]
	}

	// _auth: know who is calling before reading anything they sent, and parse
	// that against the parameters a client supplies.
	declared := opt
	authSlot := authParamIndex(opt.ParamNames)
	var identity map[string]any
	if authSlot >= 0 {
		opt = clientParams(opt)
		var admitted bool
		if identity, admitted = s.admitRoute(w, r); !admitted {
			return
		}
	}

	if opt.Raw {
		// @raw routes: pass full HttpRequest record instead of parsed args
		body, err := readRequestBody(r, 1<<20) // 1MB limit
		if err != nil {
			httpjson.Write(w, http.StatusBadRequest, FunctionCallResponse{
				Module: modulePath,
				Func:   funcName,
				Error:  "failed to read request body",
			})
			return
		}
		args = []interface{}{buildHttpRequestRecord(r, body)}
	} else if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		// Handle file uploads via multipart/form-data
		maxSize := s.maxUploadSize
		if maxSize == 0 {
			maxSize = 50 << 20 // 50MB default
		}
		// The upload cap is enforced on the BODY (MaxBytesReader); the
		// ParseMultipartForm argument is only how much of it stays in RAM
		// before net/http spills parts to disk. Passing the cap there held a
		// 50 MB upload entirely in memory (M-V1-MEMORY-FOOTPRINT F9).
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		if err := r.ParseMultipartForm(multipartMemoryThreshold); err != nil {
			httpjson.Write(w, http.StatusRequestEntityTooLarge, FunctionCallResponse{
				Module: modulePath,
				Func:   funcName,
				Error:  fmt.Sprintf("multipart parse error: %v", err),
			})
			return
		}
		if authSlot >= 0 {
			if issue := clientAuthIssue(r, nil, authSlot); issue != "" {
				_ = r.MultipartForm.RemoveAll()
				refuseRoute(w, http.StatusBadRequest, modulePath, funcName, issue)
				return
			}
		}
		var cleanup func()
		var parseErr error
		args, cleanup, parseErr = parseMultipartArgsWithNames(r, maxSize, opt.ParamNames, opt.ParamTypes, opt.ParamZeros)
		typeFormTextArgs(r.MultipartForm, opt.ParamNames, opt.ParamSchemas, args)
		if cleanup != nil {
			defer cleanup()
		}
		if parseErr != nil {
			httpjson.Write(w, http.StatusBadRequest, FunctionCallResponse{
				Module: modulePath,
				Func:   funcName,
				Error:  fmt.Sprintf("failed to parse multipart: %v", parseErr),
			})
			return
		}
	} else {
		// Default: JSON body
		body, err := readRequestBody(r, 1<<20) // 1MB limit
		if err != nil {
			httpjson.Write(w, http.StatusBadRequest, FunctionCallResponse{
				Module: modulePath,
				Func:   funcName,
				Error:  "failed to read request body",
			})
			return
		}

		if authSlot >= 0 {
			if issue := clientAuthIssue(r, body, authSlot); issue != "" {
				refuseRoute(w, http.StatusBadRequest, modulePath, funcName, issue)
				return
			}
		}

		// resolveArgs owns the precedence: body → query (when body source
		// is not Real) → zero-value padding. The provenance-based fallback
		// guard prevents zero-padding from silently shadowing query args
		// for GET handlers with declared params.
		// See: design_docs/planned/v0_21_0/m-serveapi-get-query-shadow.md
		var parseErr error
		args, _, parseErr = resolveArgs(r, body, opt.ParamNames, opt.ParamTypes, opt.ParamZeros)
		if parseErr != nil {
			httpjson.Write(w, http.StatusBadRequest, FunctionCallResponse{
				Module: modulePath,
				Func:   funcName,
				Error:  fmt.Sprintf("invalid arguments: %v", parseErr),
			})
			return
		}
	}

	// Inject request headers for @route handlers declaring a _headers parameter.
	// This allows @route functions to access HTTP headers (e.g., auth tokens)
	// without switching to @raw (which loses multipart parsing).
	if !opt.Raw && len(opt.ParamNames) > 0 {
		for i, name := range opt.ParamNames {
			if name == "_headers" && i < len(args) {
				args[i] = stringMapToJObject(r.Header)
			}
		}
	}

	// Multipart and raw paths don't route through resolveArgs; preserve the
	// historical "empty args + query present" fallback for them so that
	// query data still reaches handlers that bypassed JSON-body parsing.
	if len(args) == 0 && len(r.URL.Query()) > 0 {
		args = parseQueryArgs(r.URL.Query())
	}

	// Last, so that nothing above can put a client's value in the slot.
	if authSlot >= 0 {
		opt = declared
		var err error
		if args, err = bindServerArgs(opt, args, r.Header, identity); err != nil {
			refuseRoute(w, http.StatusBadRequest, modulePath, funcName, fmt.Sprintf("invalid arguments: %v", err))
			return
		}
	}

	// Flush Debug ghost effect output after each request
	defer s.flushDebugOutput()

	args, bindErr := bindCallArgs(ExportInfo{ParamNames: opt.ParamNames, ParamSchemas: opt.ParamSchemas}, args)
	if bindErr != nil {
		httpjson.Write(w, http.StatusBadRequest, FunctionCallResponse{Module: modulePath, Func: funcName, Error: fmt.Sprintf("invalid arguments: %v", bindErr)})
		return
	}

	debugConc := os.Getenv("DEBUG_CONCURRENCY") == "1"
	if debugConc {
		log.Printf("[CONCURRENCY] calling engine.Call %s/%s (goroutine %d)", modulePath, funcName, goroutineID())
	}
	start := time.Now()
	result, callErr := s.call(nil, modulePath, funcName, args...)
	elapsed := time.Since(start).Milliseconds()
	if debugConc {
		log.Printf("[CONCURRENCY] engine.Call returned %s/%s (goroutine %d, err=%v, %dms)", modulePath, funcName, goroutineID(), callErr, elapsed)
	}

	if callErr != nil {
		if restart := errRestart(""); errors.As(callErr, &restart) {
			refuseRoute(w, http.StatusServiceUnavailable, modulePath, funcName, restart.Error())
			return
		}
		if isCleanExit(callErr) {
			httpjson.Write(w, http.StatusOK, FunctionCallResponse{
				Module:    modulePath,
				Func:      funcName,
				ElapsedMs: elapsed,
			})
			return
		}
		log.Printf("[API] %s/%s failed: %v", modulePath, funcName, callErr)
		httpjson.Write(w, http.StatusInternalServerError, FunctionCallResponse{
			Module:      modulePath,
			Func:        funcName,
			Error:       s.failureText(callErr),
			ErrorDetail: s.runtimeErrorDetail(callErr),
			ElapsedMs:   elapsed,
		})
		return
	}

	// Unwrap Result.Ok before inspecting raw-response metadata.
	if tagged, ok := result.(*eval.TaggedValue); ok && tagged.CtorName == "Ok" && len(tagged.Fields) == 1 {
		result = tagged.Fields[0]
	}

	// Check if result is a raw response record (has _body field)
	if rec, ok := result.(*eval.RecordValue); ok {
		if _, hasBody := rec.Fields["_body"]; hasBody {
			writeRawResponse(w, rec, elapsed)
			return
		}
	}

	// Check if result is a Result.Err — map to non-200 HTTP status.
	// Must inspect the raw eval.Value BEFORE ToGo conversion so we can
	// extract _status from RecordValue fields with proper typing.
	if errStatus, errPayload, isErr := resultErrStatus(result); isErr {
		goErr, convErr := embed.ToGo(errPayload)
		if convErr != nil {
			convErr = fmt.Errorf("result conversion failed: %w", convErr)
			log.Printf("[API] %s/%s failed: %q", modulePath, funcName, convErr)
			goErr = s.failureText(convErr)
		}

		if opt.Nowrap {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Elapsed-Ms", fmt.Sprintf("%d", elapsed))
			w.WriteHeader(errStatus)
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			_ = enc.Encode(goErr)
			return
		}

		httpjson.Write(w, errStatus, FunctionCallResponse{
			Module:    modulePath,
			Func:      funcName,
			Error:     fmt.Sprintf("%v", goErr),
			ElapsedMs: elapsed,
		})
		return
	}

	var headers http.Header
	if opt.Nowrap {
		var err error
		headers, err = responseHeaders(result)
		if err != nil {
			writeResponseHeaderError(w, err, elapsed)
			return
		}
		result = withoutResponseHeaders(result)
	}

	// Convert only after extracting response metadata from the typed value.
	goResult, err := embed.ToGo(result)
	if err != nil {
		err = fmt.Errorf("result conversion failed: %w", err)
		log.Printf("[API] %s/%s failed: %q", modulePath, funcName, err)
		httpjson.Write(w, http.StatusInternalServerError, FunctionCallResponse{
			Module: modulePath, Func: funcName,
			Error: s.failureText(err), ElapsedMs: elapsed,
		})
		return
	}

	// @nowrap: return raw JSON without FunctionCallResponse envelope
	if opt.Nowrap {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Elapsed-Ms", fmt.Sprintf("%d", elapsed))

		setResponseHeaders(w, headers)

		w.WriteHeader(http.StatusOK)

		// Auto-unwrap: if result is a string containing a valid JSON object or array,
		// write it as raw bytes instead of double-encoding through json.Encoder.
		// This handles the common pattern: encode(jo([...])) -> '{"key":"val"}'
		if s, ok := goResult.(string); ok && isValidJSONObjectOrArray(s) {
			_, _ = w.Write([]byte(s))
			_, _ = w.Write([]byte("\n"))
			return
		}

		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(goResult)
		return
	}

	// Default: JSON-wrapped response
	httpjson.Write(w, http.StatusOK, FunctionCallResponse{
		Module:    modulePath,
		Func:      funcName,
		Result:    goResult,
		ElapsedMs: elapsed,
	})
}

// resultErrStatus checks if a value is a Result.Err variant and returns the
// HTTP status code and error payload. If the Err payload is a record containing
// a _status field, that value is used as the HTTP status code and stripped from
// the payload. Otherwise the default status is 400 (Bad Request).
func resultErrStatus(v eval.Value) (status int, payload eval.Value, isErr bool) {
	tagged, ok := v.(*eval.TaggedValue)
	if !ok || tagged.CtorName != "Err" {
		return 0, nil, false
	}

	// Err() with no fields — return 400 with empty error
	if len(tagged.Fields) == 0 {
		return http.StatusBadRequest, &eval.StringValue{Value: "error"}, true
	}

	payload = tagged.Fields[0]
	status = http.StatusBadRequest

	// If Err payload is a record with _status, extract and strip it
	if rec, ok := payload.(*eval.RecordValue); ok {
		if statusVal, ok := rec.Fields["_status"]; ok {
			if iv, ok := statusVal.(*eval.IntValue); ok {
				status = iv.Value
			}
			// Strip _status from payload — it's metadata, not response content
			stripped := &eval.RecordValue{Fields: make(map[string]eval.Value, len(rec.Fields)-1)}
			for k, v := range rec.Fields {
				if k != "_status" {
					stripped.Fields[k] = v
				}
			}
			payload = stripped
		}
	}

	return status, payload, true
}

// writeRawResponse writes a raw HTTP response from a record with _body, _status, _headers fields.
// This enables AILANG functions to return binary files with custom content types.
func writeRawResponse(w http.ResponseWriter, rec *eval.RecordValue, elapsedMs int64) {
	headers, err := responseHeaders(rec)
	if err != nil {
		writeResponseHeaderError(w, err, elapsedMs)
		return
	}
	// Defaults must be on the writer before committing the status.
	switch rec.Fields["_body"].(type) {
	case *eval.BytesValue:
		w.Header().Set("Content-Type", "application/octet-stream")
	case *eval.StringValue:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "application/json")
	}
	setResponseHeaders(w, headers)

	// Add timing header
	w.Header().Set("X-Elapsed-Ms", fmt.Sprintf("%d", elapsedMs))

	// Set status code from _status field
	status := http.StatusOK
	if statusVal, ok := rec.Fields["_status"]; ok {
		if iv, ok := statusVal.(*eval.IntValue); ok {
			status = iv.Value
		}
	}
	w.WriteHeader(status)

	// Write body from _body field
	body := rec.Fields["_body"]
	switch b := body.(type) {
	case *eval.BytesValue:
		_, _ = w.Write(b.Value)
	case *eval.StringValue:
		_, _ = w.Write([]byte(b.Value))
	default:
		// Fall back to JSON for other types
		goVal, _ := embed.ToGo(body)
		_ = json.NewEncoder(w).Encode(goVal) // status already written above
	}
}

// readRequestBody reads the request body with a size limit.
func readRequestBody(r *http.Request, maxSize int64) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	return io.ReadAll(io.LimitReader(r.Body, maxSize))
}

// parseMultipartArgs extracts function arguments from a multipart/form-data request.
// File fields become *eval.BytesValue, non-file fields become strings.
func parseMultipartArgs(r *http.Request, maxSize int64) ([]interface{}, error) {
	if r.MultipartForm == nil {
		return nil, nil
	}

	var args []interface{}

	// File fields become BytesValue
	for _, fileHeaders := range r.MultipartForm.File {
		for _, fh := range fileHeaders {
			f, err := fh.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open uploaded file %q: %w", fh.Filename, err)
			}
			data, err := io.ReadAll(io.LimitReader(f, maxSize))
			f.Close()
			if err != nil {
				return nil, fmt.Errorf("failed to read uploaded file %q: %w", fh.Filename, err)
			}
			args = append(args, &eval.BytesValue{
				Value:    data,
				Filename: fh.Filename,
				MimeType: fh.Header.Get("Content-Type"),
			})
		}
	}

	// Non-file form fields become string args
	for _, values := range r.MultipartForm.Value {
		for _, v := range values {
			args = append(args, v)
		}
	}

	return args, nil
}

// writeTempFile writes data to a temp file preserving the original filename.
// Creates a unique temp directory and writes the file with its original name,
// so filepath.Base(path) returns the real filename (e.g. "report.docx").
// Caller is responsible for cleanup (remove the parent directory).
// multipartMemoryThreshold is how much of a multipart body net/http keeps in
// RAM before spilling parts to disk. The upload cap is a separate, larger
// number enforced by http.MaxBytesReader on the body.
const multipartMemoryThreshold = 4 << 20

// multipartFileArg turns one uploaded part into the handler's argument. A
// string param receives a temp-file PATH, written by streaming the part
// (io.Copy) — the part is never held as a []byte. A bytes param receives the
// bytes, which are the value itself and the one copy that must exist.
// Returns the temp path when one was written so the caller can clean it up.
func multipartFileArg(fh *multipart.FileHeader, maxSize int64, paramType string) (arg interface{}, tmpPath string, err error) {
	if paramType == "string" {
		f, err := fh.Open()
		if err != nil {
			return nil, "", fmt.Errorf("failed to open uploaded file %q: %w", fh.Filename, err)
		}
		defer f.Close()
		tmpPath, err := writeTempFile(io.LimitReader(f, maxSize), fh.Filename)
		if err != nil {
			return nil, "", fmt.Errorf("failed to write temp file: %w", err)
		}
		return tmpPath, tmpPath, nil
	}
	data, err := readMultipartFile(fh, maxSize)
	if err != nil {
		return nil, "", err
	}
	return &eval.BytesValue{
		Value:    data,
		Filename: fh.Filename,
		MimeType: fh.Header.Get("Content-Type"),
	}, "", nil
}

func writeTempFile(src io.Reader, originalFilename string) (string, error) {
	dir, err := os.MkdirTemp("", "ailang-upload-*")
	if err != nil {
		return "", err
	}
	// filepath.Base strips any directory components the client may have
	// embedded in the multipart filename (e.g. "../../etc/passwd" or
	// "sub/dir/report.docx"). Without this, filepath.Join would happily
	// resolve the traversal and write outside `dir`. Base still returns
	// ".." for a literal "..", so reject that explicitly too.
	name := filepath.Base(originalFilename)
	if name == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		name = "upload"
	}
	path := filepath.Join(dir, name)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		os.RemoveAll(dir)
		return "", err
	}
	if err := out.Close(); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return path, nil
}

// parseMultipartArgsWithNames maps multipart fields to function parameters by name.
// File fields become *eval.BytesValue or temp file paths (if target param is string).
// Non-file fields become strings. Unmatched params get zero-values.
// Returns args, a cleanup function for temp files, and any error.
// Falls back to positional parseMultipartArgs when no paramNames are provided.
func parseMultipartArgsWithNames(r *http.Request, maxSize int64, paramNames []string, paramTypes []string, paramZeros []any) ([]interface{}, func(), error) {
	if r.MultipartForm == nil || len(paramNames) == 0 {
		args, err := parseMultipartArgs(r, maxSize)
		return args, func() {}, err
	}

	args := make([]interface{}, len(paramNames))
	var tempFiles []string
	matchedFiles := map[string]bool{} // track which multipart file fields were consumed

	// Pass 1: exact name matching (field name == param name)
	for i, name := range paramNames {
		paramType := ""
		if i < len(paramTypes) {
			paramType = paramTypes[i]
		}

		// Check file fields first
		if fileHeaders, ok := r.MultipartForm.File[name]; ok && len(fileHeaders) > 0 {
			fh := fileHeaders[0]
			matchedFiles[name] = true
			arg, tmpPath, err := multipartFileArg(fh, maxSize, paramType)
			if err != nil {
				removeTempFiles(tempFiles)
				return nil, nil, err
			}
			if tmpPath != "" {
				tempFiles = append(tempFiles, tmpPath)
			}
			args[i] = arg
			continue
		}

		// Check non-file form fields
		if values, ok := r.MultipartForm.Value[name]; ok && len(values) > 0 {
			args[i] = values[0]
			continue
		}

		// Not matched yet — leave nil for now (filled in pass 2 or zero-padded)
	}

	// Pass 2: assign unmatched file uploads to unmatched file-accepting params.
	// This handles curl -F 'file=@doc.docx' when the param is named 'filepath'.
	// A warning is logged so server operators can see the fallback was used.
	type unmatchedFile struct {
		fieldName string
		header    *multipart.FileHeader
	}
	var unmatchedFiles []unmatchedFile
	for fieldName, fileHeaders := range r.MultipartForm.File {
		if !matchedFiles[fieldName] && len(fileHeaders) > 0 {
			unmatchedFiles = append(unmatchedFiles, unmatchedFile{fieldName, fileHeaders[0]})
		}
	}

	if len(unmatchedFiles) > 0 {
		fileIdx := 0
		for i := range paramNames {
			if args[i] != nil || fileIdx >= len(unmatchedFiles) {
				continue
			}
			paramType := ""
			if i < len(paramTypes) {
				paramType = paramTypes[i]
			}
			// Only assign to string or bytes params that weren't matched in pass 1
			if paramType == "string" || paramType == "bytes" || paramType == "" {
				uf := unmatchedFiles[fileIdx]
				log.Printf("  WARNING: multipart field %q does not match param %q — assigning by position (use -F '%s=@file' for exact match)", uf.fieldName, paramNames[i], paramNames[i])
				fileIdx++
				arg, tmpPath, err := multipartFileArg(uf.header, maxSize, paramType)
				if err != nil {
					removeTempFiles(tempFiles)
					return nil, nil, err
				}
				if tmpPath != "" {
					tempFiles = append(tempFiles, tmpPath)
				}
				args[i] = arg
			}
		}
	}

	// Pass 3: zero-value pad any remaining unmatched params
	for i := range args {
		if args[i] == nil {
			args[i] = paramZero(paramTypes, paramZeros, i)
		}
	}

	cleanup := func() {
		removeTempFiles(tempFiles)
	}
	return args, cleanup, nil
}

// readMultipartFile opens and reads a multipart file header, respecting the size limit.
func readMultipartFile(fh *multipart.FileHeader, maxSize int64) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open uploaded file %q: %w", fh.Filename, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSize))
	if err != nil {
		return nil, fmt.Errorf("failed to read uploaded file %q: %w", fh.Filename, err)
	}
	return data, nil
}

// removeTempFiles removes temporary upload files and their parent directories.
func removeTempFiles(paths []string) {
	for _, p := range paths {
		os.RemoveAll(filepath.Dir(p))
	}
}
