package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	maildb "github.com/clinicmanager/services/mail/db"
	"github.com/clinicmanager/services/tenant/db"
	"github.com/clinicmanager/services/tenant/graph/model"
	"github.com/clinicmanager/services/tenant/service"
	sharedctx "github.com/clinicmanager/shared/context"
)

// fakeRepo implements repository.TenantRepository with per-test hooks.
// Unset hooks return zero values so tests only configure what they need.
type fakeRepo struct {
	findBranch func(ctx context.Context, id string) (*db.BunBranch, error)
	findRole   func(ctx context.Context, id string) (*db.BunTenantRole, error)

	createdRole *db.BunTenantRole
	createRole  func(role *db.BunTenantRole) error

	setRoleActive func(id string, active bool) (*db.BunTenantRole, error)

	listPerms     func(branchID string) ([]*db.BunTenantPermission, error)
	findPerm      func(ctx context.Context, id string) (*db.BunTenantPermission, error)
	replacedPerms []string
	replacePerms  func(roleID string, permIDs []string) error

	upserted *upsertCall
	accepts  [][2]string
	pending  *model.TenantInvite
	byToken  *model.TenantInvite
	created  *db.BunTenantInvite

	tenants            []*db.BunTenant
	tenantBySlug       *db.BunTenant
	tenantByID         *db.BunTenant
	createdTenant      *db.BunTenant
	createdBranch      *db.BunBranch
	branches           []*db.BunBranch
	roles              []*db.BunTenantRole
	createdPerms       []*db.BunTenantPermission
	permsByRole        map[string][]*db.BunTenantPermission
	permissionsByRoles map[string][]*db.BunTenantPermission
	permissionRoleIDs  []string
	byUserTenant       []*model.TenantUserAssignment
	userAssignments    []*model.TenantUserAssignment

	tokens    map[string]string
	setTokens [][2]string
	refreshed []string

	assignment        *model.TenantUserAssignment
	updatedRole       string
	activated         *activateCall
	deletedAssignment string

	appByID        map[string]*db.BunApp
	appByName      *db.BunApp
	appsByName     map[string]*db.BunApp
	appRoles       []*db.BunAppRole
	rolesByApp     map[string][]*db.BunAppRole
	appPerms       []*db.BunAppPermission
	permsByApp     map[string][]*db.BunAppPermission
	appRolePerms   []*db.BunAppRolePermission
	grantsByApp    map[string][]*db.BunAppRolePermission
	apps           []*db.BunApp
	allBranches    []*db.BunBranch
	allAssignments []*model.TenantUserAssignment
	// branchApps maps branchID -> set of enabled appIDs (active links).
	branchApps     map[string]map[string]bool
	enabledApps    []branchAppCall
	disabledApps   [][2]string
	branchAppLinks []*db.BunBranchApp
}

type upsertCall struct {
	userID, branchID, tenantID, roleID string
	assignedBy                         *string
}

type activateCall struct {
	id       string
	isActive bool
}

type branchAppCall struct {
	branchID string
	appID    string
	primary  bool
}

func strptr(s string) *string { return &s }

func testBranch() *db.BunBranch {
	return &db.BunBranch{ID: "b1", TenantID: "t1", Name: "Branch 1"}
}

func testRole() *db.BunTenantRole {
	return &db.BunTenantRole{ID: "r1", Name: "therapist", TenantID: strptr("t1"), BranchID: strptr("b1"), IsActive: true}
}

func testAssignment() *model.TenantUserAssignment {
	return &model.TenantUserAssignment{
		ID:       "a1",
		Branch:   &db.BunBranch{ID: "b1", Name: "Branch 1"},
		Tenant:   &db.BunTenant{ID: "t1", Name: "Clinic"},
		Role:     &db.BunTenantRole{ID: "r1", Name: "therapist"},
		IsActive: true,
	}
}

func testInvite() *model.TenantInvite {
	return &model.TenantInvite{
		ID:        "inv1",
		Email:     "new@clinic.com",
		Branch:    &db.BunBranch{ID: "b1", Name: "Branch 1"},
		Role:      &db.BunTenantRole{ID: "r1", Name: "therapist"},
		Status:    "pending",
		InvitedAt: "2026-01-01T00:00:00Z",
		ExpiresAt: "2026-01-08T00:00:00Z",
	}
}

// fakeOutbox records enqueued mail rows and mimics the real repo's
// transactional contract: in EnqueueAtomic the business write runs first, and
// if the outbox insert fails nothing is kept (rollback).
type fakeOutbox struct {
	enqueued []*maildb.BunEmailOutbox
	err      error
}

func (o *fakeOutbox) Enqueue(ctx context.Context, row *maildb.BunEmailOutbox) error {
	if o.err != nil {
		return o.err
	}
	o.enqueued = append(o.enqueued, row)
	return nil
}

func (o *fakeOutbox) EnqueueAtomic(ctx context.Context, row *maildb.BunEmailOutbox, write func(ctx context.Context, tx bun.Tx) error) error {
	if o.err != nil {
		return o.err
	}
	if err := write(ctx, bun.Tx{}); err != nil {
		return err
	}
	o.enqueued = append(o.enqueued, row)
	return nil
}

func (o *fakeOutbox) ClaimBatch(ctx context.Context, limit int) ([]*maildb.BunEmailOutbox, error) {
	return nil, nil
}
func (o *fakeOutbox) MarkSent(ctx context.Context, ids []string) error         { return nil }
func (o *fakeOutbox) Fail(ctx context.Context, id string, errMsg string) error { return nil }
func (o *fakeOutbox) ReclaimStale(ctx context.Context, olderThan time.Duration) (int64, error) {
	return 0, nil
}

type fakeAccounts struct {
	creds *service.UserCredentials
	err   error
	calls [][3]string
}

func (f *fakeAccounts) AcceptInvite(ctx context.Context, token, name, password string) (*service.UserCredentials, error) {
	f.calls = append(f.calls, [3]string{token, name, password})
	if f.err != nil {
		return nil, f.err
	}
	return f.creds, nil
}

