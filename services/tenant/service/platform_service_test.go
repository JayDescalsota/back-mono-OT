package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/clinicmanager/services/tenant/db"
	"github.com/clinicmanager/services/tenant/graph/model"
)

func testTenant() *db.BunTenant {
	return &db.BunTenant{ID: "t1", Name: "Clinic", Slug: "clinic", Status: "active"}
}

func TestCreateTenant(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	tenant, err := svc.CreateTenant(context.Background(), "New Clinic", "new-clinic", nil)
	if err != nil {
		t.Fatalf("CreateTenant: %v", err)
	}
	if tenant.Name != "New Clinic" || tenant.Slug != "new-clinic" || tenant.Status != "active" {
		t.Fatalf("tenant fields wrong: %+v", tenant)
	}
	if _, err := uuid.Parse(tenant.ID); err != nil {
		t.Fatalf("tenant ID is not a UUID: %q", tenant.ID)
	}
	if f.createdTenant != tenant {
		t.Fatal("expected tenant to be persisted via CreateTenant")
	}
}

func TestCreateTenantValidation(t *testing.T) {
	svc, _, _ := newSvc(&fakeRepo{})

	if _, err := svc.CreateTenant(context.Background(), "  ", "ok-slug", nil); err == nil {
		t.Fatal("expected error for blank name")
	}
	if _, err := svc.CreateTenant(context.Background(), "Name", "Bad Slug!", nil); err == nil {
		t.Fatal("expected error for non-slug characters")
	}
	upper, err := svc.CreateTenant(context.Background(), "Name", "UPPER", nil)
	if err != nil {
		t.Fatalf("uppercase slug should normalize, not fail: %v", err)
	}
	if upper.Slug != "upper" {
		t.Fatalf("slug not normalized to lowercase: %q", upper.Slug)
	}

	f := &fakeRepo{tenantBySlug: testTenant()}
	svc, _, _ = newSvc(f)
	if _, err := svc.CreateTenant(context.Background(), "Other", "clinic", nil); err == nil {
		t.Fatal("expected error for duplicate slug")
	}
}

func TestSetTenantStatus(t *testing.T) {
	f := &fakeRepo{tenantByID: testTenant()}
	svc, _, _ := newSvc(f)

	tenant, err := svc.SetTenantStatus(context.Background(), "t1", "disabled")
	if err != nil {
		t.Fatalf("SetTenantStatus: %v", err)
	}
	if tenant.Status != "disabled" {
		t.Fatalf("status not flipped: %+v", tenant)
	}
	if _, err := svc.SetTenantStatus(context.Background(), "t1", "archived"); err == nil {
		t.Fatal("expected error for unknown status")
	}

	f.tenantByID = nil
	if _, err := svc.SetTenantStatus(context.Background(), "missing", "active"); err == nil {
		t.Fatal("expected error for unknown tenant")
	}
}

func TestListTenantsSearchAndPaging(t *testing.T) {
	all := []*db.BunTenant{
		{ID: "t1", Name: "Alpha Clinic", Slug: "alpha"},
		{ID: "t2", Name: "Beta Clinic", Slug: "beta"},
		{ID: "t3", Name: "Gamma Care", Slug: "gamma"},
	}
	f := &fakeRepo{tenants: all}
	svc, _, _ := newSvc(f)

	got, err := svc.ListTenants(context.Background(), "clinic", 10, 0)
	if err != nil || len(got) != 2 {
		t.Fatalf("search expected 2, got %d (%v)", len(got), err)
	}
	got, err = svc.ListTenants(context.Background(), "", 1, 1)
	if err != nil || len(got) != 1 || got[0].ID != "t2" {
		t.Fatalf("paging broken: %+v %v", got, err)
	}
	got, err = svc.ListTenants(context.Background(), "", 10, 99)
	if err != nil || len(got) != 0 {
		t.Fatalf("offset past end must be empty: %+v %v", got, err)
	}
}

