package vcs

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
)

// GitReadOnly is the only VCSProvider. It clones and lists files.
// Credentials (if any) are ephemeral process args only — never mission snapshots.
type GitReadOnly struct{}

func (GitReadOnly) Name() string { return "git" }

func (GitReadOnly) ReadOnlyListing(ctx context.Context, goal string) (string, error) {
	return ReadOnlyListing(ctx, goal)
}

var _ domrt.VCSProvider = GitReadOnly{}

// CloneDir returns the durable per-run read-only clone root used by develop + sandbox.test.run.
// Individual repos live under RepoCloneDir; PrimaryCloneDir resolves the primary workdir.
func CloneDir(workspaceID, projectID, missionRunID string) string {
	return filepath.Join("storage", "clones", workspaceID, projectID, missionRunID)
}

// RepoCloneDir is the per-repo subdirectory under a run clone root.
func RepoCloneDir(workspaceID, projectID, missionRunID, repoID string) string {
	return filepath.Join(CloneDir(workspaceID, projectID, missionRunID), repoID)
}

const primaryMarker = ".primary"

// WritePrimaryMarker records which repo id is the sandbox/test cwd for this run.
func WritePrimaryMarker(runCloneRoot, repoID string) error {
	runCloneRoot = filepath.Clean(runCloneRoot)
	if err := os.MkdirAll(runCloneRoot, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(runCloneRoot, primaryMarker), []byte(strings.TrimSpace(repoID)), 0o644)
}

// PrimaryCloneDir returns the primary repo clone path (sandbox.test.run cwd).
// Falls back to the run root when no marker is present (non-development runs).
func PrimaryCloneDir(workspaceID, projectID, missionRunID string) string {
	root := CloneDir(workspaceID, projectID, missionRunID)
	b, err := os.ReadFile(filepath.Join(root, primaryMarker))
	if err != nil {
		return root
	}
	id := strings.TrimSpace(string(b))
	if id == "" {
		return root
	}
	return filepath.Join(root, id)
}

// ReadOnlyListing clones into a temp directory, lists files, then deletes the clone.
func ReadOnlyListing(ctx context.Context, goal string) (string, error) {
	dest, err := os.MkdirTemp("", "mosaic-clone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dest)
	return EnsureClone(ctx, goal, dest, "")
}

// EnsureClone clones an https repository (file:// when MOSAIC_ALLOW_FILE_GIT=1)
// into dest if needed and returns a bounded file listing.
// readToken is an optional HTTPS personal/deploy read-only token; it must never be logged.
func EnsureClone(ctx context.Context, goal, dest, readToken string) (string, error) {
	repo, err := RepoURLFromGoal(goal)
	if err != nil {
		return "", err
	}
	return EnsureCloneURL(ctx, repo, dest, readToken)
}

// EnsureCloneURL clones a credential-free repository URL into dest and returns a bounded listing.
func EnsureCloneURL(ctx context.Context, repoURL, dest, readToken string) (string, error) {
	repo, err := ValidatePublicRepoURL(repoURL)
	if err != nil {
		return "", err
	}
	cloneURL := repo
	if token := strings.TrimSpace(readToken); token != "" {
		cloneURL, err = AuthenticatedHTTPSURL(repo, token)
		if err != nil {
			return "", err
		}
	}
	dest = filepath.Clean(dest)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}

	cloneCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	if _, err := os.Stat(filepath.Join(dest, ".git")); err != nil {
		_ = os.RemoveAll(dest)
		cmd := exec.CommandContext(cloneCtx, "git",
			"-c", "credential.helper=",
			"-c", "protocol.file.allow=always",
			"clone", "--depth", "1", "--quiet", "--no-tags", "--", cloneURL, dest)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return "", fmt.Errorf("%w: read-only clone failed: %s", shared.ErrInvalidArgument, RedactSecrets(msg, readToken))
		}
		// Never leave token in .git/config (audit P1-4). Historical HTTPS path only.
		if strings.TrimSpace(readToken) != "" {
			scrub := exec.CommandContext(cloneCtx, "git", "-C", dest, "remote", "set-url", "origin", repo)
			scrub.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
			if out, scrubErr := scrub.CombinedOutput(); scrubErr != nil {
				_ = os.RemoveAll(dest)
				return "", fmt.Errorf("%w: scrub credential from remote failed: %s", shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(out)), readToken))
			}
		}
	}

	listCmd := exec.CommandContext(cloneCtx, "git", "-C", dest, "ls-tree", "-r", "--name-only", "HEAD")
	out, err := listCmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: read-only clone has no tree: %s", shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(out)), readToken))
	}
	var lines []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lines = append(lines, line)
		if len(lines) == 40 {
			break
		}
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("%w: read-only clone is empty", shared.ErrInvalidArgument)
	}
	return strings.Join(lines, "\n"), nil
}

