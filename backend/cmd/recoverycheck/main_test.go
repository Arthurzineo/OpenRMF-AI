package main

import (
	"bytes"
	"github.com/google/uuid"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoredAttachment(t *testing.T) {
	org, id := uuid.New(), uuid.New()
	digest := func(dir, content string) []byte {
		t.Helper()
		path := filepath.Join(dir, org.String(), id.String()+".txt")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		if _, err = fileDigest(root, dir, uuid.New(), id, path, 4); err == nil {
			t.Fatal("wrong tenant accepted")
		}
		if _, err = fileDigest(root, dir, org, id, path, 5); err == nil {
			t.Fatal("size mismatch accepted")
		}
		d, err := fileDigest(root, dir, org, id, path, 4)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	original := digest(t.TempDir(), "test")
	if !bytes.Equal(original, digest(t.TempDir(), "test")) || bytes.Equal(original, digest(t.TempDir(), "edit")) {
		t.Fatal("digest mismatch")
	}
}
