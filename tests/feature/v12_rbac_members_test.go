package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestV12MemberRBACAndLastOwnerGuard(t *testing.T) {
	client := tests.New(t)
	owner := registerUser(t, client, "OrgOwner", "org-owner@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, client, "OrgAdmin", "org-admin@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, client, "OrgMember", "org-member@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, client, "OrgViewer", "org-viewer@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, client, "OtherTenant", "other-tenant@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()

	// Owner logs in
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "org-owner@mosaic.dev", "password": "password123"}).AssertOK()

	// List initial members -> find owner's member ID
	listRes := client.GetJSON("/api/v1/members").AssertOK()
	var listOut struct {
		Items []struct {
			ID     string `json:"id"`
			UserID string `json:"user_id"`
			Role   string `json:"role"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, listRes.Body).Data, &listOut)
	if len(listOut.Items) != 1 || listOut.Items[0].Role != "owner" {
		t.Fatalf("expected 1 owner member, got %+v", listOut.Items)
	}
	ownerMemberID := listOut.Items[0].ID

	// 1. Negative: cannot demote or remove the last owner
	client.PutJSON("/api/v1/members/"+ownerMemberID, map[string]string{"role": "admin"}).AssertStatus(http.StatusBadRequest)
	client.DeleteJSON("/api/v1/members/" + ownerMemberID).AssertStatus(http.StatusBadRequest)

	// 2. Owner adds admin, member, viewer
	addAdmin := client.PostJSON("/api/v1/members", map[string]string{"email": "org-admin@mosaic.dev", "role": "admin"}).AssertStatus(http.StatusCreated)
	var adminMem struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, addAdmin.Body).Data, &adminMem)

	addMember := client.PostJSON("/api/v1/members", map[string]string{"email": "org-member@mosaic.dev", "role": "member"}).AssertStatus(http.StatusCreated)
	var memberMem struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, addMember.Body).Data, &memberMem)

	client.PostJSON("/api/v1/members", map[string]string{"email": "org-viewer@mosaic.dev", "role": "viewer"}).AssertStatus(http.StatusCreated)

	// 3. Owner updates member role (member -> admin) and removes member
	client.PutJSON("/api/v1/members/"+memberMem.ID, map[string]string{"role": "admin"}).AssertOK()
	client.DeleteJSON("/api/v1/members/" + memberMem.ID).AssertOK()

	// Verify audit logs contain member.added, member.role_updated, member.removed
	audits := client.GetJSON("/api/v1/audit-logs").AssertOK()
	for _, action := range []string{"member.added", "member.role_updated", "member.removed"} {
		if !strings.Contains(audits.Body, action) {
			t.Fatalf("expected audit log action %q in %s", action, audits.Body)
		}
	}

	// 4. Negative: Admin cannot promote to owner or remove owner
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "org-admin@mosaic.dev", "password": "password123"}).AssertOK()
	adminScoped := client.WithHeader("X-Organization-ID", owner.Bootstrap.DefaultOrganizationID)
	adminScoped.PutJSON("/api/v1/members/"+adminMem.ID, map[string]string{"role": "owner"}).AssertStatus(http.StatusForbidden)
	adminScoped.DeleteJSON("/api/v1/members/" + ownerMemberID).AssertStatus(http.StatusForbidden)

	// 5. Negative: Viewer cannot add/update/remove members
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "org-viewer@mosaic.dev", "password": "password123"}).AssertOK()
	viewerScoped := client.WithHeader("X-Organization-ID", owner.Bootstrap.DefaultOrganizationID)
	viewerScoped.PostJSON("/api/v1/members", map[string]string{"email": "other-tenant@mosaic.dev", "role": "viewer"}).AssertStatus(http.StatusForbidden)
	viewerScoped.PutJSON("/api/v1/members/"+adminMem.ID, map[string]string{"role": "viewer"}).AssertStatus(http.StatusForbidden)
	viewerScoped.DeleteJSON("/api/v1/members/" + adminMem.ID).AssertStatus(http.StatusForbidden)

	// 6. Negative: Cross-tenant user cannot update or remove members of owner's org
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "other-tenant@mosaic.dev", "password": "password123"}).AssertOK()
	client.PutJSON("/api/v1/members/"+adminMem.ID, map[string]string{"role": "viewer"}).AssertStatus(http.StatusNotFound)
	client.DeleteJSON("/api/v1/members/" + adminMem.ID).AssertStatus(http.StatusNotFound)
}