func TestSeedBranchDefaultsStampsBlueprintSystemFlag(t *testing.T) {
	var created *db.BunTenantRole
	f := &fakeRepo{
		branchApps: map[string]map[string]bool{"b1": {"hr1": true}},
		rolesByApp: map[string][]*db.BunAppRole{
			"hr1": {{ID: "hr1", AppID: "hr1", Name: "hr_admin", IsSystemRole: true, SortOrder: 0}},
		},
		permsByApp:  map[string][]*db.BunAppPermission{},
		grantsByApp: map[string][]*db.BunAppRolePermission{},
		createRole: func(role *db.BunTenantRole) error {
			created = role
			return nil
		},
	}
	svc, _, _ := newSvc(f)

	if _, err := svc.SeedBranchDefaults(context.Background(), "b1"); err != nil {
		t.Fatalf("SeedBranchDefaults: %v", err)
	}
	if created == nil || !created.IsSystemRole {
		t.Fatalf("blueprint system flag must stamp the branch role: %+v", created)
	}
}

func TestCreateBranchSeedsDefaults(t *testing.T) {
	roles, perms, grants := testAppBlueprints()
	f := &fakeRepo{
		tenantByID:   testTenant(),
		appByName:    &db.BunApp{ID: "a0000000-0001-4000-8000-000000000001", Name: "clinic-web", DisplayName: "Clinic"},
		appRoles:     roles,
		appPerms:     perms,
		appRolePerms: grants,
	}
	svc, _, _ := newSvc(f)

	branch, err := svc.CreateBranch(context.Background(), "t1", "New Branch", "Asia/Manila", nil, "")
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if f.createdBranch != branch {
		t.Fatal("expected branch to be persisted via CreateBranch")
	}
	if branch.TenantID != "t1" || branch.Timezone != "Asia/Manila" || !branch.IsActive {
		t.Fatalf("branch fields wrong: %+v", branch)
	}
	// Seeding: missing blueprint roles created (therapist stub already exists
	// in fake), all blueprint permission definitions, and the empty
	// therapist role gets its blueprint mapping.
	if f.createdRole == nil {
		t.Fatal("expected missing branch roles to be created")
	}
	if f.createdRole.IsSystemRole {
		t.Fatal("seeded branch roles must not be system roles")
	}
	if len(f.createdPerms) != len(perms) {
		t.Fatalf("expected %d permission definitions, got %d", len(perms), len(f.createdPerms))
	}
	if len(f.replacedPerms) == 0 {
		t.Fatal("expected default mapping for the permission-less therapist role")
	}
}

func TestCreateBranchValidation(t *testing.T) {
	f := &fakeRepo{} // tenantByID nil
	svc, _, _ := newSvc(f)
	if _, err := svc.CreateBranch(context.Background(), "missing", "B", "", nil, ""); err == nil {
		t.Fatal("expected error for unknown tenant")
	}

	f.tenantByID = testTenant()
	if _, err := svc.CreateBranch(context.Background(), "t1", "  ", "", nil, ""); err == nil {
		t.Fatal("expected error for blank branch name")
	}
}

func TestCreateBranchAppLinkage(t *testing.T) {
	clinic := &db.BunApp{ID: "a0000000-0001-4000-8000-000000000001", Name: "clinic-web", DisplayName: "Clinic"}
	analytics := &db.BunApp{ID: "a0000000-0002-4000-8000-000000000002", Name: "analytics-web", DisplayName: "Analytics"}

	// Empty app defaults to clinic-web.
	f := &fakeRepo{tenantByID: testTenant(), appByName: clinic}
	svc, _, _ := newSvc(f)
	branch, err := svc.CreateBranch(context.Background(), "t1", "Default App Branch", "", nil, "")
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if branch.AppID != clinic.ID {
		t.Fatalf("expected default app %s, got %q", clinic.ID, branch.AppID)
	}

	// Explicit valid app passes through.
	f2 := &fakeRepo{
		tenantByID: testTenant(),
		appByName:  clinic,
		appByID:    map[string]*db.BunApp{analytics.ID: analytics},
	}
	svc2, _, _ := newSvc(f2)
	branch2, err := svc2.CreateBranch(context.Background(), "t1", "Analytics Branch", "", nil, analytics.ID)
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if branch2.AppID != analytics.ID {
		t.Fatalf("expected app %s, got %q", analytics.ID, branch2.AppID)
	}

	// Unknown app is rejected.
	if _, err := svc2.CreateBranch(context.Background(), "t1", "Bad App Branch", "", nil, "nope"); err == nil {
		t.Fatal("expected error for unknown app")
	}
}