func (f *fakeRepo) FindTenantByID(ctx context.Context, id string) (*db.BunTenant, error) {
	return f.tenantByID, nil
}
func (f *fakeRepo) FindTenantBySlug(ctx context.Context, slug string) (*db.BunTenant, error) {
	return f.tenantBySlug, nil
}
func (f *fakeRepo) ListTenants(ctx context.Context) ([]*db.BunTenant, error) {
	return f.tenants, nil
}
func (f *fakeRepo) CreateTenant(ctx context.Context, tenant *db.BunTenant) error {
	f.createdTenant = tenant
	return nil
}
func (f *fakeRepo) UpdateTenant(ctx context.Context, id string, tenant *db.BunTenant) error {
	return nil
}
func (f *fakeRepo) CreateBranch(ctx context.Context, branch *db.BunBranch) error {
	f.createdBranch = branch
	return nil
}
func (f *fakeRepo) FindAppByID(ctx context.Context, id string) (*db.BunApp, error) {
	if f.appByID != nil {
		if a, ok := f.appByID[id]; ok {
			return a, nil
		}
	}
	return nil, nil
}
func (f *fakeRepo) FindAppByName(ctx context.Context, name string) (*db.BunApp, error) {
	if f.appsByName != nil {
		return f.appsByName[name], nil
	}
	return f.appByName, nil
}
func (f *fakeRepo) ListApps(ctx context.Context) ([]*db.BunApp, error) {
	return f.apps, nil
}
func (f *fakeRepo) ListBranchApps(ctx context.Context, branchID string) ([]*db.BunBranchApp, error) {
	var out []*db.BunBranchApp
	for appID, active := range f.branchApps[branchID] {
		if active {
			out = append(out, &db.BunBranchApp{BranchID: branchID, AppID: appID, IsActive: true})
		}
	}
	return out, nil
}
func (f *fakeRepo) BranchHasApp(ctx context.Context, branchID, appID string) (bool, error) {
	return f.branchApps[branchID][appID], nil
}
func (f *fakeRepo) EnableBranchApp(ctx context.Context, branchID, appID string, primary bool) error {
	if f.branchApps == nil {
		f.branchApps = map[string]map[string]bool{}
	}
	if f.branchApps[branchID] == nil {
		f.branchApps[branchID] = map[string]bool{}
	}
	f.branchApps[branchID][appID] = true
	f.enabledApps = append(f.enabledApps, branchAppCall{branchID: branchID, appID: appID, primary: primary})
	return nil
}
func (f *fakeRepo) DisableBranchApp(ctx context.Context, branchID, appID string) error {
	if f.branchApps[branchID] != nil {
		f.branchApps[branchID][appID] = false
	}
	f.disabledApps = append(f.disabledApps, [2]string{branchID, appID})
	return nil
}

func (f *fakeRepo) ListBranchAppLinks(ctx context.Context, branchIDs []string) ([]*db.BunBranchApp, error) {
	return f.branchAppLinks, nil
}

// testAppBlueprints returns a compact blueprint fixture: 2 roles, a handful
// of permission definitions, and grants covering the assessments/page-module
// cases the seed tests assert on.
func testAppBlueprints() (roles []*db.BunAppRole, perms []*db.BunAppPermission, grants []*db.BunAppRolePermission) {
	roles = []*db.BunAppRole{
		{ID: "ar1", AppID: "app1", Name: "branch_admin", SortOrder: 0},
		{ID: "ar2", AppID: "app1", Name: "therapist", SortOrder: 1},
	}
	defs := [][4]string{
		{"patient", "read", "branch", "View patients"},
		{"patient", "write", "branch", "Manage patients"},
		{"appointment", "read", "branch", "View appointments"},
		{"appointment", "write", "branch", "Manage appointments"},
		{"assessments", "access", "branch", "Open assessments"},
		{"assessments", "read", "branch", "View assessments"},
		{"assessments", "write", "branch", "Edit assessments"},
		{"assessments", "delete", "branch", "Remove assessments"},
		{"admin.templates", "access", "branch", "Open templates"},
		{"admin.templates", "read", "branch", "View templates"},
		{"admin.templates", "write", "branch", "Edit templates"},
		{"admin.templates", "delete", "branch", "Archive templates"},
	}
	for i, d := range defs {
		perms = append(perms, &db.BunAppPermission{
			ID: `bp-` + string(rune('a'+i)), AppID: "app1",
			Resource: d[0], Action: d[1], Scope: d[2],
			Description: &defs[i][3],
		})
	}
	for _, p := range perms {
		grants = append(grants, &db.BunAppRolePermission{
			AppID: "app1", RoleName: "branch_admin",
			Resource: p.Resource, Action: p.Action, Scope: p.Scope,
		})
	}
	for _, p := range perms {
		if p.Resource != "assessments" && p.Resource != "patient" && p.Resource != "appointment" {
			continue
		}
		grants = append(grants, &db.BunAppRolePermission{
			AppID: "app1", RoleName: "therapist",
			Resource: p.Resource, Action: p.Action, Scope: p.Scope,
		})
	}
	return roles, perms, grants
}