// RepoURLFromGoal extracts the `repo: ` line from a mission goal.
func RepoURLFromGoal(goal string) (string, error) {
	for _, line := range strings.Split(goal, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "repo: "); ok && strings.TrimSpace(rest) != "" {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("%w: development mission missing repository URL", shared.ErrInvalidArgument)
}

// AuthenticatedHTTPSURL injects a read-only token into an https URL for ephemeral git clone.
// Stored clone_url must remain credential-free (ValidatePublicRepoURL).
func AuthenticatedHTTPSURL(raw, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("%w: invalid repository URL for authenticated clone", shared.ErrInvalidArgument)
	}
	if strings.ToLower(u.Scheme) != "https" {
		return "", fmt.Errorf("%w: authenticated clone requires https", shared.ErrInvalidArgument)
	}
	u.User = url.UserPassword("x-access-token", token)
	return u.String(), nil
}

// RedactSecrets strips known token material from error strings.
func RedactSecrets(msg, token string) string {
	msg = strings.TrimSpace(msg)
	if token = strings.TrimSpace(token); token != "" {
		msg = strings.ReplaceAll(msg, token, "***")
		msg = strings.ReplaceAll(msg, url.QueryEscape(token), "***")
	}
	// Strip userinfo if git echoed an authenticated URL.
	if i := strings.Index(msg, "://"); i >= 0 {
		rest := msg[i+3:]
		if at := strings.Index(rest, "@"); at > 0 && !strings.Contains(rest[:at], " ") {
			msg = msg[:i+3] + "***@" + rest[at+1:]
		}
	}
	return msg
}

func ValidatePublicRepoURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "\n") || strings.ContainsAny(raw, " \t") {
		return "", fmt.Errorf("%w: repository must be a public https URL", shared.ErrInvalidArgument)
	}
	if strings.Contains(raw, "@") && !strings.HasPrefix(raw, "file:") {
		return "", fmt.Errorf("%w: repository URL must not contain credentials", shared.ErrInvalidArgument)
	}
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok || rest == "" {
		return "", fmt.Errorf("%w: repository must be a public https URL", shared.ErrInvalidArgument)
	}
	switch strings.ToLower(scheme) {
	case "file":
		if os.Getenv("MOSAIC_ALLOW_FILE_GIT") != "1" {
			return "", fmt.Errorf("%w: only public https repositories are allowed", shared.ErrInvalidArgument)
		}
		return raw, nil
	case "https":
		host := rest
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		if h, _, found := strings.Cut(host, ":"); found {
			host = h
		}
		if host == "" {
			return "", fmt.Errorf("%w: repository must be a public https URL", shared.ErrInvalidArgument)
		}
		if err := rejectPrivateHost(host); err != nil {
			return "", err
		}
		return raw, nil
	default:
		return "", fmt.Errorf("%w: repository must be a public https URL", shared.ErrInvalidArgument)
	}
}

func rejectPrivateHost(host string) error {
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		resolved, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(resolved) == 0 {
			return fmt.Errorf("%w: repository host could not be resolved", shared.ErrInvalidArgument)
		}
		ips = ips[:0]
		for _, addr := range resolved {
			ips = append(ips, addr.IP)
		}
	}
	for _, ip := range ips {
		if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("%w: repository host is not public", shared.ErrInvalidArgument)
		}
	}
	return nil
}
