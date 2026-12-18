package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestValidatorRejectsStaleStdlibFloor(t *testing.T) {
	dir := t.TempDir()
	toml := `[package]
name = "sunholo/observe"
version = "0.2.0"
edition = "1"
ailang = ">=0.54.18"

[exports]
modules = ["sunholo/observe/core"]

[effects]
max = []
`
	src := `module sunholo/observe/core
import std/list (nthOr)

export pure func pick(xs: [int]) -> int = nthOr(xs, 0, 0)
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(toml), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core.ail"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	tarball, err := pkg.CreateTarball(dir)
	if err != nil {
		t.Fatalf("CreateTarball: %v", err)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("package", "package.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(tarball); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/publish", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	v := &validator{}
	v.handlePublish(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	respBody := rec.Body.String()
	if !strings.Contains(respBody, "PUB027") || !strings.Contains(respBody, "v0.60.3") || !strings.Contains(respBody, "nthOr") {
		t.Errorf("expected PUB027 naming v0.60.3 and nthOr, got: %s", respBody)
	}
}
