package vcs

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"mosaic/domain/shared"
)

var (
	sshSCPStyle = regexp.MustCompile(`^git@([^:]+):(.+)$`)
	branchOK    = regexp.MustCompile(`^ai/task-[A-Za-z0-9._/-]+$`)
)

// SSHKeyPair is a freshly generated deploy key (private PEM never leaves the service layer unencrypted).
type SSHKeyPair struct {
	PublicKey   string
	PrivatePEM  string
	Fingerprint string
}

// GenerateEd25519DeployKey creates an OpenSSH-compatible ed25519 key pair.
func GenerateEd25519DeployKey() (SSHKeyPair, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return SSHKeyPair{}, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return SSHKeyPair{}, err
	}
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	privPEM, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return SSHKeyPair{}, err
	}
	return SSHKeyPair{
		PublicKey:   pubLine,
		PrivatePEM:  string(pem.EncodeToMemory(privPEM)),
		Fingerprint: ssh.FingerprintSHA256(sshPub),
	}, nil
}

// ValidateSSHRepoURL accepts git@host:path or ssh://git@host[:port]/path (private IP allowed).
func ValidateSSHRepoURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\n") {
		return "", fmt.Errorf("%w: repository must be an SSH git URL", shared.ErrInvalidArgument)
	}
	if strings.Contains(raw, "@") && strings.Contains(raw, "://") && !strings.HasPrefix(strings.ToLower(raw), "ssh://") {
		return "", fmt.Errorf("%w: repository must be an SSH git URL", shared.ErrInvalidArgument)
	}
	if m := sshSCPStyle.FindStringSubmatch(raw); m != nil {
		host, path := m[1], m[2]
		if host == "" || path == "" || strings.Contains(path, "..") {
			return "", fmt.Errorf("%w: invalid SSH repository path", shared.ErrInvalidArgument)
		}
		return raw, nil
	}
	if strings.HasPrefix(strings.ToLower(raw), "ssh://") {
		u := strings.TrimPrefix(raw, "ssh://")
		u = strings.TrimPrefix(u, "SSH://")
		// git@host:port/path or git@host/path
		if !strings.HasPrefix(u, "git@") {
			return "", fmt.Errorf("%w: SSH URL user must be git", shared.ErrInvalidArgument)
		}
		rest := strings.TrimPrefix(u, "git@")
		if rest == "" || !strings.Contains(rest, "/") {
			return "", fmt.Errorf("%w: invalid ssh:// repository URL", shared.ErrInvalidArgument)
		}
		return raw, nil
	}
	return "", fmt.Errorf("%w: repository must be git@host:path or ssh://git@host/path", shared.ErrInvalidArgument)
}

// IsSSHRepoURL reports whether cloneURL looks like SSH form.
func IsSSHRepoURL(raw string) bool {
	_, err := ValidateSSHRepoURL(raw)
	return err == nil
}

// ValidatePushBranch enforces ai/task-* branch names.
func ValidatePushBranch(branch string) error {
	branch = strings.TrimSpace(branch)
	if !branchOK.MatchString(branch) || strings.Contains(branch, "..") {
		return fmt.Errorf("%w: push branch must match ai/task-*", shared.ErrInvalidArgument)
	}
	return nil
}