func (f *fakeRepo) ListAppRoles(ctx context.Context, appID string) ([]*db.BunAppRole, error) {
	if r, ok := f.rolesByApp[appID]; ok {
		return r, nil
	}
	return f.appRoles, nil
}
func (f *fakeRepo) ListAppPermissions(ctx context.Context, appID string) ([]*db.BunAppPermission, error) {
	if p, ok := f.permsByApp[appID]; ok {
		return p, nil
	}
	return f.appPerms, nil
}
func (f *fakeRepo) ListAppRolePermissions(ctx context.Context, appID string) ([]*db.BunAppRolePermission, error) {
	if g, ok := f.grantsByApp[appID]; ok {
		return g, nil
	}
	return f.appRolePerms, nil
}
func (f *fakeRepo) ListAllBranches(ctx context.Context) ([]*db.BunBranch, error) {
	return f.allBranches, nil
}
func (f *fakeRepo) ListAllAssignments(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error) {
	if branchID == "" {
		return f.allAssignments, nil
	}
	var out []*model.TenantUserAssignment
	for _, a := range f.allAssignments {
		if a.Branch != nil && a.Branch.ID == branchID {
			out = append(out, a)
		}
	}
	return out, nil
}
func (f *fakeRepo) FindBranchByID(ctx context.Context, id string) (*db.BunBranch, error) {
	if f.findBranch != nil {
		return f.findBranch(ctx, id)
	}
	return testBranch(), nil
}
func (f *fakeRepo) UpdateBranch(ctx context.Context, id string, branch *db.BunBranch) error {
	return nil
}
func (f *fakeRepo) UpdateBranchWithAddress(ctx context.Context, id string, branch *db.BunBranch, address *db.BunAddress) error {
	return nil
}
func (f *fakeRepo) FindBranchesByTenant(ctx context.Context, tenantID string) ([]*db.BunBranch, error) {
	return f.branches, nil
}
func (f *fakeRepo) FindRoleByID(ctx context.Context, id string) (*db.BunTenantRole, error) {
	if f.findRole != nil {
		return f.findRole(ctx, id)
	}
	return testRole(), nil
}
func (f *fakeRepo) ListSystemRoles(ctx context.Context) ([]*db.BunTenantRole, error) {
	return nil, nil
}
func (f *fakeRepo) ListTenantRoles(ctx context.Context, tenantID string) ([]*db.BunTenantRole, error) {
	return nil, nil
}
func (f *fakeRepo) ListRolesByBranch(ctx context.Context, branchID string) ([]*db.BunTenantRole, error) {
	if f.roles != nil {
		return f.roles, nil
	}
	return []*db.BunTenantRole{testRole()}, nil
}
func (f *fakeRepo) FindPermissionByID(ctx context.Context, id string) (*db.BunTenantPermission, error) {
	if f.findPerm != nil {
		return f.findPerm(ctx, id)
	}
	return &db.BunTenantPermission{ID: id}, nil
}
func (f *fakeRepo) FindPermissionsByRole(ctx context.Context, roleID string) ([]*db.BunTenantPermission, error) {
	return f.permsByRole[roleID], nil
}
func (f *fakeRepo) FindPermissionsByRoles(ctx context.Context, roleIDs []string) (map[string][]*db.BunTenantPermission, error) {
	f.permissionRoleIDs = append([]string(nil), roleIDs...)
	return f.permissionsByRoles, nil
}
func (f *fakeRepo) ListPermissions(ctx context.Context, branchID string) ([]*db.BunTenantPermission, error) {
	if f.listPerms != nil {
		return f.listPerms(branchID)
	}
	return nil, nil
}
func (f *fakeRepo) ListModules(ctx context.Context) ([]*db.BunModule, error) {
	return nil, nil
}
func (f *fakeRepo) CreateRole(ctx context.Context, role *db.BunTenantRole) error {
	f.createdRole = role
	if f.createRole != nil {
		return f.createRole(role)
	}
	return nil
}
func (f *fakeRepo) SetRoleActive(ctx context.Context, id string, isActive bool) (*db.BunTenantRole, error) {
	if f.setRoleActive != nil {
		return f.setRoleActive(id, isActive)
	}
	r := testRole()
	r.IsActive = isActive
	return r, nil
}
func (f *fakeRepo) ReplaceRolePermissions(ctx context.Context, roleID string, permissionIDs []string) error {
	f.replacedPerms = permissionIDs
	if f.replacePerms != nil {
		return f.replacePerms(roleID, permissionIDs)
	}
	return nil
}
func (f *fakeRepo) CreatePermission(ctx context.Context, perm *db.BunTenantPermission) error {
	f.createdPerms = append(f.createdPerms, perm)
	return nil
}
func (f *fakeRepo) FindAssignmentsByUser(ctx context.Context, userID string) ([]*model.TenantUserAssignment, error) {
	return f.userAssignments, nil
}
func (f *fakeRepo) FindAssignmentsByUserAndTenant(ctx context.Context, userID, tenantID string) ([]*model.TenantUserAssignment, error) {
	return f.byUserTenant, nil
}
func (f *fakeRepo) UpsertAssignment(ctx context.Context, userID, branchID, tenantID, roleID string, assignedBy *string) error {
	f.upserted = &upsertCall{userID: userID, branchID: branchID, tenantID: tenantID, roleID: roleID, assignedBy: assignedBy}
	return nil
}
func (f *fakeRepo) FindAssignmentByID(ctx context.Context, id string) (*model.TenantUserAssignment, error) {
	return f.assignment, nil
}
func (f *fakeRepo) FindAssignmentsByBranch(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error) {
	return []*model.TenantUserAssignment{testAssignment()}, nil
}
func (f *fakeRepo) UpdateAssignmentRole(ctx context.Context, id, roleID string) error {
	f.updatedRole = roleID
	return nil
}
func (f *fakeRepo) SetAssignmentActive(ctx context.Context, id string, isActive bool) error {
	f.activated = &activateCall{id: id, isActive: isActive}
	return nil
}
func (f *fakeRepo) DeleteAssignment(ctx context.Context, id string) error {
	f.deletedAssignment = id
	return nil
}
func (f *fakeRepo) CreateInvite(ctx context.Context, inv *db.BunTenantInvite) error {
	f.created = inv
	return nil
}
func (f *fakeRepo) FindPendingInvite(ctx context.Context, email, branchID string) (*model.TenantInvite, error) {
	return f.pending, nil
}
func (f *fakeRepo) FindInviteByID(ctx context.Context, id string) (*model.TenantInvite, error) {
	return f.pending, nil
}
func (f *fakeRepo) FindInviteByToken(ctx context.Context, token string) (*model.TenantInvite, error) {
	return f.byToken, nil
}
func (f *fakeRepo) InviteToken(ctx context.Context, id string) (string, error) {
	return f.tokens[id], nil
}
func (f *fakeRepo) SetInviteToken(ctx context.Context, id, token string) error {
	f.setTokens = append(f.setTokens, [2]string{id, token})
	if f.tokens == nil {
		f.tokens = map[string]string{}
	}
	f.tokens[id] = token
	return nil
}
func (f *fakeRepo) ListInvitesByBranch(ctx context.Context, branchID string) ([]*model.TenantInvite, error) {
	return nil, nil
}
func (f *fakeRepo) AcceptInvite(ctx context.Context, email, branchID string) error {
	f.accepts = append(f.accepts, [2]string{email, branchID})
	return nil
}
func (f *fakeRepo) RefreshInvite(ctx context.Context, id string) (*model.TenantInvite, error) {
	f.refreshed = append(f.refreshed, id)
	return &model.TenantInvite{ID: id, Status: "pending"}, nil
}
func (f *fakeRepo) CreateInviteTx(ctx context.Context, tx bun.Tx, inv *db.BunTenantInvite) error {
	return f.CreateInvite(ctx, inv)
}
func (f *fakeRepo) SetInviteTokenTx(ctx context.Context, tx bun.Tx, id, token string) error {
	return f.SetInviteToken(ctx, id, token)
}
func (f *fakeRepo) RefreshInviteTx(ctx context.Context, tx bun.Tx, id string) error {
	_, err := f.RefreshInvite(ctx, id)
	return err
}
func (f *fakeRepo) FindAddressByID(ctx context.Context, id string) (*db.BunAddress, error) {
	return nil, nil
}
func (f *fakeRepo) CreateAddress(ctx context.Context, addr *db.BunAddress) error {
	return nil
}
func (f *fakeRepo) UpdateAddress(ctx context.Context, id string, addr *db.BunAddress) error {
	return nil
}

