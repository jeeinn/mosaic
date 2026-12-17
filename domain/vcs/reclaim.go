package vcs

import "time"

// CloneDirInfo describes one run clone root on disk: storage/clones/<workspace>/<project>/<run>.
type CloneDirInfo struct {
	WorkspaceID  string
	ProjectID    string
	MissionRunID string
	Path         string
	ModTime      time.Time
	Bytes        int64
}

// CloneReclaimer is the Port for scanning and deleting run clone roots (ARCHITECTURE.md §7.3).
// It exists so application/ never builds paths or calls os.RemoveAll itself; the implementation
// lives in providers/vcs and is wired in services/services.go.
type CloneReclaimer interface {
	// ScanClones returns every run clone root under the storage root. Symlinks are skipped.
	ScanClones() ([]CloneDirInfo, error)
	// RemoveClone deletes one run clone root. It must reject paths that are not exactly
	// <root>/<workspace>/<project>/<run> and must never follow symlinks.
	RemoveClone(dir string) error
}
