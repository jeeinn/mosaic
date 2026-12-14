package vcs

import (
	"context"
	"os"
	"path/filepath"

	domvcs "mosaic/domain/vcs"
)

// Provider adapts the package-level VCS helpers to domain/vcs.RepoProvider so application
// services depend on the Port instead of this package (ARCHITECTURE.md §3.4, ADR-012).
type Provider struct{}

// NewProvider returns the Port implementation wired in services/services.go.
func NewProvider() Provider { return Provider{} }

func (Provider) IsSSHURL(raw string) bool { return IsSSHRepoURL(raw) }

func (Provider) NormalizeSSHURL(raw string) (string, error) { return ValidateSSHRepoURL(raw) }

func (Provider) NormalizeHTTPSURL(raw string) (string, error) { return ValidatePublicRepoURL(raw) }

func (Provider) HostPort(raw string) (string, string) { return SSHHostPort(raw) }

func (Provider) GenerateDeployKey() (domvcs.DeployKey, error) {
	pair, err := GenerateEd25519DeployKey()
	if err != nil {
		return domvcs.DeployKey{}, err
	}
	return domvcs.DeployKey{PublicKey: pair.PublicKey, PrivatePEM: pair.PrivatePEM, Fingerprint: pair.Fingerprint}, nil
}

func (Provider) Probe(ctx context.Context, repoURL, privatePEM string) error {
	return ProbeSSH(ctx, repoURL, privatePEM)
}

func (Provider) CloneSSH(ctx context.Context, repoURL, dest, privatePEM string) (string, error) {
	return EnsureCloneSSH(ctx, repoURL, dest, privatePEM)
}

func (Provider) CloneHTTPS(ctx context.Context, repoURL, dest, readToken string) (string, error) {
	return EnsureCloneURL(ctx, repoURL, dest, readToken)
}

func (Provider) IsCloned(dir string) bool {
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func (Provider) Push(ctx context.Context, repoDir, privatePEM, branchName string, opts domvcs.PushOptions) error {
	return PushBranch(ctx, repoDir, privatePEM, branchName, PushBranchOpts{UnifiedDiff: opts.UnifiedDiff})
}

func (Provider) RunDir(workspaceID, projectID, missionRunID string) string {
	return CloneDir(workspaceID, projectID, missionRunID)
}

func (Provider) RepoDir(workspaceID, projectID, missionRunID, repoID string) string {
	return RepoCloneDir(workspaceID, projectID, missionRunID, repoID)
}

func (Provider) MarkPrimary(runDir, repoID string) error { return WritePrimaryMarker(runDir, repoID) }