func TestListApps(t *testing.T) {
	want := []*db.BunApp{
		{ID: "a1", Name: "clinic-web", DisplayName: "Clinic"},
		{ID: "a2", Name: "analytics-web", DisplayName: "Analytics"},
	}
	f := &fakeRepo{apps: want}
	svc, _, _ := newSvc(f)
	got, err := svc.ListApps(context.Background())
	if err != nil || len(got) != 2 || got[1].DisplayName != "Analytics" {
		t.Fatalf("ListApps: %+v %v", got, err)
	}
}

func TestListAllBranches(t *testing.T) {
	want := []*db.BunBranch{
		{ID: "b1", TenantID: "t1", Name: "Branch A1", AppID: "app1"},
		{ID: "b2", TenantID: "t2", Name: "Branch B1", AppID: "app2"},
	}
	f := &fakeRepo{allBranches: want}
	svc, _, _ := newSvc(f)
	got, err := svc.ListAllBranches(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("ListAllBranches: %+v %v", got, err)
	}
}

func TestListAllAssignments(t *testing.T) {
	a1 := testAssignment()
	a1.ID = "a1"
	a2 := testAssignment()
	a2.ID = "a2"
	a2.Branch = &db.BunBranch{ID: "b9", Name: "Other"}
	f := &fakeRepo{allAssignments: []*model.TenantUserAssignment{a1, a2}}
	svc, _, _ := newSvc(f)
	all, err := svc.ListAllAssignments(context.Background(), "")
	if err != nil || len(all) != 2 {
		t.Fatalf("ListAllAssignments unfiltered: %+v %v", all, err)
	}
	filtered, err := svc.ListAllAssignments(context.Background(), "b1")
	if err != nil || len(filtered) != 1 || filtered[0].ID != "a1" {
		t.Fatalf("ListAllAssignments filtered: %+v %v", filtered, err)
	}
}

func TestSeedBranchDefaultsMergesPerApp(t *testing.T) {
	_, perms, grants := testAppBlueprints()
	roles := []*db.BunAppRole{
		{ID: "ar1", AppID: "app1", Name: "branch_admin", SortOrder: 0},
		{ID: "ar2", AppID: "app1", Name: "therapist", SortOrder: 1},
	}
	// r1 carries only a custom (non-blueprint) permission: the seeder must
	// ADD the missing blueprint grants while keeping the custom one —
	// ReplaceRolePermissions wipes, so the union has to be passed in.
	// r2 already carries an app grant: it must be left completely alone.
	permsByRole := map[string][]*db.BunTenantPermission{
		"r1": {{ID: "p-custom", Resource: "patient", Action: "read", Scope: "custom"}},
		"r2": {{ID: "bp-a", Resource: "patient", Action: "read", Scope: "branch"}},
	}
	mapped := map[string][]string{}
	f := &fakeRepo{
		roles: []*db.BunTenantRole{
			{ID: "r1", Name: "therapist", TenantID: strptr("t1"), BranchID: strptr("b1"), IsActive: true},
			{ID: "r2", Name: "branch_admin", TenantID: strptr("t1"), BranchID: strptr("b1"), IsActive: true},
		},
		permsByRole:  permsByRole,
		appByName:    &db.BunApp{ID: "app1", Name: "clinic-web", DisplayName: "Clinic"},
		appRoles:     roles,
		appPerms:     perms,
		appRolePerms: grants,
		replacePerms: func(roleID string, ids []string) error {
			mapped[roleID] = append([]string(nil), ids...)
			return nil
		},
	}
	svc, _, _ := newSvc(f)

	if _, err := svc.SeedBranchDefaults(context.Background(), "b1"); err != nil {
		t.Fatalf("SeedBranchDefaults: %v", err)
	}
	got, ok := mapped["r1"]
	if !ok {
		t.Fatal("expected the role without app grants to be mapped")
	}
	has := map[string]bool{}
	for _, id := range got {
		has[id] = true
	}
	if !has["p-custom"] {
		t.Fatalf("custom permission must be preserved, got %v", got)
	}
	if len(got) <= 1 {
		t.Fatalf("blueprint grants must be added alongside, got %v", got)
	}
	if _, ok := mapped["r2"]; ok {
		t.Fatal("a role already carrying app grants must be left untouched")
	}
}

