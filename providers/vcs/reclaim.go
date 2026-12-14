package vcs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	domvcs "mosaic/domain/vcs"
)

const clonesRoot = "storage/clones"

// Reclaimer implements domvcs.CloneReclaimer over storage/clones (ARCHITECTURE.md §7.3).
type Reclaimer struct {
	root string
}

// NewReclaimer builds the Port implementation; root defaults to storage/clones.
func NewReclaimer() Reclaimer { return Reclaimer{root: clonesRoot} }

// NewReclaimerAt is used by tests to point at a temp directory.
func NewReclaimerAt(root string) Reclaimer { return Reclaimer{root: root} }

// ScanClones walks exactly three levels: <root>/<workspace>/<project>/<run>.
// Anything deeper, shallower or symlinked is ignored so garbage never becomes a delete candidate.
func (r Reclaimer) ScanClones() ([]domvcs.CloneDirInfo, error) {
	entries, err := r.readDir(r.root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []domvcs.CloneDirInfo
	for _, ws := range entries {
		wsPath := filepath.Join(r.root, ws)
		projects, err := r.readDir(wsPath)
		if err != nil {
			continue
		}
		for _, prj := range projects {
			prjPath := filepath.Join(wsPath, prj)
			runs, err := r.readDir(prjPath)
			if err != nil {
				continue
			}
			for _, run := range runs {
				runPath := filepath.Join(prjPath, run)
				info, err := os.Lstat(runPath)
				if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
					continue
				}
				out = append(out, domvcs.CloneDirInfo{
					WorkspaceID:  ws,
					ProjectID:    prj,
					MissionRunID: run,
					Path:         runPath,
					ModTime:      info.ModTime().UTC(),
					Bytes:        dirSize(runPath),
				})
			}
		}
	}
	return out, nil
}

// RemoveClone deletes one run clone root after re-validating it sits exactly three levels under
// the root. Guards: absolute/relative traversal, symlink components, wrong depth.
func (r Reclaimer) RemoveClone(dir string) error {
	if err := r.validate(dir); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	} else if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refuse to remove symlink %s", dir)
	}
	return os.RemoveAll(dir)
}

func (r Reclaimer) validate(dir string) error {
	cleanRoot := filepath.Clean(r.root)
	clean := filepath.Clean(dir)
	if strings.Contains(clean, "..") {
		return fmt.Errorf("refuse to remove path with traversal: %s", dir)
	}
	rel, err := filepath.Rel(cleanRoot, clean)
	if err != nil {
		return err
	}
	if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("refuse to remove %s: outside clone root", dir)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 3 {
		return fmt.Errorf("refuse to remove %s: want <workspace>/<project>/<run>", dir)
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return fmt.Errorf("refuse to remove %s: invalid segment", dir)
		}
	}
	// Reject symlinked intermediate components (workspace/project could be links).
	for i := 1; i <= 2; i++ {
		comp := filepath.Join(append([]string{cleanRoot}, parts[:i]...)...)
		info, err := os.Lstat(comp)
		if err != nil {
			if os.IsNotExist(err) {
				return nil // nothing to delete
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refuse to remove %s: %s is a symlink", dir, comp)
		}
	}
	return nil
}

func (r Reclaimer) readDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		// DirEntry.IsDir follows no symlink for the entry itself, but check the mode explicitly.
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		out = append(out, e.Name())
	}
	return out, nil
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// compile-time assertion
var _ domvcs.CloneReclaimer = Reclaimer{}
var _ = time.Time{}
