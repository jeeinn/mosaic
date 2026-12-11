package orchestrator

import "testing"

func TestRejectNonPublicRepoURL(t *testing.T) {
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "")
	for _, raw := range []string{
		"file:///tmp/repo",
		"https://user:token@github.com/acme/repo.git",
		"https://127.0.0.1/repo.git",
		"http://github.com/acme/repo.git",
		"git@github.com:acme/repo.git",
	} {
		if _, err := validatePublicRepoURL(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestTestingAllowsFileRepoURL(t *testing.T) {
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	got, err := validatePublicRepoURL("file:///tmp/repo")
	if err != nil || got != "file:///tmp/repo" {
		t.Fatalf("file url in testing: %v %q", err, got)
	}
}
