package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/storage"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

func fileStore(t *testing.T) (*storage.GoCloudBlobAdapter, string) {
	t.Helper()
	dir := t.TempDir()
	conn := "file:///" + filepath.ToSlash(dir)
	s, err := storage.Open(context.Background(), conn, ".data")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, filepath.Join(dir, ".data")
}

func TestBlobLifecycle(t *testing.T) {
	ctx := context.Background()
	for name, s := range map[string]*storage.GoCloudBlobAdapter{"file": first(fileStore(t)), "mem": storage.NewMemory(ctx)} {
		t.Run(name, func(t *testing.T) {
			key := "g1/documents/abc"
			if err := s.Put(ctx, key, strings.NewReader("hello"), "text/plain"); err != nil {
				t.Fatal(err)
			}
			if ok, _ := s.Exists(ctx, key); !ok {
				t.Fatal("blob must exist")
			}
			r, err := s.Get(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(r)
			_ = r.Close()
			if string(b) != "hello" {
				t.Fatalf("content %q", b)
			}
			_ = s.Put(ctx, "g1/exports/x.zip", strings.NewReader("z"), "application/zip")
			_ = s.Put(ctx, "g2/documents/abc", strings.NewReader("other"), "")
			if err := s.DeletePrefix(ctx, "g1"); err != nil {
				t.Fatal(err)
			}
			if ok, _ := s.Exists(ctx, key); ok {
				t.Fatal("prefix delete")
			}
			if ok, _ := s.Exists(ctx, "g2/documents/abc"); !ok {
				t.Fatal("other collections are untouched")
			}
			if _, err := s.Get(ctx, key); !errors.Is(err, domain.ErrNotFound) {
				t.Fatalf("missing blob: %v", err)
			}
			if err := s.Delete(ctx, key); err != nil {
				t.Fatal("deleting a missing blob is not an error")
			}
		})
	}
}

func first[A, B any](a A, _ B) A { return a }

func TestFileStoreStaysInsideItsDirectory(t *testing.T) {
	s, dir := fileStore(t)
	ctx := context.Background()
	if err := s.Put(ctx, "g/documents/h", strings.NewReader("x"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "g", "documents", "h")); err != nil {
		t.Fatalf("blob stored under the prefix directory: %v", err)
	}
	for _, key := range []string{"", "/abs", "../escape", "g/../../escape", `g\..\x`, "g//x", "g/./x", "g/\x00x", "g/\nx"} {
		if err := s.Put(ctx, key, strings.NewReader("x"), ""); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("key %q must be rejected, got %v", key, err)
		}
	}
}

func TestBlake3(t *testing.T) {
	// Vector oficial de BLAKE3 para la entrada vacía.
	h, n, err := storage.Blake3Hasher{}.Hash(bytes.NewReader(nil))
	if err != nil || n != 0 || h != "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262" {
		t.Fatalf("blake3(\"\") = %s", h)
	}
	a, _, _ := storage.Blake3Hasher{}.Hash(strings.NewReader("a"))
	if len(a) != 64 || a == h {
		t.Fatal("64 hex chars, content dependent")
	}
}

func TestSpooler(t *testing.T) {
	sp := storage.TempSpooler{Dir: t.TempDir()}
	f, err := sp.Spool(strings.NewReader("\x89PNG\r\n\x1a\n rest"), 100)
	if err != nil {
		t.Fatal(err)
	}
	if f.Size() != 13 || f.Sniff() != "image/png" {
		t.Fatalf("size %d sniff %s", f.Size(), f.Sniff())
	}
	b, _ := io.ReadAll(f)
	if len(b) != 13 {
		t.Fatal("spooled file is readable from the start")
	}
	_ = f.Close()
	if _, err := sp.Spool(strings.NewReader(strings.Repeat("x", 101)), 100); !errors.Is(err, out.ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
	entries, _ := os.ReadDir(sp.Dir)
	if len(entries) != 0 {
		t.Fatalf("temporary files left behind: %d", len(entries))
	}
}
