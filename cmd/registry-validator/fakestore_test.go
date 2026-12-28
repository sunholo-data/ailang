package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"
)

// fakeStore answers the parts of the storage JSON API the registry uses. Like
// the real public bucket it keeps old generations: deleting the current one
// leaves them listed and downloadable.
type fakeStore struct {
	mu      sync.Mutex
	next    int64
	objects []*fakeObject
	refuse  func(method, bucket, object string) bool // answers 403
	before  func(method, object string)              // runs first, unlocked
}

type fakeObject struct {
	bucket, name string
	generation   int64
	data         []byte
	deleted      bool // no longer the current generation
	cacheControl string
}

func newFakeStore(t *testing.T) (*fakeStore, *storage.Client) {
	t.Helper()
	f := &fakeStore{next: 1}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	client, err := storage.NewClient(context.Background(), option.WithEndpoint(srv.URL+"/storage/v1/"),
		option.WithoutAuthentication(), storage.WithJSONReads())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return f, client
}

func (f *fakeStore) put(bucket, name string, data []byte) *fakeObject {
	for _, o := range f.objects {
		if o.bucket == bucket && o.name == name {
			o.deleted = true
		}
	}
	o := &fakeObject{bucket: bucket, name: name, generation: f.next, data: data}
	f.next++
	f.objects = append(f.objects, o)
	return o
}

// find returns the current generation, or a given one.
func (f *fakeStore) find(bucket, name, generation string) *fakeObject {
	for _, o := range f.objects {
		if o.bucket == bucket && o.name == name && (generation == "" && !o.deleted || generation == strconv.FormatInt(o.generation, 10)) {
			return o
		}
	}
	return nil
}

// names lists what a bucket holds; old generations too if all is set.
func (f *fakeStore) names(bucket string, all bool) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := []string{}
	for _, o := range f.objects {
		if o.bucket == bucket && (all || !o.deleted) {
			names = append(names, o.name)
		}
	}
	return names
}

func (o *fakeObject) attrs() map[string]interface{} {
	sum := make([]byte, 4)
	binary.BigEndian.PutUint32(sum, crc32.Checksum(o.data, crc32.MakeTable(crc32.Castagnoli)))
	return map[string]interface{}{"kind": "storage#object", "bucket": o.bucket, "name": o.name,
		"generation": strconv.FormatInt(o.generation, 10), "size": strconv.Itoa(len(o.data)), "crc32c": base64.StdEncoding.EncodeToString(sum)}
}

func (f *fakeStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	refuse := func(code int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"error": map[string]interface{}{"code": code, "message": http.StatusText(code)}})
	}
	_, rest, _ := strings.Cut(r.URL.EscapedPath(), "/b/")
	bucket, rest, _ := strings.Cut(rest, "/")
	object, _ := url.PathUnescape(strings.TrimPrefix(strings.TrimPrefix(rest, "o"), "/"))
	var data []byte
	var meta struct{ Name, CRC32C, CacheControl string }
	if r.Method == http.MethodPost {
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		parts := multipart.NewReader(r.Body, params["boundary"])
		head, err := parts.NextPart()
		if err != nil {
			refuse(http.StatusBadRequest)
			return
		}
		_ = json.NewDecoder(head).Decode(&meta)
		body, err := parts.NextPart()
		if err != nil {
			refuse(http.StatusBadRequest)
			return
		}
		data, _ = io.ReadAll(body)
		if object = meta.Name; object == "" {
			object = q.Get("name")
		}
	}
	if f.before != nil {
		f.before(r.Method, object)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil && f.refuse(r.Method, bucket, object) {
		refuse(http.StatusForbidden)
		return
	}
	current := f.find(bucket, object, "")
	switch {
	case r.Method == http.MethodPost:
		if want := q.Get("ifGenerationMatch"); want != "" {
			have := "0"
			if current != nil {
				have = strconv.FormatInt(current.generation, 10)
			}
			if want != have {
				refuse(http.StatusPreconditionFailed)
				return
			}
		}
		o := f.put(bucket, object, data)
		o.cacheControl = meta.CacheControl
		if meta.CRC32C != "" && meta.CRC32C != o.attrs()["crc32c"] {
			refuse(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(o.attrs())
	case object == "": // list
		items := []interface{}{}
		for _, o := range f.objects {
			if o.bucket == bucket && strings.HasPrefix(o.name, q.Get("prefix")) && (!o.deleted || q.Get("versions") == "true") {
				items = append(items, o.attrs())
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"kind": "storage#objects", "items": items})
	default:
		o := f.find(bucket, object, q.Get("generation"))
		if o == nil {
			refuse(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodDelete {
			if q.Get("generation") == "" {
				o.deleted = true
			} else {
				for i := range f.objects {
					if f.objects[i] == o {
						f.objects = append(f.objects[:i], f.objects[i+1:]...)
						break
					}
				}
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if q.Get("alt") == "media" {
			w.Header().Set("X-Goog-Generation", strconv.FormatInt(o.generation, 10))
			_, _ = w.Write(o.data)
			return
		}
		_ = json.NewEncoder(w).Encode(o.attrs())
	}
}