func newSvc(f *fakeRepo) (*service.TenantService, *fakeOutbox, *fakeAccounts) {
	svc := service.NewTenantService(f, nil)
	m := &fakeOutbox{}
	a := &fakeAccounts{creds: &service.UserCredentials{UserID: "u9", Token: "tok", RefreshToken: "rtok", Email: "new@clinic.com"}}
	svc.MailOutbox = m
	svc.UserAccounts = a
	svc.FrontendURL = "http://front:4200"
	return svc, m, a
}

func TestCreateTenantRole(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	role, err := svc.CreateTenantRole(context.Background(), "on-call", "b1", strptr("Night cover"), false)
	if err != nil {
		t.Fatalf("CreateTenantRole: %v", err)
	}
	if role.Name != "on-call" || role.BranchID == nil || *role.BranchID != "b1" {
		t.Fatalf("role not scoped to branch: %+v", role)
	}
	if role.TenantID == nil || *role.TenantID != "t1" {
		t.Fatalf("tenant not stamped from branch: %+v", role)
	}
	if role.IsSystemRole || !role.IsActive {
		t.Fatalf("new role must be active non-system: %+v", role)
	}
	// Regression: empty ID breaks Postgres UUID columns.
	if _, err := uuid.Parse(role.ID); err != nil {
		t.Fatalf("role ID is not a UUID: %q", role.ID)
	}
	if f.createdRole != role {
		t.Fatal("expected role to be persisted via CreateRole")
	}
}

func TestCreateTenantRoleBranchNotFound(t *testing.T) {
	f := &fakeRepo{findBranch: func(ctx context.Context, id string) (*db.BunBranch, error) {
		return nil, nil
	}}
	svc, _, _ := newSvc(f)
	if _, err := svc.CreateTenantRole(context.Background(), "x", "nope", nil, false); err == nil {
		t.Fatal("expected error for unknown branch")
	}
}

func TestCreateTenantRoleStampsSystemFlag(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	role, err := svc.CreateTenantRole(context.Background(), "sys-admin", "b1", nil, true)
	if err != nil {
		t.Fatalf("CreateTenantRole: %v", err)
	}
	if !role.IsSystemRole {
		t.Fatalf("system flag must be stamped when requested: %+v", role)
	}
}

func TestRequireBranchApp(t *testing.T) {
	newLinkedSvc := func() (*service.TenantService, *fakeRepo) {
		f := &fakeRepo{branchApps: map[string]map[string]bool{"b1": {"app1": true}}}
		svc, _, _ := newSvc(f)
		return svc, f
	}

	t.Run("allows an enabled app", func(t *testing.T) {
		svc, _ := newLinkedSvc()
		if err := svc.RequireBranchApp(context.Background(), "b1", "app1"); err != nil {
			t.Fatalf("linked app should pass: %v", err)
		}
	})

	t.Run("rejects a missing link", func(t *testing.T) {
		svc, _ := newLinkedSvc()
		err := svc.RequireBranchApp(context.Background(), "b1", "other-app")
		if err == nil || !strings.Contains(err.Error(), "not enabled") {
			t.Fatalf("expected a not-enabled error, got %v", err)
		}
	})

	t.Run("rejects an unknown branch", func(t *testing.T) {
		svc, _ := newLinkedSvc()
		if err := svc.RequireBranchApp(context.Background(), "nope", "app1"); err == nil {
			t.Fatal("expected an error for a branch with no links")
		}
	})
}

func TestRequireHRApp(t *testing.T) {
	const hrID = "hr-app-id"
	const clinicID = "clinic-id"

	hrCtx := func() context.Context {
		return sharedctx.SetAppID(context.Background(), hrID)
	}
	clinicCtx := func() context.Context {
		return sharedctx.SetAppID(context.Background(), clinicID)
	}

	t.Run("resolves the HR app by catalog name, never a hardcoded UUID", func(t *testing.T) {
		f := &fakeRepo{
			appByName:  &db.BunApp{ID: hrID, Name: "hr-web"},
			branchApps: map[string]map[string]bool{"b1": {hrID: true}},
		}
		svc, _, _ := newSvc(f)
		if err := svc.RequireHRApp(hrCtx(), "b1"); err != nil {
			t.Fatalf("linked HR app should pass: %v", err)
		}
	})

	t.Run("refuses when the HR app is not installed", func(t *testing.T) {
		f := &fakeRepo{}
		svc, _, _ := newSvc(f)
		err := svc.RequireHRApp(hrCtx(), "b1")
		if err == nil || !strings.Contains(err.Error(), "not installed") {
			t.Fatalf("expected a not-installed error, got %v", err)
		}
	})

	t.Run("refuses a branch without the HR link", func(t *testing.T) {
		f := &fakeRepo{appByName: &db.BunApp{ID: hrID, Name: "hr-web"}}
		svc, _, _ := newSvc(f)
		err := svc.RequireHRApp(hrCtx(), "b1")
		if err == nil || !strings.Contains(err.Error(), "not enabled") {
			t.Fatalf("expected a not-enabled error, got %v", err)
		}
	})

	t.Run("refuses clinic app context even on an HR-linked branch", func(t *testing.T) {
		f := &fakeRepo{
			appByName:  &db.BunApp{ID: hrID, Name: "hr-web"},
			branchApps: map[string]map[string]bool{"b1": {hrID: true, clinicID: true}},
		}
		svc, _, _ := newSvc(f)
		err := svc.RequireHRApp(clinicCtx(), "b1")
		if err == nil || !strings.Contains(err.Error(), "HR app context required") {
			t.Fatalf("expected an HR-context error, got %v", err)
		}
	})

	t.Run("refuses requests with no app context at all", func(t *testing.T) {
		f := &fakeRepo{
			appByName:  &db.BunApp{ID: hrID, Name: "hr-web"},
			branchApps: map[string]map[string]bool{"b1": {hrID: true}},
		}
		svc, _, _ := newSvc(f)
		if err := svc.RequireHRApp(context.Background(), "b1"); err == nil {
			t.Fatal("expected an error for missing app context")
		}
	})
}

