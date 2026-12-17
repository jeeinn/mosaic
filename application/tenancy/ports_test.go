package tenancy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mosaic/domain/shared"
	domten "mosaic/domain/tenancy"
	domvcs "mosaic/domain/vcs"
)

// stubVCS is a fake repo provider: proves application/ can be unit-tested without any real
// filesystem, network or git binary (ARCHITECTURE.md §3.4 / ADR-012).
type stubVCS struct {
	sshURL     bool
	normalized string
	sshErr     error
	httpsErr   error
	probeCalls int
	probeErr   error
}

func (s *stubVCS) IsSSHURL(string) bool { return s.sshURL }

func (s *stubVCS) NormalizeSSHURL(raw string) (string, error) {
	if s.sshErr != nil {
		return "", s.sshErr
	}
	if s.normalized != "" {
		return s.normalized, nil
	}
	return raw, nil
}

func (s *stubVCS) NormalizeHTTPSURL(raw string) (string, error) {
	if s.httpsErr != nil {
		return "", s.httpsErr
	}
	return raw, nil
}

func (s *stubVCS) HostPort(string) (string, string)             { return "", "" }
func (s *stubVCS) GenerateDeployKey() (domvcs.DeployKey, error) { return domvcs.DeployKey{}, nil }
func (s *stubVCS) IsCloned(string) bool                         { return false }
func (s *stubVCS) RunDir(ws, prj, run string) string            { return ws + "/" + prj + "/" + run }
func (s *stubVCS) RepoDir(ws, prj, run, rep string) string {
	return ws + "/" + prj + "/" + run + "/" + rep
}
func (s *stubVCS) MarkPrimary(string, string) error { return nil }

func (s *stubVCS) Probe(ctx context.Context, repoURL, privatePEM string) error {
	s.probeCalls++
	if s.probeErr != nil {
		return s.probeErr
	}
	if privatePEM == "" {
		return errors.New("probe called without private key")
	}
	return nil
}

func (s *stubVCS) CloneSSH(ctx context.Context, repoURL, dest, privatePEM string) (string, error) {
	return "", nil
}

func (s *stubVCS) CloneHTTPS(ctx context.Context, repoURL, dest, readToken string) (string, error) {
	return "", nil
}

func (s *stubVCS) Push(ctx context.Context, repoDir, privatePEM, branchName string, opts domvcs.PushOptions) error {
	return nil
}

// stubTenancyRepo only implements the methods exercised by these tests; the rest panic if hit,
// which keeps the fake honest.
type stubTenancyRepo struct {
	domten.TenancyRepository
	project    domten.Project
	ensured    domten.ProjectRepo
	ensureHits int
	findRepo   domten.ProjectRepo
	findErr    error
}

func (s *stubTenancyRepo) FindProject(ctx context.Context, tc domten.TenantContext, id string) (domten.Project, error) {
	return s.project, nil
}

func (s *stubTenancyRepo) EnsureProjectRepo(ctx context.Context, tc domten.TenantContext, r domten.ProjectRepo) (domten.ProjectRepo, error) {
	s.ensureHits++
	s.ensured = r
	return r, nil
}

func (s *stubTenancyRepo) FindProjectRepo(ctx context.Context, tc domten.TenantContext, id string) (domten.ProjectRepo, error) {
	return s.findRepo, s.findErr
}

// No project/workspace default credential: the probe must then fail on the explicit credential check.
func (s *stubTenancyRepo) FindDefaultDeployCredential(ctx context.Context, tc domten.TenantContext, scopeType domten.DeployCredentialScope, scopeID string) (domten.DeployCredential, bool, error) {
	return domten.DeployCredential{}, false, nil
}

type fixedClock struct{}

func (fixedClock) NowUTC() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }

func testTenant() domten.TenantContext {
	return domten.TenantContext{
		OrganizationID: "org_test",
		WorkspaceID:    "ws_test",
		UserID:         "usr_test",
		Role:           domten.RoleOwner,
		RequestID:      "req_test",
	}
}

func newServiceWithVCS(repo domten.TenancyRepository, vcs domvcs.RepoProvider) *Service {
	svc := NewService(nil, fixedClock{}, repo, nil, nil)
	if vcs != nil {
		svc.WithRepoProvider(vcs)
	}
	return svc
}

func TestCreateProjectRepoRequiresVCSProvider(t *testing.T) {
	svc := newServiceWithVCS(&stubTenancyRepo{}, nil)
	_, err := svc.CreateProjectRepo(context.Background(), testTenant(), "prj_1", "git@example.com:a/b.git", "", "")
	if !errors.Is(err, shared.ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestCreateProjectRepoRejectsInvalidSSHURLViaPort(t *testing.T) {
	repo := &stubTenancyRepo{}
	port := &stubVCS{sshURL: true, sshErr: shared.ErrInvalidArgument}
	svc := newServiceWithVCS(repo, port)

	_, err := svc.CreateProjectRepo(context.Background(), testTenant(), "prj_1", "not-a-repo-url", "", "")
	if !errors.Is(err, shared.ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument from port, got %v", err)
	}
	if repo.ensureHits != 0 {
		t.Fatalf("invalid URL must not reach persistence, ensureHits=%d", repo.ensureHits)
	}
}

func TestCreateProjectRepoPersistsPortNormalizedURL(t *testing.T) {
	repo := &stubTenancyRepo{}
	port := &stubVCS{sshURL: true, normalized: "git@example.com:team/project.git"}
	svc := newServiceWithVCS(repo, port)

	out, err := svc.CreateProjectRepo(context.Background(), testTenant(), "prj_1", "  git@example.com:team/project.git  ", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.CloneURL != "git@example.com:team/project.git" {
		t.Fatalf("clone url = %q, want port-normalized value", out.CloneURL)
	}
	if repo.ensureHits != 1 || repo.ensured.OrganizationID != "org_test" {
		t.Fatalf("repo not persisted with tenant scope: hits=%d org=%q", repo.ensureHits, repo.ensured.OrganizationID)
	}
}

func TestResolveRepoAuthSkipsPortForHTTPSRepo(t *testing.T) {
	port := &stubVCS{sshURL: false}
	svc := newServiceWithVCS(&stubTenancyRepo{}, port)

	pem, isSSH, err := svc.ResolveRepoAuth(context.Background(), testTenant(), domten.ProjectRepo{
		CloneURL: "https://example.com/team/project.git",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if isSSH || pem != "" {
		t.Fatalf("https repo must not require ssh auth, got isSSH=%v pem=%q", isSSH, pem)
	}
	if port.probeCalls != 0 {
		t.Fatalf("probe must not run during auth resolution")
	}
}

func TestProbeProjectRepoRequiresDeployCredential(t *testing.T) {
	repo := &stubTenancyRepo{findRepo: domten.ProjectRepo{
		ID:       "rep_1",
		CloneURL: "git@example.com:team/project.git",
	}}
	port := &stubVCS{sshURL: true}
	svc := newServiceWithVCS(repo, port)

	err := svc.ProbeProjectRepo(context.Background(), testTenant(), "rep_1")
	if err == nil || !strings.Contains(err.Error(), "deploy credential") {
		t.Fatalf("expected deploy credential error, got %v", err)
	}
	if port.probeCalls != 0 {
		t.Fatalf("probe must not run without a credential")
	}
}
