package evidences

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

type Storage struct {
	uploadDir string
}

func NewStorage(uploadDir string) *Storage {
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	return &Storage{uploadDir: uploadDir}
}

func (s *Storage) BaseDir() string {
	return s.uploadDir
}

func sanitizeUploadFilename(filename string) (string, string, error) {
	if filename == "" {
		return "", "", ErrInvalidFilename
	}
	for _, r := range filename {
		if r == 0 || r < 32 || r == 127 {
			return "", "", ErrInvalidFilename
		}
	}
	if strings.ContainsAny(filename, `/\`) {
		return "", "", ErrInvalidFilename
	}

	base := filepath.Base(filename)
	if base != filename || strings.HasPrefix(base, ".") || strings.Contains(base, "..") {
		return "", "", ErrInvalidFilename
	}

	ext := filepath.Ext(base)
	if ext == "" {
		return "", "", ErrInvalidFilename
	}
	sanitizedExt := strings.ToLower(strings.TrimPrefix(ext, "."))
	if !validStorageExtension(sanitizedExt) {
		return "", "", ErrInvalidFilename
	}

	return base, sanitizedExt, nil
}

func validStorageExtension(ext string) bool {
	if ext == "" || len(ext) > 8 {
		return false
	}
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func (s *Storage) Path(orgID, evidenceID uuid.UUID, ext string) (string, error) {
	if !validStorageExtension(ext) {
		return "", ErrInvalidFilename
	}
	orgDir := filepath.Clean(filepath.Join(s.uploadDir, orgID.String()))
	path := filepath.Clean(filepath.Join(orgDir, evidenceID.String()+"."+ext))
	if !strings.HasPrefix(path, orgDir+string(os.PathSeparator)) {
		return "", ErrInvalidFilename
	}
	return path, nil
}

func (s *Storage) Save(orgID, evidenceID uuid.UUID, ext string, src io.Reader) (string, error) {
	path, err := s.Path(orgID, evidenceID, ext)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.uploadDir, 0o700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(s.uploadDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	orgDir := orgID.String()
	if err := root.Mkdir(orgDir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	info, err := root.Lstat(orgDir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", ErrInvalidFilename
	}
	relativePath := filepath.Join(orgDir, evidenceID.String()+"."+ext)

	dst, err := root.OpenFile(relativePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}

	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		_ = root.Remove(relativePath)
		return "", fmt.Errorf("save evidence file: %w", copyErr)
	}
	if closeErr != nil {
		_ = root.Remove(relativePath)
		return "", fmt.Errorf("close evidence file: %w", closeErr)
	}

	return path, nil
}

// RemoveFile is idempotent and can only remove the canonical file for one
// evidence inside its organization's upload directory. Database paths are
// treated as untrusted input, including paths read from cleanup jobs.
func (s *Storage) RemoveFile(orgID, evidenceID uuid.UUID, storedPath string) error {
	ext := strings.TrimPrefix(filepath.Ext(storedPath), ".")
	expected, err := s.Path(orgID, evidenceID, ext)
	if err != nil {
		return err
	}
	expectedAbs, err := filepath.Abs(expected)
	if err != nil {
		return err
	}
	storedAbs, err := filepath.Abs(storedPath)
	if err != nil || expectedAbs != storedAbs {
		return ErrInvalidFilename
	}
	root, err := os.OpenRoot(s.uploadDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	orgDir := orgID.String()
	info, err := root.Lstat(orgDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidFilename
	}
	if err := root.Remove(filepath.Join(orgDir, filepath.Base(expected))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
