package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	domrt "mosaic/domain/runtime"
)

// LocalStorageAdapter persists artifacts under a tenant-isolated root directory while streaming SHA-256
// (SSOT: ARCHITECTURE.md §6.2).
type LocalStorageAdapter struct {
	RootDir string
}

var _ domrt.ArtifactStorage = (*LocalStorageAdapter)(nil)

func NewLocalStorage(rootDir string) *LocalStorageAdapter {
	if rootDir == "" {
		rootDir = filepath.Join("storage", "artifacts")
	}
	return &LocalStorageAdapter{RootDir: rootDir}
}

func (s *LocalStorageAdapter) resolve(key string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(strings.TrimLeft(key, "/")))
	if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("storage: invalid relative key %q", key)
	}
	absRoot, err := filepath.Abs(s.RootDir)
	if err != nil {
		return "", err
	}
	full := filepath.Join(absRoot, clean)
	if !strings.HasPrefix(full, absRoot+string(filepath.Separator)) {
		return "", fmt.Errorf("storage: path escapes root: %q", key)
	}
	return full, nil
}

func (s *LocalStorageAdapter) Put(ctx context.Context, key string, data io.Reader) (string, int64, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	full, err := s.resolve(key)
	if err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", 0, err
	}
	f, err := os.Create(full)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hasher), data)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), n, nil
}

func (s *LocalStorageAdapter) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	full, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

func (s *LocalStorageAdapter) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := s.resolve(key)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