func TestSeedBranchDefaultsBranchNotFound(t *testing.T) {
	f := &fakeRepo{findBranch: func(ctx context.Context, id string) (*db.BunBranch, error) {
		return nil, nil
	}}
	svc, _, _ := newSvc(f)
	if _, err := svc.SeedBranchDefaults(context.Background(), "nope"); err == nil {
		t.Fatal("expected error for unknown branch")
	}
}

func TestSeedBranchDefaultsSeedsEachEnabledApp(t *testing.T) {
	var created []string
	f := &fakeRepo{
		branchApps: map[string]map[string]bool{"b1": {"app1": true, "hr1": true}},
		rolesByApp: map[string][]*db.BunAppRole{
			"app1": {{ID: "ar1", AppID: "app1", Name: "receptionist", SortOrder: 0}},
			"hr1":  {{ID: "hr1", AppID: "hr1", Name: "hr_manager", SortOrder: 0}},
		},
		permsByApp: map[string][]*db.BunAppPermission{
			"app1": {{ID: "bp1", AppID: "app1", Resource: "patient", Action: "read", Scope: "branch"}},
			"hr1":  {{ID: "hp1", AppID: "hr1", Resource: "hr.staff", Action: "read", Scope: "branch"}},
		},
		grantsByApp: map[string][]*db.BunAppRolePermission{
			"app1": {{AppID: "app1", RoleName: "receptionist", Resource: "patient", Action: "read", Scope: "branch"}},
			"hr1":  {{AppID: "hr1", RoleName: "hr_manager", Resource: "hr.staff", Action: "read", Scope: "branch"}},
		},
		createRole: func(role *db.BunTenantRole) error {
			created = append(created, role.Name)
			return nil
		},
	}
	svc, _, _ := newSvc(f)

	seeded, err := svc.SeedBranchDefaults(context.Background(), "b1")
	if err != nil {
		t.Fatalf("SeedBranchDefaults: %v", err)
	}
	if len(seeded) != 2 {
		t.Fatalf("expected one role per enabled app, got %d", len(seeded))
	}
	names := map[string]bool{}
	for _, n := range created {
		names[n] = true
	}
	if !names["receptionist"] || !names["hr_manager"] {
		t.Fatalf("both apps must be seeded, created: %v", created)
	}
	resources := map[string]bool{}
	for _, p := range f.createdPerms {
		resources[p.Resource] = true
	}
	if !resources["patient"] || !resources["hr.staff"] {
		t.Fatalf("both apps need permission definitions, got: %+v", f.createdPerms)
	}
}

func TestCreateBranchLinksPrimaryAndHRApps(t *testing.T) {
	clinic := &db.BunApp{ID: "clinic-id", Name: "clinic-web", DisplayName: "Clinic"}
	hr := &db.BunApp{ID: "hr-id", Name: "hr-web", DisplayName: "HR"}
	f := &fakeRepo{
		tenantByID: testTenant(),
		appByName:  clinic,
		appsByName: map[string]*db.BunApp{"clinic-web": clinic, "hr-web": hr},
	}
	svc, _, _ := newSvc(f)

	branch, err := svc.CreateBranch(context.Background(), "t1", "Linked Branch", "", nil, "")
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	want := map[branchAppCall]bool{
		{branchID: branch.ID, appID: "clinic-id", primary: true}: true,
		{branchID: branch.ID, appID: "hr-id", primary: false}:    true,
	}
	if len(f.enabledApps) != 2 {
		t.Fatalf("expected primary + HR links, got %+v", f.enabledApps)
	}
	for _, got := range f.enabledApps {
		if !want[got] {
			t.Fatalf("unexpected app link: %+v", got)
		}
	}
}

func TestCreateBranchSkipsHRAppWhenNotInstalled(t *testing.T) {
	clinic := &db.BunApp{ID: "clinic-id", Name: "clinic-web", DisplayName: "Clinic"}
	f := &fakeRepo{
		tenantByID: testTenant(),
		appByName:  clinic,
		appsByName: map[string]*db.BunApp{"clinic-web": clinic},
	}
	svc, _, _ := newSvc(f)

	if _, err := svc.CreateBranch(context.Background(), "t1", "No HR Branch", "", nil, ""); err != nil {
		t.Fatalf("branch creation must not depend on the HR catalog row: %v", err)
	}
	if len(f.enabledApps) != 1 || f.enabledApps[0].appID != "clinic-id" || !f.enabledApps[0].primary {
		t.Fatalf("expected only the primary link, got %+v", f.enabledApps)
	}
}

