package graph

import (
	"testing"

	"github.com/clinicmanager/graph/model"
	"github.com/clinicmanager/services/tenant/db"
)

func TestFromSvcPreservesPreloadedRolePermissions(t *testing.T) {
	assignments, err := fromSvc[[]*model.TenantUserAssignment]([]*model.TenantUserAssignment{
		{
			Role: &db.BunTenantRole{
				ID: "role-1",
				Permissions: []*db.BunTenantPermission{
					{ID: "permission-1", Resource: "patients", Action: "access"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("fromSvc: %v", err)
	}
	if len(assignments) != 1 || assignments[0].Role == nil {
		t.Fatalf("expected one assignment with a role, got %+v", assignments)
	}
	if len(assignments[0].Role.Permissions) != 1 || assignments[0].Role.Permissions[0].ID != "permission-1" {
		t.Fatalf("preloaded role permissions were lost during conversion: %+v", assignments[0].Role)
	}
}
