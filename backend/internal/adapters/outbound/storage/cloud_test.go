//go:build cloud

package storage_test

// Prueba del driver S3 contra MinIO (servicio de CI o minio server local):
//
//	AWS_ACCESS_KEY_ID=minioadmin AWS_SECRET_ACCESS_KEY=minioadmin \
//	BRAVOHOME_TEST_S3_URL='s3://bravohome-test?endpoint=http://127.0.0.1:9000&use_path_style=true&region=us-east-1&disable_https=true' \
//	go test -tags cloud ./internal/adapters/outbound/storage/

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/storage"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

func TestS3BlobLifecycle(t *testing.T) {
	conn := os.Getenv("BRAVOHOME_TEST_S3_URL")
	if conn == "" {
		t.Skip("BRAVOHOME_TEST_S3_URL no definida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Arrange: prefijo único por ejecución, como BRAVOHOME_STORAGE_PREFIX_PATH.
	prefix := fmt.Sprintf("run-%d/data", time.Now().UnixNano())
	s, err := storage.Open(ctx, conn, prefix)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	key := "g1/documents/abc"

	// Act + Assert
	if err := s.Put(ctx, key, strings.NewReader("hello s3"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	_ = r.Close()
	if string(b) != "hello s3" {
		t.Fatalf("content %q", b)
	}
	_ = s.Put(ctx, "g2/documents/abc", strings.NewReader("other"), "")
	if err := s.DeletePrefix(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted blob: %v", err)
	}
	if ok, _ := s.Exists(ctx, "g2/documents/abc"); !ok {
		t.Fatal("other collections are untouched")
	}
	// Las claves que escapan del bucket se rechazan también con S3.
	if err := s.Put(ctx, "../escape", strings.NewReader("x"), ""); err == nil {
		t.Fatal("path traversal key accepted")
	}
	_ = s.DeletePrefix(ctx, "g2")
}
