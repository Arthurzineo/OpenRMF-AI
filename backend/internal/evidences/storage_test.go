package evidences

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSanitizeUploadFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		wantName string
		wantExt  string
		wantErr  error
	}{
		{name: "path traversal rejected", filename: "../../etc/passwd", wantErr: ErrInvalidFilename},
		{name: "null byte rejected", filename: "foo\x00bar.pdf", wantErr: ErrInvalidFilename},
		{name: "dotfile rejected", filename: ".hidden.pdf", wantErr: ErrInvalidFilename},
		{name: "slash rejected", filename: "foo/bar.pdf", wantErr: ErrInvalidFilename},
		{name: "backslash rejected", filename: `foo\bar.pdf`, wantErr: ErrInvalidFilename},
		{name: "control char rejected", filename: "foo\nbar.pdf", wantErr: ErrInvalidFilename},
		{name: "dot dot basename rejected", filename: "foo..bar.pdf", wantErr: ErrInvalidFilename},
		{name: "empty extension rejected", filename: "valid", wantErr: ErrInvalidFilename},
		{name: "valid pdf accepted", filename: "valid.pdf", wantName: "valid.pdf", wantExt: "pdf"},
		{name: "uppercase extension lowercased", filename: "valid.PDF", wantName: "valid.PDF", wantExt: "pdf"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotName, gotExt, err := sanitizeUploadFilename(tt.filename)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("sanitizeUploadFilename() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("sanitizeUploadFilename() error = %v", err)
			}
			if gotName != tt.wantName || gotExt != tt.wantExt {
				t.Fatalf("sanitizeUploadFilename() = (%q, %q), want (%q, %q)", gotName, gotExt, tt.wantName, tt.wantExt)
			}
		})
	}
}

func TestStorageSaveUsesEvidenceIDFilenameInsideOrgDir(t *testing.T) {
	storage := NewStorage(t.TempDir())
	orgID := uuid.New()
	evidenceID := uuid.New()

	path, err := storage.Save(orgID, evidenceID, "pdf", strings.NewReader("%PDF-1.7\n"))
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	wantName := evidenceID.String() + ".pdf"
	if filepath.Base(path) != wantName {
		t.Fatalf("Save() filename = %q, want %q", filepath.Base(path), wantName)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("saved file stat error = %v", err)
	}
}

func TestStoragePathRejectsFinalPathEscape(t *testing.T) {
	storage := NewStorage(t.TempDir())

	_, err := storage.Save(uuid.New(), uuid.New(), `pdf\..\escape`, strings.NewReader("payload"))
	if !errors.Is(err, ErrInvalidFilename) {
		t.Fatalf("Save() error = %v, want %v", err, ErrInvalidFilename)
	}
}

func TestStorageSaveNeverOverwritesExistingEvidence(t *testing.T) {
	storage := NewStorage(t.TempDir())
	orgID, evidenceID := uuid.New(), uuid.New()
	path, err := storage.Save(orgID, evidenceID, "txt", strings.NewReader("original"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Save(orgID, evidenceID, "txt", strings.NewReader("replacement")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second Save() error = %v, want os.ErrExist", err)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "original" {
		t.Fatalf("existing evidence changed: content=%q err=%v", content, err)
	}
}

func TestStorageSaveUsesPrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not meaningful on Windows")
	}
	storage := NewStorage(t.TempDir())
	path, err := storage.Save(uuid.New(), uuid.New(), "txt", strings.NewReader("private"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		want os.FileMode
	}{
		{filepath.Dir(path), 0o700},
		{path, 0o600},
	} {
		info, err := os.Stat(test.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != test.want {
			t.Errorf("%s permissions = %#o, want %#o", test.path, got, test.want)
		}
	}
}

func TestStorageRemoveFileRejectsWrongTenantOrEvidenceAndIsIdempotent(t *testing.T) {
	storage := NewStorage(t.TempDir())
	orgID, evidenceID := uuid.New(), uuid.New()
	path, err := storage.Save(orgID, evidenceID, "txt", strings.NewReader("private"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		orgID      uuid.UUID
		evidenceID uuid.UUID
	}{
		{"other tenant", uuid.New(), evidenceID},
		{"other evidence", orgID, uuid.New()},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := storage.RemoveFile(test.orgID, test.evidenceID, path); !errors.Is(err, ErrInvalidFilename) {
				t.Fatalf("RemoveFile() error = %v, want ErrInvalidFilename", err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("unauthorized path removed: %v", err)
			}
		})
	}
	if err := storage.RemoveFile(orgID, evidenceID, path); err != nil {
		t.Fatalf("RemoveFile() error = %v", err)
	}
	if err := storage.RemoveFile(orgID, evidenceID, path); err != nil {
		t.Fatalf("idempotent RemoveFile() error = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed file stat = %v, want not exist", err)
	}
}

func TestStorageSaveRejectsSymlinkedOrganizationDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	orgID, evidenceID := uuid.New(), uuid.New()
	if err := os.Symlink(outside, filepath.Join(root, orgID.String())); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	storage := NewStorage(root)
	if _, err := storage.Save(orgID, evidenceID, "txt", strings.NewReader("private")); err == nil {
		t.Fatal("Save followed organization symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, evidenceID.String()+".txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Save wrote outside upload root: %v", err)
	}
}
