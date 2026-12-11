package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestLocalFSStore(t *testing.T) {
	dir := t.TempDir()
	st, err := NewLocalFS(dir)
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	ctx := context.Background()

	n, err := st.Put(ctx, "org1/logo/test.png", strings.NewReader("png-bytes"), "image/png")
	if err != nil || n != 9 {
		t.Fatalf("Put = (%d, %v)", n, err)
	}

	rc, err := st.Get(ctx, "org1/logo/test.png")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != "png-bytes" {
		t.Fatalf("got %q, want png-bytes", string(got))
	}

	keys, err := st.List(ctx, "org1/")
	if err != nil || len(keys) != 1 || keys[0] != "org1/logo/test.png" {
		t.Fatalf("List = (%v, %v)", keys, err)
	}

	// Path traversal must fail
	if _, err := st.Put(ctx, "../escape.txt", strings.NewReader("bad"), "text/plain"); err == nil {
		t.Fatalf("expected path traversal error")
	}

	if err := st.Delete(ctx, "org1/logo/test.png"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	keys, _ = st.List(ctx, "")
	if len(keys) != 0 {
		t.Fatalf("expected empty after delete, got %v", keys)
	}
}

func TestS3Store(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIA_TEST/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		// Path style: /mybucket/<key>
		trimmed := strings.TrimPrefix(r.URL.Path, "/mybucket")
		key := strings.TrimPrefix(trimmed, "/")

		mu.Lock()
		defer mu.Unlock()

		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			objects[key] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				prefix := r.URL.Query().Get("prefix")
				var xmlBuf bytes.Buffer
				xmlBuf.WriteString(`<ListBucketResult><IsTruncated>false</IsTruncated>`)
				for k := range objects {
					if strings.HasPrefix(k, prefix) {
						xmlBuf.WriteString(`<Contents><Key>` + k + `</Key></Contents>`)
					}
				}
				xmlBuf.WriteString(`</ListBucketResult>`)
				w.Header().Set("Content-Type", "application/xml")
				_, _ = w.Write(xmlBuf.Bytes())
				return
			}
			b, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	st, err := NewS3(S3Config{
		Endpoint:   srv.URL,
		Bucket:     "mybucket",
		Region:     "eu-south-1",
		AccessKey:  "AKIA_TEST",
		SecretKey:  "SECRET_TEST",
		Prefix:     "miaasd",
		PathStyle:  true,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewS3: %v", err)
	}
	ctx := context.Background()

	if _, err := st.Put(ctx, "org1/cert.pdf", strings.NewReader("%PDF-1.7"), "application/pdf"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	rc, err := st.Get(ctx, "org1/cert.pdf")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "%PDF-1.7" {
		t.Fatalf("got %q", string(b))
	}

	keys, err := st.List(ctx, "org1/")
	if err != nil || len(keys) != 1 || keys[0] != "org1/cert.pdf" {
		t.Fatalf("List = (%v, %v)", keys, err)
	}

	if err := st.Delete(ctx, "org1/cert.pdf"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := st.Get(ctx, "org1/cert.pdf"); err == nil {
		t.Fatalf("expected error after delete")
	}
}