func TestSetBranchActive(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	branch, err := svc.SetBranchActive(context.Background(), "b1", false)
	if err != nil {
		t.Fatalf("SetBranchActive: %v", err)
	}
	if branch.IsActive {
		t.Fatal("branch should be disabled")
	}
	if !strings.Contains(branch.ID, "b1") {
		t.Fatalf("wrong branch returned: %+v", branch)
	}
}

func TestAssignUserToBranch(t *testing.T) {
	inactive := testAssignment()
	inactive.IsActive = false
	f := &fakeRepo{byUserTenant: []*model.TenantUserAssignment{inactive}}
	svc, _, _ := newSvc(f)

	got, err := svc.AssignUserToBranch(context.Background(), "u1", "b1", "r1")
	if err != nil {
		t.Fatalf("AssignUserToBranch: %v", err)
	}
	// Fake upsert records the write; fake read-back finds testAssignment (b1/r1).
	if f.upserted == nil || f.upserted.userID != "u1" || f.upserted.branchID != "b1" ||
		f.upserted.tenantID != "t1" || f.upserted.roleID != "r1" {
		t.Fatalf("assignment not written: %+v", f.upserted)
	}
	if got == nil || got.Branch.ID != "b1" {
		t.Fatalf("assignment not read back: %+v", got)
	}
}

func TestAssignUserToBranchGuards(t *testing.T) {
	svc, _, _ := newSvc(&fakeRepo{})
	if _, err := svc.AssignUserToBranch(context.Background(), "  ", "b1", "r1"); err == nil {
		t.Fatal("expected error for blank user")
	}

	f := &fakeRepo{findBranch: func(ctx context.Context, id string) (*db.BunBranch, error) {
		return nil, nil
	}}
	svc, _, _ = newSvc(f)
	if _, err := svc.AssignUserToBranch(context.Background(), "u1", "nope", "r1"); err == nil {
		t.Fatal("expected error for unknown branch")
	}

	other := testRole()
	other.BranchID = strptr("other-branch")
	f = &fakeRepo{findRole: func(ctx context.Context, id string) (*db.BunTenantRole, error) {
		return other, nil
	}}
	svc, _, _ = newSvc(f)
	if _, err := svc.AssignUserToBranch(context.Background(), "u1", "b1", "r1"); err == nil {
		t.Fatal("expected error for role from another branch")
	}
}

func TestRemoveAssignment(t *testing.T) {
	f := &fakeRepo{assignment: testAssignment()}
	svc, _, _ := newSvc(f)

	if err := svc.RemoveAssignment(context.Background(), "a1"); err != nil {
		t.Fatalf("RemoveAssignment: %v", err)
	}
	if f.deletedAssignment != "a1" {
		t.Fatalf("assignment not deleted: %q", f.deletedAssignment)
	}

	f.assignment = nil
	if err := svc.RemoveAssignment(context.Background(), "missing"); err == nil {
		t.Fatal("expected error for unknown assignment")
	}
}

func TestAssignUserToBranchAllowsSecondRole(t *testing.T) {
	existing := testAssignment()
	existing.Role = &db.BunTenantRole{ID: "r-old", Name: "therapist"}
	reactivated := testAssignment()
	reactivated.ID = "a2"
	reactivated.Role = &db.BunTenantRole{ID: "r-new", Name: "hr_admin"}
	reactivated.IsActive = false
	f := &fakeRepo{byUserTenant: []*model.TenantUserAssignment{existing, reactivated}}
	svc, _, _ := newSvc(f)

	if _, err := svc.AssignUserToBranch(context.Background(), "u1", "b1", "r-new"); err != nil {
		t.Fatalf("a different role on the same branch must be allowed: %v", err)
	}
	if f.upserted == nil || f.upserted.roleID != "r-new" {
		t.Fatalf("second role not written: %+v", f.upserted)
	}
}

func TestAssignUserToBranchRejectsExactDuplicate(t *testing.T) {
	f := &fakeRepo{byUserTenant: []*model.TenantUserAssignment{testAssignment()}}
	svc, _, _ := newSvc(f)

	// testAssignment() is b1/r1 active — assigning it again must fail.
	if _, err := svc.AssignUserToBranch(context.Background(), "u1", "b1", "r1"); err == nil {
		t.Fatal("expected an error for an exact duplicate assignment")
	}
}