func TestListMyBranchAppsScopesToCallerBranches(t *testing.T) {
	f := &fakeRepo{
		userAssignments: []*model.TenantUserAssignment{
			{ID: "a1", UserID: "u1", Branch: &db.BunBranch{ID: "b1"}, IsActive: true},
			{ID: "a2", UserID: "u1", Branch: &db.BunBranch{ID: "b2"}, IsActive: false},
			{ID: "a3", UserID: "u1", Branch: nil, IsActive: true},
		},
		branchAppLinks: []*db.BunBranchApp{
			{BranchID: "b1", AppID: "clinic-app", IsPrimary: true, IsActive: true},
			{BranchID: "b1", AppID: "hr-app", IsActive: true},
		},
	}
	svc, _, _ := newSvc(f)

	links, err := svc.ListMyBranchApps(sharedctx.SetUserID(context.Background(), "u1"))
	if err != nil {
		t.Fatalf("ListMyBranchApps: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("expected only b1 links, got %+v", links)
	}
	for _, l := range links {
		if l.BranchID != "b1" {
			t.Fatalf("link leaked from another branch: %+v", l)
		}
	}
}

func TestListMyBranchAppsRequiresLogin(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	if _, err := svc.ListMyBranchApps(context.Background()); err == nil {
		t.Fatal("expected an error for anonymous callers")
	}
}

func TestEnableDisableBranchApp(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	if err := svc.EnableBranchApp(context.Background(), "b1", "hr-app-id", false); err != nil {
		t.Fatalf("EnableBranchApp: %v", err)
	}
	if err := svc.RequireBranchApp(context.Background(), "b1", "hr-app-id"); err != nil {
		t.Fatalf("enabled app should pass: %v", err)
	}
	if len(f.enabledApps) != 1 || f.enabledApps[0].primary {
		t.Fatalf("enable call must be recorded with primary=false: %+v", f.enabledApps)
	}

	if err := svc.DisableBranchApp(context.Background(), "b1", "hr-app-id"); err != nil {
		t.Fatalf("DisableBranchApp: %v", err)
	}
	if err := svc.RequireBranchApp(context.Background(), "b1", "hr-app-id"); err == nil {
		t.Fatal("disabled app must no longer pass")
	}
}

func TestSetRolePermissionsResolvesResourceActionRefs(t *testing.T) {
	f := &fakeRepo{
		appByName: &db.BunApp{ID: "app1", Name: "clinic-web", DisplayName: "Clinic"},
		listPerms: func(branchID string) ([]*db.BunTenantPermission, error) {
			if branchID != "b1" {
				t.Fatalf("lookup scoped to role branch, got %q", branchID)
			}
			return []*db.BunTenantPermission{
				{ID: "p-patient-read", Resource: "patient", Action: "read"},
				{ID: "p-patient-write", Resource: "patient", Action: "write"},
			}, nil
		},
	}
	svc, _, _ := newSvc(f)

	if _, err := svc.SetRolePermissions(context.Background(), "r1", []string{"patient:read", "patient:write"}); err != nil {
		t.Fatalf("SetRolePermissions: %v", err)
	}
	if len(f.replacedPerms) != 2 || f.replacedPerms[0] != "p-patient-read" || f.replacedPerms[1] != "p-patient-write" {
		t.Fatalf("refs not resolved to IDs: %v", f.replacedPerms)
	}
}

func TestSetRolePermissionsEmptyDeniesAll(t *testing.T) {
	// An explicitly empty grant list (the UI sends this when every module is
	// set to "none") must wipe everything, including record-level grants the
	// matrix does not model. Otherwise a role could never be locked out.
	f := &fakeRepo{
		appByName: &db.BunApp{ID: "app1", Name: "clinic-web", DisplayName: "Clinic"},
		permsByRole: map[string][]*db.BunTenantPermission{
			"r1": {
				{ID: "p-patient", Resource: "patient", Action: "read"},
				{ID: "p-dash", Resource: "dashboard", Action: "access"},
			},
		},
	}
	svc, _, _ := newSvc(f)
	if _, err := svc.SetRolePermissions(context.Background(), "r1", []string{}); err != nil {
		t.Fatalf("SetRolePermissions: %v", err)
	}
	if f.replacedPerms == nil {
		t.Fatal("expected ReplaceRolePermissions to be called even for deny-all")
	}
	if len(f.replacedPerms) != 0 {
		t.Fatalf("deny-all must clear every grant, kept: %v", f.replacedPerms)
	}
}

func TestSetRolePermissionsUnknownRef(t *testing.T) {
	f := &fakeRepo{
		appByName: &db.BunApp{ID: "app1", Name: "clinic-web", DisplayName: "Clinic"},
		listPerms: func(branchID string) ([]*db.BunTenantPermission, error) {
			return []*db.BunTenantPermission{{ID: "p1", Resource: "patient", Action: "read"}}, nil
		},
	}
	svc, _, _ := newSvc(f)
	// "frobnicate" is not a seeded definition, so even the self-healing
	// catalog ensure cannot resolve it.
	if _, err := svc.SetRolePermissions(context.Background(), "r1", []string{"frobnicate:read"}); err == nil {
		t.Fatal("expected error for unknown permission ref")
	}
	if f.replacedPerms != nil {
		t.Fatal("must not persist on resolution failure")
	}
}

func TestSetRolePermissionsPreservesUnmanagedPermissions(t *testing.T) {
	f := &fakeRepo{
		appByName: &db.BunApp{ID: "app1", Name: "clinic-web", DisplayName: "Clinic"},
		listPerms: func(branchID string) ([]*db.BunTenantPermission, error) {
			return []*db.BunTenantPermission{{ID: "p-pat-access", Resource: "patients", Action: "access"}}, nil
		},
		permsByRole: map[string][]*db.BunTenantPermission{
			"r1": {{ID: "p-soap", Resource: "soap_note", Action: "read"}},
		},
	}
	svc, _, _ := newSvc(f)
	if _, err := svc.SetRolePermissions(context.Background(), "r1", []string{"patients:access"}); err != nil {
		t.Fatalf("SetRolePermissions: %v", err)
	}
	if len(f.replacedPerms) != 2 || f.replacedPerms[0] != "p-soap" || f.replacedPerms[1] != "p-pat-access" {
		t.Fatalf("unmanaged permissions must survive a save: %v", f.replacedPerms)
	}
}

func TestSetRolePermissionsAcceptsUUIDs(t *testing.T) {
	f := &fakeRepo{
		appByName: &db.BunApp{ID: "app1", Name: "clinic-web", DisplayName: "Clinic"},
		findPerm: func(ctx context.Context, id string) (*db.BunTenantPermission, error) {
			if id != "p-uuid-1" {
				return nil, nil
			}
			return &db.BunTenantPermission{ID: id}, nil
		}}
	svc, _, _ := newSvc(f)
	if _, err := svc.SetRolePermissions(context.Background(), "r1", []string{"p-uuid-1"}); err != nil {
		t.Fatalf("SetRolePermissions: %v", err)
	}
	if len(f.replacedPerms) != 1 || f.replacedPerms[0] != "p-uuid-1" {
		t.Fatalf("UUID passthrough broken: %v", f.replacedPerms)
	}
}

func TestSetRolePermissionsRoleNotFound(t *testing.T) {
	f := &fakeRepo{findRole: func(ctx context.Context, id string) (*db.BunTenantRole, error) {
		return nil, nil
	}}
	svc, _, _ := newSvc(f)
	if _, err := svc.SetRolePermissions(context.Background(), "nope", []string{"patient:read"}); err == nil {
		t.Fatal("expected error for unknown role")
	}
}

func TestSeedBranchDefaultsBlueprintRolesAndMappings(t *testing.T) {
	roles, perms, grants := testAppBlueprints()
	mapped := map[string][]string{}
	f := &fakeRepo{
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
	// Every blueprint definition must be ensured.
	if len(f.createdPerms) != len(perms) {
		t.Fatalf("expected %d permission definitions, got %d", len(perms), len(f.createdPerms))
	}
	// createdPerms carry branch linkage for the seeded branch.
	for _, p := range f.createdPerms {
		if p.BranchID == nil || *p.BranchID != "b1" {
			t.Fatalf("permission %s not linked to branch b1", p.ID)
		}
	}
	// branch_admin (created during seeding) maps the whole catalog,
	// including page-module definitions like admin.templates.
	adminID := ""
	if f.createdRole != nil {
		adminID = f.createdRole.ID
	}
	adminMapped := mapped[adminID]
	byRef := map[string]string{}
	for _, p := range f.createdPerms {
		byRef[p.Resource+"\x00"+p.Action+"\x00"+p.Scope] = p.ID
	}
	if len(adminMapped) != len(perms) {
		t.Fatalf("branch_admin mapped %d perms, want %d", len(adminMapped), len(perms))
	}
	for _, want := range []string{"assessments\x00delete\x00branch", "admin.templates\x00write\x00branch"} {
		found := false
		for _, id := range adminMapped {
			if id == byRef[want] {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("branch_admin mapping missing %q", want)
		}
	}
	// therapist (pre-existing stub r1, no permissions) gets exactly its
	// blueprint grants: patient/appointment read+write and full assessments.
	therapistMapped := mapped["r1"]
	if len(therapistMapped) != 8 {
		t.Fatalf("therapist mapped %d perms, want 8: %v", len(therapistMapped), therapistMapped)
	}
	for _, action := range []string{"access", "read", "write", "delete"} {
		if !containsString(therapistMapped, byRef["assessments\x00"+action+"\x00branch"]) {
			t.Fatalf("therapist mapping missing assessments %q", action)
		}
	}
	if containsString(therapistMapped, byRef["admin.templates\x00read\x00branch"]) {
		t.Fatal("therapist mapping must not include admin.templates")
	}
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestInviteCreatesPendingInviteAndSendsLink(t *testing.T) {
	f := &fakeRepo{}
	svc, m, _ := newSvc(f)

	ok, err := svc.InviteUser(context.Background(), "  New@clinic.com ", "b1", "r1")
	if err != nil || !ok {
		t.Fatalf("InviteUser: ok=%v err=%v", ok, err)
	}
	if f.created == nil {
		t.Fatal("expected pending invite to be created")
	}
	if f.created.Email != "new@clinic.com" {
		t.Fatalf("email not normalized: %q", f.created.Email)
	}
	if f.created.Status != "pending" || f.created.BranchID != "b1" || f.created.TenantID != "t1" || f.created.RoleID != "r1" {
		t.Fatalf("invite fields wrong: %+v", f.created)
	}
	if f.created.Token == nil || len(*f.created.Token) < 32 {
		t.Fatal("invite must carry a secure token for the email link")
	}
	if _, err := uuid.Parse(f.created.ID); err != nil {
		t.Fatalf("invite ID is not a UUID: %q", f.created.ID)
	}
	if f.upserted != nil {
		t.Fatal("no assignment should exist before acceptance")
	}
	if len(m.enqueued) != 1 {
		t.Fatalf("expected one invite email, got %d", len(m.enqueued))
	}
	if m.enqueued[0].ToAddr != "new@clinic.com" {
		t.Fatalf("email to wrong address: %q", m.enqueued[0].ToAddr)
	}
	if !strings.Contains(m.enqueued[0].Body, *f.created.Token) || !strings.Contains(m.enqueued[0].Body, "/auth/accept-invite?token=") {
		t.Fatalf("email body missing invite link: %q", m.enqueued[0].Body)
	}
}

func TestInviteRefreshesExistingPending(t *testing.T) {
	f := &fakeRepo{
		pending: testInvite(),
		tokens:  map[string]string{"inv1": "tok-abc"},
	}
	svc, m, _ := newSvc(f)

	if _, err := svc.InviteUser(context.Background(), "new@clinic.com", "b1", "r1"); err != nil {
		t.Fatalf("InviteUser: %v", err)
	}
	if len(f.refreshed) != 1 || f.refreshed[0] != "inv1" {
		t.Fatalf("expected pending invite refresh: %v", f.refreshed)
	}
	if f.created != nil {
		t.Fatal("must not duplicate pending invites")
	}
	if len(m.enqueued) != 1 || !strings.Contains(m.enqueued[0].Body, "tok-abc") {
		t.Fatal("resent email must reuse the existing link token")
	}
}

func TestInviteBackfillsMissingToken(t *testing.T) {
	f := &fakeRepo{pending: testInvite()} // tokens map empty: legacy row
	svc, m, _ := newSvc(f)

	if _, err := svc.InviteUser(context.Background(), "new@clinic.com", "b1", "r1"); err != nil {
		t.Fatalf("InviteUser: %v", err)
	}
	if len(f.setTokens) != 1 || f.setTokens[0][0] != "inv1" || f.setTokens[0][1] == "" {
		t.Fatalf("expected token backfill: %v", f.setTokens)
	}
	if len(m.enqueued) != 1 || !strings.Contains(m.enqueued[0].Body, f.setTokens[0][1]) {
		t.Fatal("email must carry the backfilled token")
	}
}

func TestInviteValidation(t *testing.T) {
	svc, _, _ := newSvc(&fakeRepo{})
	if _, err := svc.InviteUser(context.Background(), "   ", "b1", "r1"); err == nil {
		t.Fatal("expected error for blank email")
	}
}

func TestInviteRejectsForeignRole(t *testing.T) {
	other := testRole()
	other.BranchID = strptr("other-branch")
	f := &fakeRepo{findRole: func(ctx context.Context, id string) (*db.BunTenantRole, error) {
		return other, nil
	}}
	svc, _, _ := newSvc(f)
	if _, err := svc.InviteUser(context.Background(), "a@b.com", "b1", "r1"); err == nil {
		t.Fatal("expected error for role from another branch")
	}
}

func TestInviteOutboxFailureRollsBackInvite(t *testing.T) {
	// The invite write and the outbox row are ONE transaction: if the mail
	// obligation cannot be recorded, the invite must not persist either.
	f := &fakeRepo{}
	svc, m, _ := newSvc(f)
	m.err = fmt.Errorf("outbox down")
	if _, err := svc.InviteUser(context.Background(), "a@b.com", "b1", "r1"); err == nil {
		t.Fatal("expected error when the outbox cannot accept the mail row")
	}
	if f.created != nil {
		t.Fatal("invite must roll back together with the outbox row")
	}
	if len(m.enqueued) != 0 {
		t.Fatalf("no mail row may survive the failed write: %v", m.enqueued)
	}
}

func TestAcceptInvite(t *testing.T) {
	f := &fakeRepo{byToken: testInvite()}
	svc, _, a := newSvc(f)

	out, err := svc.AcceptInvite(context.Background(), "tok-abc", "New Doc", "secret123")
	if err != nil {
		t.Fatalf("AcceptInvite: %v", err)
	}
	if len(a.calls) != 1 || a.calls[0] != [3]string{"tok-abc", "New Doc", "secret123"} {
		t.Fatalf("expected single user-service accept call: %v", a.calls)
	}
	if f.upserted == nil || f.upserted.userID != "u9" || f.upserted.branchID != "b1" || f.upserted.tenantID != "t1" || f.upserted.roleID != "r1" {
		t.Fatalf("assignment not created: %+v", f.upserted)
	}
	if len(f.accepts) != 1 || f.accepts[0] != [2]string{"new@clinic.com", "b1"} {
		t.Fatalf("invite not accepted: %v", f.accepts)
	}
	if out.Token != "tok" || out.RefreshToken != "rtok" || out.UserID != "u9" || out.Email != "new@clinic.com" {
		t.Fatalf("payload wrong: %+v", out)
	}
}

func TestAcceptInviteValidation(t *testing.T) {
	f := &fakeRepo{byToken: testInvite()}
	svc, _, _ := newSvc(f)

	if _, err := svc.AcceptInvite(context.Background(), "tok", "  ", "secret123"); err == nil {
		t.Fatal("expected error for blank name")
	}
	if _, err := svc.AcceptInvite(context.Background(), "tok", "Doc", "123"); err == nil {
		t.Fatal("expected error for short password")
	}
	f.byToken = nil
	if _, err := svc.AcceptInvite(context.Background(), "bad", "Doc", "secret123"); err == nil {
		t.Fatal("expected error for unknown token")
	}
}

func TestAcceptInviteAccountError(t *testing.T) {
	f := &fakeRepo{byToken: testInvite()}
	svc, _, a := newSvc(f)
	a.err = fmt.Errorf("email already registered with a different password")
	if _, err := svc.AcceptInvite(context.Background(), "tok", "Doc", "secret123"); err == nil {
		t.Fatal("expected account error to propagate")
	}
	if f.upserted != nil {
		t.Fatal("must not assign without an account")
	}
}

func TestResendInvite(t *testing.T) {
	f := &fakeRepo{pending: testInvite(), tokens: map[string]string{"inv1": "tok-abc"}}
	svc, m, _ := newSvc(f)

	inv, err := svc.ResendInvite(context.Background(), "inv1")
	if err != nil || inv.ID != "inv1" {
		t.Fatalf("ResendInvite: %+v %v", inv, err)
	}
	if len(m.enqueued) != 1 || !strings.Contains(m.enqueued[0].Body, "tok-abc") {
		t.Fatal("resend must re-email the invite link")
	}

	f.pending = &model.TenantInvite{ID: "inv1", Status: "accepted"}
	if _, err := svc.ResendInvite(context.Background(), "inv1"); err == nil {
		t.Fatal("expected error resending accepted invite")
	}

	f.pending = nil
	if _, err := svc.ResendInvite(context.Background(), "missing"); err == nil {
		t.Fatal("expected error for unknown invite")
	}
}

func TestUpdateAssignment(t *testing.T) {
	f := &fakeRepo{assignment: testAssignment()}
	svc, _, _ := newSvc(f)
	updated, err := svc.UpdateAssignment(context.Background(), "a1", "r1")
	if err != nil || updated == nil {
		t.Fatalf("UpdateAssignment: %+v %v", updated, err)
	}
	if f.updatedRole != "r1" {
		t.Fatalf("role not updated: %q", f.updatedRole)
	}
}

func TestUpdateAssignmentGuards(t *testing.T) {
	f := &fakeRepo{assignment: nil}
	svc, _, _ := newSvc(f)
	if _, err := svc.UpdateAssignment(context.Background(), "missing", "r1"); err == nil {
		t.Fatal("expected error for unknown assignment")
	}

	other := testRole()
	other.BranchID = strptr("other-branch")
	f = &fakeRepo{
		assignment: testAssignment(),
		findRole: func(ctx context.Context, id string) (*db.BunTenantRole, error) {
			return other, nil
		},
	}
	svc, _, _ = newSvc(f)
	if _, err := svc.UpdateAssignment(context.Background(), "a1", "r1"); err == nil {
		t.Fatal("expected error for foreign-branch role")
	}
}

func TestSetAssignmentActive(t *testing.T) {
	f := &fakeRepo{assignment: testAssignment()}
	svc, _, _ := newSvc(f)
	updated, err := svc.SetAssignmentActive(context.Background(), "a1", false)
	if err != nil || updated == nil {
		t.Fatalf("SetAssignmentActive: %+v %v", updated, err)
	}
	if f.activated == nil || f.activated.id != "a1" || f.activated.isActive {
		t.Fatalf("activation not persisted: %+v", f.activated)
	}
}

func TestDeactivateUserBranchAssignmentsScopesToBranch(t *testing.T) {
	other := testAssignment()
	other.ID = "a2"
	other.Branch = &db.BunBranch{ID: "b2", Name: "Branch 2"}
	inactive := testAssignment()
	inactive.ID = "a3"
	inactive.IsActive = false
	f := &fakeRepo{byUserTenant: []*model.TenantUserAssignment{testAssignment(), other, inactive}}
	svc, _, _ := newSvc(f)

	ctx := sharedctx.SetTenantID(context.Background(), "t1")
	if err := svc.DeactivateUserBranchAssignments(ctx, "u1", "b1"); err != nil {
		t.Fatalf("DeactivateUserBranchAssignments: %v", err)
	}
	if f.activated == nil || f.activated.id != "a1" || f.activated.isActive {
		t.Fatalf("only the active b1 assignment must be suspended: %+v", f.activated)
	}
}

func TestDeactivateUserBranchAssignmentsRequiresTenant(t *testing.T) {
	f := &fakeRepo{}
	svc, _, _ := newSvc(f)

	if err := svc.DeactivateUserBranchAssignments(context.Background(), "u1", "b1"); err == nil {
		t.Fatal("expected an error without tenant context")
	}
}

// TestSetAssignmentActive_SelfBlocked asserts a user cannot deactivate (or
// reactivate) their own branch assignment — the user-management toggle must
// never lock out the caller's own account. The repo write must not happen.
func TestSetAssignmentActive_SelfBlocked(t *testing.T) {
	selfID := uuid.New().String()
	own := testAssignment()
	own.ID = "own-1"
	own.UserID = selfID
	f := &fakeRepo{assignment: own}
	svc, _, _ := newSvc(f)

	ctx := sharedctx.SetUserID(context.Background(), selfID)
	for _, active := range []bool{false, true} {
		if _, err := svc.SetAssignmentActive(ctx, "own-1", active); err == nil {
			t.Fatalf("expected error when toggling own assignment isActive=%v", active)
		} else if !strings.Contains(err.Error(), "own assignment") {
			t.Fatalf("expected self-block error, got: %v", err)
		}
	}
	if f.activated != nil {
		t.Fatalf("repo SetAssignmentActive called for own assignment: %+v", f.activated)
	}
}

// TestSetAssignmentActive_OtherUserAllowed asserts toggling someone else's
// assignment still works when the caller is authenticated.
func TestSetAssignmentActive_OtherUserAllowed(t *testing.T) {
	other := testAssignment()
	other.ID = "other-1"
	other.UserID = uuid.New().String()
	f := &fakeRepo{assignment: other}
	svc, _, _ := newSvc(f)

	ctx := sharedctx.SetUserID(context.Background(), uuid.New().String())
	updated, err := svc.SetAssignmentActive(ctx, "other-1", false)
	if err != nil || updated == nil {
		t.Fatalf("SetAssignmentActive: %+v %v", updated, err)
	}
	if f.activated == nil || f.activated.id != "other-1" || f.activated.isActive {
		t.Fatalf("activation not persisted: %+v", f.activated)
	}
}

func TestListPassthroughs(t *testing.T) {
	svc, _, _ := newSvc(&fakeRepo{assignment: testAssignment()})
	if _, err := svc.GetRolesByBranch(context.Background(), "b1"); err != nil {
		t.Fatalf("GetRolesByBranch: %v", err)
	}
	if _, err := svc.ListPermissions(context.Background(), "b1"); err != nil {
		t.Fatalf("ListPermissions: %v", err)
	}
	if _, err := svc.ListInvitesByBranch(context.Background(), "b1"); err != nil {
		t.Fatalf("ListInvitesByBranch: %v", err)
	}
	if _, err := svc.ListAssignmentsByBranch(context.Background(), "b1"); err != nil {
		t.Fatalf("ListAssignmentsByBranch: %v", err)
	}
	if _, err := svc.InviteByToken(context.Background(), "tok"); err != nil {
		t.Fatalf("InviteByToken: %v", err)
	}
}

func TestGetRolesByBranchLoadsPermissionsInOneBatch(t *testing.T) {
	permission := &db.BunTenantPermission{ID: "p1", Resource: "patients", Action: "access"}
	repo := &fakeRepo{
		permissionsByRoles: map[string][]*db.BunTenantPermission{"r1": {permission}},
	}
	svc, _, _ := newSvc(repo)

	roles, err := svc.GetRolesByBranch(context.Background(), "b1")
	if err != nil {
		t.Fatalf("GetRolesByBranch: %v", err)
	}
	if len(repo.permissionRoleIDs) != 1 || repo.permissionRoleIDs[0] != "r1" {
		t.Fatalf("expected one batched role permission lookup, got %v", repo.permissionRoleIDs)
	}
	if len(roles) != 1 || len(roles[0].Permissions) != 1 || roles[0].Permissions[0].ID != permission.ID {
		t.Fatalf("role permissions not attached: %+v", roles)
	}
}

func TestGetAssignmentsByUserWithPermissionsLoadsUniqueRoles(t *testing.T) {
	repo := &fakeRepo{
		userAssignments: []*model.TenantUserAssignment{
			testAssignment(),
			testAssignment(),
		},
		permissionsByRoles: map[string][]*db.BunTenantPermission{"r1": {{ID: "p1"}}},
	}
	svc, _, _ := newSvc(repo)

	assignments, err := svc.GetAssignmentsByUserWithPermissions(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetAssignmentsByUserWithPermissions: %v", err)
	}
	if len(repo.permissionRoleIDs) != 1 || repo.permissionRoleIDs[0] != "r1" {
		t.Fatalf("expected duplicate role IDs to be deduplicated, got %v", repo.permissionRoleIDs)
	}
	for _, assignment := range assignments {
		if len(assignment.Role.Permissions) != 1 || assignment.Role.Permissions[0].ID != "p1" {
			t.Fatalf("role permissions not attached: %+v", assignment.Role)
		}
	}
}
