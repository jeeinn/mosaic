package vcs

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
)

// GitReadOnly is the only VCSProvider. It clones and lists files, then deletes the clone.
// shortcut: no credentials, no submodules, no push; read-only tokens stay out of mission snapshots.
type GitReadOnly struct{}

func (GitReadOnly) Name() string { return "git" }

func (GitReadOnly) ReadOnlyListing(ctx context.Context, goal string) (string, error) {
	return ReadOnlyListing(ctx, goal)
}

var _ domrt.VCSProvider = GitReadOnly{}

// CloneDir returns the durable per-run read-only clone path used by develop + sandbox.test.run.
func CloneDir(workspaceID, projectID, missionRunID string) string {
	return filepath.Join("storage", "clones", workspaceID, projectID, missionRunID)
}

// ReadOnlyListing clones into a temp directory, lists files, then deletes the clone.
func ReadOnlyListing(ctx context.Context, goal string) (string, error) {
	dest, err := os.MkdirTemp("", "mosaic-clone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dest)
	return EnsureClone(ctx, goal, dest)
}

// EnsureClone clones a public https repository (file:// when MOSAIC_ALLOW_FILE_GIT=1)
// into dest if needed and returns a bounded file listing. The clone is kept for sandbox.test.run.
func EnsureClone(ctx context.Context, goal, dest string) (string, error) {
	repo, err := repoURLFromGoal(goal)
	if err != nil {
		return "", err
	}
	repo, err = ValidatePublicRepoURL(repo)
	if err != nil {
		return "", err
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
			"clone", "--depth", "1", "--quiet", "--no-tags", "--", repo, dest)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return "", fmt.Errorf("%w: read-only clone failed: %s", shared.ErrInvalidArgument, msg)
		}
	}

	listCmd := exec.CommandContext(cloneCtx, "git", "-C", dest, "ls-tree", "-r", "--name-only", "HEAD")
	out, err := listCmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: read-only clone has no tree: %s", shared.ErrInvalidArgument, strings.TrimSpace(string(out)))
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

func repoURLFromGoal(goal string) (string, error) {
	for _, line := range strings.Split(goal, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "repo: "); ok && strings.TrimSpace(rest) != "" {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("%w: development mission missing repository URL", shared.ErrInvalidArgument)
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
