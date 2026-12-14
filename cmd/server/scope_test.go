package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	tenantdb "github.com/clinicmanager/services/tenant/db"
	tenantmodel "github.com/clinicmanager/services/tenant/graph/model"
	sharedCtx "github.com/clinicmanager/shared/context"
)

// assignment builds an active TenantUserAssignment linking user to a
// tenant/branch pair, the shape withUserScope validates against.
func assignment(userID, tenantID, branchID string) *tenantmodel.TenantUserAssignment {
	return &tenantmodel.TenantUserAssignment{
		UserID:   userID,
		IsActive: true,
		Tenant:   &tenantdb.BunTenant{ID: tenantID},
		Branch:   &tenantdb.BunBranch{ID: branchID},
	}
}

// scopeRequest runs one request through withUserScope with the given headers
// and authenticated user, returning the response code (200 = allowed through).
func scopeRequest(t *testing.T, userID string, headers map[string]string,
	assignments func(context.Context, string) ([]*tenantmodel.TenantUserAssignment, error),
	isSuperAdmin func(context.Context, string) bool,
) int {
	t.Helper()

	var reachedNext bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reachedNext = true
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("GET", "/graphql", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if userID != "" {
		req = req.WithContext(sharedCtx.SetUserID(req.Context(), userID))
	}

	recorder := httptest.NewRecorder()
	withUserScope(next, assignments, isSuperAdmin).ServeHTTP(recorder, req)

	if reachedNext && recorder.Code != http.StatusOK {
		t.Fatalf("handler was reached but code is %d", recorder.Code)
	}
	if !reachedNext && recorder.Code == http.StatusOK {
		t.Fatalf("expected a non-200 refusal, got 200")
	}
	return recorder.Code
}

func TestWithUserScopeAllowsAssignedWorkspace(t *testing.T) {
	assignments := func(context.Context, string) ([]*tenantmodel.TenantUserAssignment, error) {
		return []*tenantmodel.TenantUserAssignment{assignment("user-1", "tenant-a", "branch-a")}, nil
	}
	notSuper := func(context.Context, string) bool { return false }

	code := scopeRequest(t, "user-1", map[string]string{
		"x-tenant-id": "tenant-a",
		"x-branch-id": "branch-a",
	}, assignments, notSuper)
	if code != http.StatusOK {
		t.Fatalf("assigned workspace should pass, got %d", code)
	}
}

func TestWithUserScopeRejectsUnassignedWorkspace(t *testing.T) {
	assignments := func(context.Context, string) ([]*tenantmodel.TenantUserAssignment, error) {
		return []*tenantmodel.TenantUserAssignment{assignment("user-1", "tenant-a", "branch-a")}, nil
	}
	notSuper := func(context.Context, string) bool { return false }

	// Claiming another tenant (the spoofing case) must be refused.
	code := scopeRequest(t, "user-1", map[string]string{"x-tenant-id": "tenant-b"}, assignments, notSuper)
	if code != http.StatusForbidden {
		t.Fatalf("spoofed tenant should be 403, got %d", code)
	}
}

func TestWithUserScopeLetsSuperAdminActCrossTenant(t *testing.T) {
	// A super_admin with no assignment to the claimed workspace still passes —
	// the platform-admin UI targets branches they are not assigned to.
	assignments := func(context.Context, string) ([]*tenantmodel.TenantUserAssignment, error) {
		return nil, nil
	}
	isSuper := func(context.Context, string) bool { return true }

	code := scopeRequest(t, "admin-1", map[string]string{"x-tenant-id": "tenant-b"}, assignments, isSuper)
	if code != http.StatusOK {
		t.Fatalf("super_admin should pass cross-tenant, got %d", code)
	}
}

func TestWithUserScopePassesAnonymousAndHeaderlessRequests(t *testing.T) {
	assignments := func(context.Context, string) ([]*tenantmodel.TenantUserAssignment, error) {
		t.Fatal("assignment lookup should not run for anonymous/headerless requests")
		return nil, nil
	}
	notSuper := func(context.Context, string) bool { return false }

	// Anonymous request with tenant headers (public routes) passes through.
	if code := scopeRequest(t, "", map[string]string{"x-tenant-id": "tenant-a"}, assignments, notSuper); code != http.StatusOK {
		t.Fatalf("anonymous request should pass, got %d", code)
	}
	// Authenticated request without tenant/branch headers passes through.
	if code := scopeRequest(t, "user-1", nil, assignments, notSuper); code != http.StatusOK {
		t.Fatalf("headerless request should pass, got %d", code)
	}
}

func TestWithUserScopeFailsClosedOnLookupError(t *testing.T) {
	assignments := func(context.Context, string) ([]*tenantmodel.TenantUserAssignment, error) {
		return nil, context.DeadlineExceeded
	}
	notSuper := func(context.Context, string) bool { return false }

	code := scopeRequest(t, "user-1", map[string]string{"x-tenant-id": "tenant-a"}, assignments, notSuper)
	if code != http.StatusInternalServerError {
		t.Fatalf("lookup error should be 500, got %d", code)
	}
}
