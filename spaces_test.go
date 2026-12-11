package spaces

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	awss3 "github.com/aws/aws-sdk-go/service/s3"
)

// fakeS3 is just enough path-style S3 for these tests: PUT (honouring
// If-None-Match: * unless ignore is set), GET, and a 500 on demand. It is
// kept here, not imported, so this module depends on nothing of its own.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
	ignore  bool
	broken  bool
	paths   []string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, r.URL.Path)
	if f.broken {
		w.WriteHeader(500)
		io.WriteString(w, `<Error><Code>InternalError</Code><Message>down</Message></Error>`)
		return
	}
	_, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch r.Method {
	case "PUT":
		body, _ := io.ReadAll(r.Body)
		if _, there := f.objects[key]; there && r.Header.Get("If-None-Match") == "*" && !f.ignore {
			w.WriteHeader(412)
			io.WriteString(w, `<Error><Code>PreconditionFailed</Code><Message>no</Message></Error>`)
			return
		}
		f.objects[key] = body
		f.types[key] = r.Header.Get("Content-Type")
	case "GET":
		b, ok := f.objects[key]
		if !ok {
			w.WriteHeader(404)
			io.WriteString(w, `<Error><Code>NoSuchKey</Code><Message>no such key</Message></Error>`)
			return
		}
		w.Write(b)
	default:
		w.WriteHeader(501)
	}
}

func newFake(t *testing.T) (*fakeS3, *awss3.S3) {
	t.Helper()
	f := &fakeS3{objects: map[string][]byte{}, types: map[string]string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := awss3.New(session.Must(session.NewSession(&aws.Config{
		Region: aws.String("us-east-1"), Endpoint: aws.String(srv.URL),
		S3ForcePathStyle: aws.Bool(true), DisableSSL: aws.Bool(true),
		Credentials: credentials.NewStaticCredentials("test", "test", ""),
	})))
	return f, c
}

func TestJSONRoundTrip(t *testing.T) {
	f, c := newFake(t)
	in := map[string]int{"n": 3}
	if err := PutJSON(c, "a/b.json", in); err != nil {
		t.Fatal(err)
	}
	if f.types["a/b.json"] != "application/json" {
		t.Errorf("content type %q", f.types["a/b.json"])
	}
	if f.paths[0] != "/"+Bucket+"/a/b.json" {
		t.Errorf("path %q", f.paths[0])
	}
	var out map[string]int
	if err := GetJSON(c, "a/b.json", &out); err != nil || out["n"] != 3 {
		t.Fatalf("got %v, %v", out, err)
	}
}

func TestTheBucketIsTheOneSet(t *testing.T) {
	f, c := newFake(t)
	old := Bucket
	Bucket = "another"
	t.Cleanup(func() { Bucket = old })
	if err := Put(c, "k", []byte("x"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	if f.paths[0] != "/another/k" {
		t.Errorf("path %q", f.paths[0])
	}
}

func TestAMissingKeyIsNotFoundAndABrokenStoreIsNot(t *testing.T) {
	f, c := newFake(t)
	if _, err := Get(c, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	f.broken = true
	_, err := Get(c, "nope")
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("broken: %v", err)
	}
}

func TestGetReadsAtMostMaxObject(t *testing.T) {
	f, c := newFake(t)
	f.objects["big"] = make([]byte, MaxObject+10)
	b, err := Get(c, "big")
	if err != nil || len(b) != MaxObject {
		t.Fatalf("read %d, %v", len(b), err)
	}
}

func TestPutIfAbsent(t *testing.T) {
	f, c := newFake(t)
	if err := PutIfAbsent(c, "once", []byte("first"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	if err := PutIfAbsent(c, "once", []byte("second"), "text/plain"); !errors.Is(err, ErrExists) {
		t.Fatalf("second put: %v", err)
	}
	if string(f.objects["once"]) != "first" {
		t.Fatalf("kept %q", f.objects["once"])
	}
	// a store that ignores the header writes anyway, and says nothing
	f.ignore = true
	if err := PutIfAbsent(c, "once", []byte("third"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	if string(f.objects["once"]) != "third" {
		t.Fatalf("kept %q", f.objects["once"])
	}
}
