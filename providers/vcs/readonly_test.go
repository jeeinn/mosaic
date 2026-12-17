package vcs

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectNonPublicRepoURL(t *testing.T) {
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "")
	for _, raw := range []string{
		"file:///tmp/repo",
		"https://user:token@github.com/acme/repo.git",
		"https://127.0.0.1/repo.git",
		"http://github.com/acme/repo.git",
		"git@github.com:acme/repo.git",
	} {
		if _, err := ValidatePublicRepoURL(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestAuthenticatedHTTPSURLInjectsToken(t *testing.T) {
	got, err := AuthenticatedHTTPSURL("https://github.com/acme/repo.git", "ghp_secret_token")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.User == nil || u.User.Username() != "x-access-token" {
		t.Fatalf("user %v", u.User)
	}
	pass, ok := u.User.Password()
	if !ok || pass != "ghp_secret_token" {
		t.Fatalf("password %q ok=%v", pass, ok)
	}
	if strings.Contains(got, "ghp_secret_token") && !strings.Contains(got, "@github.com") {
		t.Fatalf("unexpected url %q", got)
	}
	// Stored clone_url must stay credential-free.
	if _, err := ValidatePublicRepoURL(got); err == nil {
		t.Fatal("authenticated url must not pass ValidatePublicRepoURL")
	}
}

func TestRedactSecretsStripsTokenAndUserinfo(t *testing.T) {
	msg := RedactSecrets("fatal: https://x-access-token:ghp_secret_token@github.com/acme/repo.git failed ghp_secret_token", "ghp_secret_token")
	if strings.Contains(msg, "ghp_secret_token") {
		t.Fatalf("token leaked: %q", msg)
	}
	if !strings.Contains(msg, "***") {
		t.Fatalf("expected redaction: %q", msg)
	}
}

func TestTestingAllowsFileRepoURL(t *testing.T) {
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	got, err := ValidatePublicRepoURL("file:///tmp/repo")
	if err != nil || got != "file:///tmp/repo" {
		t.Fatalf("file url in testing: %v %q", err, got)
	}
}

func TestReadOnlyListingListsCommittedFile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal("git is required")
	}
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init")
	git("config", "user.email", "test@mosaic.local")
	git("config", "user.name", "mosaic-test")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md")
	git("commit", "-m", "init")

	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	repo := (&url.URL{Scheme: "file", Path: p}).String()
	listing, err := GitReadOnly{}.ReadOnlyListing(context.Background(), "list files\nrepo: "+repo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listing, "README.md") {
		t.Fatalf("listing %q", listing)
	}
}
