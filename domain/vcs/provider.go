package vcs

import "context"

// DeployKey is a generated SSH key pair for one deploy credential. The private PEM never leaves
// the service layer unencrypted (SSOT: ARCHITECTURE.md §3.4).
type DeployKey struct {
	PublicKey   string
	PrivatePEM  string
	Fingerprint string
}

// PushOptions carries the reviewed change to write back on an ai/task-* branch.
type PushOptions struct {
	UnifiedDiff string
}

// RepoProvider is the minimum Port that application services need from a code host.
// The implementation lives in providers/vcs and is wired in services/services.go; application/
// must never import providers/** (ARCHITECTURE.md §3.2 / §3.4, ADR-012).
type RepoProvider interface {
	// IsSSHURL reports whether raw looks like git@host:path or ssh://git@host[:port]/path.
	IsSSHURL(raw string) bool
	// NormalizeSSHURL validates an SSH repo URL and returns its canonical form.
	NormalizeSSHURL(raw string) (string, error)
	// NormalizeHTTPSURL validates a credential-free HTTPS repo URL.
	NormalizeHTTPSURL(raw string) (string, error)
	// HostPort extracts host and port for diagnostics (best-effort).
	HostPort(raw string) (host string, port string)
	// GenerateDeployKey creates an OpenSSH-compatible ed25519 deploy key.
	GenerateDeployKey() (DeployKey, error)
	// Probe performs git ls-remote with the deploy private key.
	Probe(ctx context.Context, repoURL, privatePEM string) error
	// CloneSSH clones repoURL into dest via SSH and returns a bounded file listing.
	CloneSSH(ctx context.Context, repoURL, dest, privatePEM string) (listing string, err error)
	// CloneHTTPS clones a credential-free HTTPS repoURL into dest, optionally authenticating.
	CloneHTTPS(ctx context.Context, repoURL, dest, readToken string) (listing string, err error)
	// IsCloned reports whether dir already holds a git clone.
	IsCloned(dir string) bool
	// Push applies opts.UnifiedDiff on branchName and pushes it (no force, no overwrite).
	Push(ctx context.Context, repoDir, privatePEM, branchName string, opts PushOptions) error

	// RunDir returns the per-run clone root: storage/clones/<workspace>/<project>/<run>.
	RunDir(workspaceID, projectID, missionRunID string) string
	// RepoDir returns the per-repo clone dir under RunDir.
	RepoDir(workspaceID, projectID, missionRunID, repoID string) string
	// MarkPrimary records which repo is the sandbox/test cwd for a run.
	MarkPrimary(runDir, repoID string) error
}