func withSSHIdentity(ctx context.Context, privatePEM string, fn func(sshCmd string) error) error {
	dir, err := os.MkdirTemp("", "mosaic-ssh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	keyPath := filepath.Join(dir, "id_ed25519")
	// OpenSSH (esp. Windows) rejects PEM without a trailing newline ("error in libcrypto").
	if !strings.HasSuffix(privatePEM, "\n") {
		privatePEM += "\n"
	}
	if err := os.WriteFile(keyPath, []byte(privatePEM), 0o600); err != nil {
		return err
	}
	return fn(buildSSHCommand(keyPath))
}

func shellQuote(path string) string {
	path = strings.ReplaceAll(path, `\`, `/`)
	return `"` + strings.ReplaceAll(path, `"`, `\"`) + `"`
}

// buildSSHCommand assembles the GIT_SSH_COMMAND used for every deploy-key
// operation. -F none ignores ~/.ssh/config so a broken user config cannot break
// clone/probe; IdentitiesOnly avoids leaking ssh-agent keys; accept-new is TOFU for
// self-hosted IPs. Forward slashes avoid Windows backslash-escape mangling.
func buildSSHCommand(keyPath string) string {
	return fmt.Sprintf("ssh -F none -i %s -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new -o BatchMode=yes",
		shellQuote(keyPath))
}

// ProbeSSH runs git ls-remote with the deploy private key.
func ProbeSSH(ctx context.Context, repoURL, privatePEM string) error {
	repoURL, err := ValidateSSHRepoURL(repoURL)
	if err != nil {
		return err
	}
	return withSSHIdentity(ctx, privatePEM, func(sshCmd string) error {
		probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(probeCtx, "git", "ls-remote", "--heads", "--", repoURL)
		cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND="+sshCmd, "GIT_TERMINAL_PROMPT=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: ssh probe failed: %s", shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(out)), ""))
		}
		return nil
	})
}

// EnsureCloneSSH clones via SSH into dest and returns a bounded file listing.
func EnsureCloneSSH(ctx context.Context, repoURL, dest, privatePEM string) (string, error) {
	repoURL, err := ValidateSSHRepoURL(repoURL)
	if err != nil {
		return "", err
	}
	dest = filepath.Clean(dest)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	var listing string
	err = withSSHIdentity(ctx, privatePEM, func(sshCmd string) error {
		cloneCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if _, err := os.Stat(filepath.Join(dest, ".git")); err != nil {
			_ = os.RemoveAll(dest)
			cmd := exec.CommandContext(cloneCtx, "git",
				"-c", "credential.helper=",
				"clone", "--depth", "1", "--quiet", "--no-tags", "--", repoURL, dest)
			cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND="+sshCmd, "GIT_TERMINAL_PROMPT=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				msg := strings.TrimSpace(string(out))
				if msg == "" {
					msg = err.Error()
				}
				return fmt.Errorf("%w: ssh clone failed: %s", shared.ErrInvalidArgument, RedactSecrets(msg, ""))
			}
		}
		listCmd := exec.CommandContext(cloneCtx, "git", "-C", dest, "ls-tree", "-r", "--name-only", "HEAD")
		out, err := listCmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: ssh clone has no tree: %s", shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(out)), ""))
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
			return fmt.Errorf("%w: ssh clone is empty", shared.ErrInvalidArgument)
		}
		listing = strings.Join(lines, "\n")
		return nil
	})
	return listing, err
}

// PushBranchOpts controls apply + push semantics for ai/task-* write-back.
type PushBranchOpts struct {
	// UnifiedDiff is optional patch text (may include a prose preamble before "diff --git").
	UnifiedDiff string
}

// PushBranch creates branchName, optionally applies a unified diff, commits non-empty changes, and pushes.
// Refuses if the remote branch already exists (no overwrite / no force).
func PushBranch(ctx context.Context, repoDir, privatePEM, branchName string, opts PushBranchOpts) error {
	if err := ValidatePushBranch(branchName); err != nil {
		return err
	}
	repoDir = filepath.Clean(repoDir)
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
		return fmt.Errorf("%w: local clone missing for push", shared.ErrInvalidArgument)
	}
	diff := extractUnifiedDiff(opts.UnifiedDiff)
	if strings.TrimSpace(diff) == "" {
		return fmt.Errorf("%w: no change.patch / unified diff to apply before push", shared.ErrInvalidArgument)
	}
	return withSSHIdentity(ctx, privatePEM, func(sshCmd string) error {
		pushCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		env := append(os.Environ(), "GIT_SSH_COMMAND="+sshCmd, "GIT_TERMINAL_PROMPT=0")
		runOut := func(args ...string) ([]byte, error) {
			cmd := exec.CommandContext(pushCtx, "git", append([]string{"-C", repoDir}, args...)...)
			cmd.Env = env
			return cmd.CombinedOutput()
		}
		run := func(args ...string) error {
			out, err := runOut(args...)
			if err != nil {
				return fmt.Errorf("%w: git %v failed: %s", shared.ErrInvalidArgument, args, RedactSecrets(strings.TrimSpace(string(out)), ""))
			}
			return nil
		}
		_ = run("config", "user.email", "mosaic-bot@localhost")
		_ = run("config", "user.name", "mosaic-bot")

		// Refuse overwrite of an existing remote ai/task-* branch.
		if out, err := runOut("ls-remote", "--heads", "origin", branchName); err == nil {
			if strings.Contains(string(out), "refs/heads/"+branchName) {
				return fmt.Errorf("%w: remote branch %s already exists", shared.ErrStateConflict, branchName)
			}
		}

		if err := run("checkout", "-B", branchName); err != nil {
			return err
		}
		tmp, err := os.CreateTemp("", "mosaic-push-*.patch")
		if err != nil {
			return err
		}
		patchPath := tmp.Name()
		defer os.Remove(patchPath)
		if _, err := tmp.WriteString(diff); err != nil {
			_ = tmp.Close()
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		if out, err := runOut("apply", "--check", patchPath); err != nil {
			return fmt.Errorf("%w: change.patch failed git apply --check: %s", shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(out)), ""))
		}
		// --index stages only paths touched by the patch (path whitelist via apply).
		if out, err := runOut("apply", "--index", patchPath); err != nil {
			return fmt.Errorf("%w: change.patch failed git apply: %s", shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(out)), ""))
		}
		out, err := runOut("commit", "-m", "mosaic: "+branchName)
		if err != nil {
			msg := strings.ToLower(RedactSecrets(strings.TrimSpace(string(out)), ""))
			if strings.Contains(msg, "nothing to commit") || strings.Contains(msg, "no changes added") {
				return fmt.Errorf("%w: no file changes after applying change.patch", shared.ErrInvalidArgument)
			}
			return fmt.Errorf("%w: git commit failed: %s", shared.ErrInvalidArgument, msg)
		}
		return run("push", "-u", "origin", branchName)
	})
}

func extractUnifiedDiff(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	var body string
	switch {
	case strings.Contains(raw, "diff --git "):
		body = raw[strings.Index(raw, "diff --git "):]
	case strings.Contains(raw, "--- "):
		body = raw[strings.Index(raw, "--- "):]
	default:
		body = raw
	}
	// TrimSpace would strip the trailing newline git apply requires (corrupt patch).
	body = strings.TrimLeft(body, " \t\r\n")
	body = strings.TrimRight(body, " \t")
	if body == "" {
		return ""
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body
}

// SSHHostPort extracts host (and optional port hint) for diagnostics; best-effort.
func SSHHostPort(raw string) (host string, port string) {
	raw = strings.TrimSpace(raw)
	if m := sshSCPStyle.FindStringSubmatch(raw); m != nil {
		return m[1], "22"
	}
	if strings.HasPrefix(strings.ToLower(raw), "ssh://") {
		u := strings.TrimPrefix(strings.TrimPrefix(raw, "ssh://"), "SSH://")
		u = strings.TrimPrefix(u, "git@")
		hostPart, _, _ := strings.Cut(u, "/")
		if h, p, err := net.SplitHostPort(hostPart); err == nil {
			return h, p
		}
		return hostPart, "22"
	}
	return "", ""
}
