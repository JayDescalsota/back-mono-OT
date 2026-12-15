package service

// This file holds platform-admin operations: creating clients (tenants) and
// branches, toggling their status, and seeding a branch's default roles and
// permissions. These mirror the seed migration 02_02_tenant_data so a branch
// created at runtime looks exactly like a seeded one.
//
// Authorization lives OUTSIDE this service (in the GraphQL resolvers via
// UserService.RequireSuperAdmin). This service owns the tenants tables and
// must never touch the users tables — same rule as the rest of this package.

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/clinicmanager/services/tenant/db"
	"github.com/clinicmanager/services/tenant/graph/model"
	"github.com/clinicmanager/shared/cache"
	sharedctx "github.com/clinicmanager/shared/context"
)

// Tenant statuses. "disabled" hides the client from new work without
// deleting rows (assignments, history, and invites stay intact).
const (
	TenantStatusActive   = "active"
	TenantStatusDisabled = "disabled"
)

var validTenantStatuses = map[string]bool{TenantStatusActive: true, TenantStatusDisabled: true}

// slugFormat keeps slugs URL-safe: lowercase letters, numbers, hyphens.
var slugFormat = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// CreateTenant registers a new client. The slug is the client's URL-safe
// handle and must be unique across all tenants.
func (s *TenantService) CreateTenant(ctx context.Context, name, slug string, domain *string) (*db.BunTenant, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("client name is required")
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		return nil, fmt.Errorf("slug is required")
	}
	if !slugFormat.MatchString(slug) {
		return nil, fmt.Errorf("slug must be lowercase letters, numbers, and hyphens only")
	}
	if existing, err := s.tenantRepo.FindTenantBySlug(ctx, slug); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, fmt.Errorf("slug %q is already taken", slug)
	}
	tenant := &db.BunTenant{
		ID:     uuid.NewString(),
		Name:   name,
		Slug:   slug,
		Domain: domain,
		Status: TenantStatusActive,
	}
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		tenant.CreatedBy = &ct.UserID
		tenant.UpdatedBy = &ct.UserID
	}
	if err := s.tenantRepo.CreateTenant(ctx, tenant); err != nil {
		return nil, err
	}
	return tenant, nil
}

// ListTenants returns all clients, optionally filtered by a case-insensitive
// name/slug search. Tenant counts stay small, so filtering and paging happen
// in memory rather than in SQL.
func (s *TenantService) ListTenants(ctx context.Context, search string, limit, offset int) ([]*db.BunTenant, error) {
	all, err := s.tenantRepo.ListTenants(ctx)
	if err != nil {
		return nil, err
	}
	search = strings.ToLower(strings.TrimSpace(search))
	filtered := all[:0:0]
	for _, t := range all {
		if search != "" &&
			!strings.Contains(strings.ToLower(t.Name), search) &&
			!strings.Contains(strings.ToLower(t.Slug), search) {
			continue
		}
		filtered = append(filtered, t)
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= len(filtered) {
		return []*db.BunTenant{}, nil
	}
	filtered = filtered[offset:]
	if limit > 0 && limit < len(filtered) {
		filtered = filtered[:limit]
	}
	return filtered, nil
}

// SetTenantStatus flips a client between active and disabled. Disabled
// clients keep every row (branches, assignments, history) — nothing is deleted.
func (s *TenantService) SetTenantStatus(ctx context.Context, id, status string) (*db.BunTenant, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if !validTenantStatuses[status] {
		return nil, fmt.Errorf("status must be %q or %q", TenantStatusActive, TenantStatusDisabled)
	}
	tenant, err := s.tenantRepo.FindTenantByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if tenant == nil {
		return nil, fmt.Errorf("client not found")
	}
	tenant.Status = status
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		tenant.UpdatedBy = &ct.UserID
	}
	if err := s.tenantRepo.UpdateTenant(ctx, id, tenant); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, "tenant:tenant:"+id)
	return tenant, nil
}

// DefaultAppName is the apps-catalog name assigned to branches created
// without an explicit app (resolves to the Clinic web app).
const DefaultAppName = "clinic-web"

// ResolveAppID validates an explicit app ID, or falls back to the default
// app when empty. It returns an error for unknown app IDs so branches can
// never point outside the apps catalog.
func (s *TenantService) ResolveAppID(ctx context.Context, appID string) (string, error) {
	if strings.TrimSpace(appID) == "" {
		def, err := s.tenantRepo.FindAppByName(ctx, DefaultAppName)
		if err != nil {
			return "", err
		}
		if def == nil {
			return "", fmt.Errorf("default app %q not found", DefaultAppName)
		}
		return def.ID, nil
	}
	app, err := s.tenantRepo.FindAppByID(ctx, appID)
	if err != nil {
		return "", err
	}
	if app == nil {
		return "", fmt.Errorf("app not found")
	}
	return app.ID, nil
}

// GetAppByID returns one row from the platform apps catalog.
func (s *TenantService) GetAppByID(ctx context.Context, id string) (*db.BunApp, error) {
	if strings.TrimSpace(id) == "" {
		return nil, nil
	}
	return s.tenantRepo.FindAppByID(ctx, id)
}

// ListApps returns the whole apps catalog in seed order.
func (s *TenantService) ListApps(ctx context.Context) ([]*db.BunApp, error) {
	return s.tenantRepo.ListApps(ctx)
}

// CreateBranch adds a branch to a client and seeds its default roles and
// permissions, so the branch is usable immediately (same contents as the
// 02_02 seed migration produces for seeded branches).
func (s *TenantService) CreateBranch(ctx context.Context, tenantID, name, timezone string, phone *string, appID string) (*db.BunBranch, error) {
	tenant, err := s.tenantRepo.FindTenantByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if tenant == nil {
		return nil, fmt.Errorf("client not found")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("branch name is required")
	}
	timezone = strings.TrimSpace(timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	resolvedAppID, err := s.ResolveAppID(ctx, appID)
	if err != nil {
		return nil, err
	}
	branch := &db.BunBranch{
		ID:                uuid.NewString(),
		TenantID:          tenantID,
		Name:              name,
		Timezone:          timezone,
		Phone:             phone,
		IsActive:          true,
		AppID:             resolvedAppID,
		MeasurementSystem: "metric",
	}
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		branch.CreatedBy = &ct.UserID
		branch.UpdatedBy = &ct.UserID
	}
	if err := s.tenantRepo.CreateBranch(ctx, branch); err != nil {
		return nil, err
	}
	// Link the branch to its apps: the requested app as primary, plus HR
	// (every branch always has the HR app). Missing HR catalog rows are
	// tolerated so branch creation never depends on seed order.
	if err := s.tenantRepo.EnableBranchApp(ctx, branch.ID, resolvedAppID, true); err != nil {
		return nil, err
	}
	if hrApp, err := s.tenantRepo.FindAppByName(ctx, HRAppName); err != nil {
		return nil, err
	} else if hrApp != nil && hrApp.ID != resolvedAppID {
		if err := s.tenantRepo.EnableBranchApp(ctx, branch.ID, hrApp.ID, false); err != nil {
			return nil, err
		}
	}
	if _, err := s.SeedBranchDefaults(ctx, branch.ID); err != nil {
		return nil, err
	}
	return branch, nil
}

// SetBranchActive enables or disables a branch. Disabled branches keep every
// row — staff assignments and history stay intact.
func (s *TenantService) SetBranchActive(ctx context.Context, id string, isActive bool) (*db.BunBranch, error) {
	branch, err := s.tenantRepo.FindBranchByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if branch == nil {
		return nil, fmt.Errorf("branch not found")
	}
	branch.IsActive = isActive
	if err := s.tenantRepo.UpdateBranch(ctx, id, branch); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, "tenant:branch:"+id)
	return branch, nil
}

// ListBranchesByTenant returns every branch of one client.
func (s *TenantService) ListBranchesByTenant(ctx context.Context, tenantID string) ([]*db.BunBranch, error) {
	return s.tenantRepo.FindBranchesByTenant(ctx, tenantID)
}

// RemoveAssignment deletes a branch assignment, fully detaching the account
// from the branch. Prefer this over deactivation when the association itself
// was a mistake (wrong person, wrong branch); the person keeps their login
// and every other assignment untouched.
func (s *TenantService) RemoveAssignment(ctx context.Context, id string) error {
	existing, err := s.tenantRepo.FindAssignmentByID(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("assignment not found")
	}
	return s.tenantRepo.DeleteAssignment(ctx, id)
}

// DeactivateUserBranchAssignments suspends every active assignment a user
// holds on one branch of a tenant. HR calls this when terminating employment
// (HR-wins roster sync): clinic access drops immediately, while the login
// and other branches stay untouched.
func (s *TenantService) DeactivateUserBranchAssignments(ctx context.Context, userID, branchID string) error {
	tctx := sharedctx.FromContext(ctx)
	if tctx.TenantID == "" {
		return fmt.Errorf("tenant not identified")
	}
	assignments, err := s.tenantRepo.FindAssignmentsByUserAndTenant(ctx, userID, tctx.TenantID)
	if err != nil {
		return err
	}
	for _, a := range assignments {
		if a == nil || !a.IsActive || a.Branch == nil || a.Branch.ID != branchID {
			continue
		}
		if err := s.tenantRepo.SetAssignmentActive(ctx, a.ID, false); err != nil {
			return err
		}
		s.cacheDel(ctx, cache.Key("tenant", "assignments", userID))
	}
	return nil
}

// AssignUserToBranch puts an existing account straight onto a branch role.
// Unlike InviteUser there is no email round-trip: platform admins onboarding
// a new client already verified the person, so the assignment is immediate.
// The role must belong to the branch (same rule as invites).
func (s *TenantService) AssignUserToBranch(ctx context.Context, userID, branchID, roleID string) (*model.TenantUserAssignment, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("user is required")
	}
	branch, err := s.tenantRepo.FindBranchByID(ctx, branchID)
	if err != nil {
		return nil, err
	}
	if branch == nil {
		return nil, fmt.Errorf("branch not found")
	}
	role, err := s.tenantRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, fmt.Errorf("role not found")
	}
	if err := checkRoleForBranch(role, branch); err != nil {
		return nil, err
	}
	var assignedBy *string
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		assignedBy = &ct.UserID
	}
	existing, err := s.tenantRepo.FindAssignmentsByUserAndTenant(ctx, userID, branch.TenantID)
	if err != nil {
		return nil, err
	}
	for _, a := range existing {
		if a != nil && a.IsActive && a.Branch != nil && a.Branch.ID == branchID && a.Role != nil && a.Role.ID == roleID {
			return nil, fmt.Errorf("user already has this role on this branch")
		}
	}
	if err := s.tenantRepo.UpsertAssignment(ctx, userID, branchID, branch.TenantID, roleID, assignedBy); err != nil {
		return nil, err
	}
	// Read back the full assignment (with branch/tenant/role names) for the response.
	byUser, err := s.tenantRepo.FindAssignmentsByUserAndTenant(ctx, userID, branch.TenantID)
	if err != nil {
		return nil, err
	}
	for _, a := range byUser {
		if a.Branch.ID == branchID && a.Role.ID == roleID {
			return a, nil
		}
	}
	return nil, fmt.Errorf("assignment not found after write")
}

// resolveBranchAppID returns the blueprint app for a branch, falling back to
// the default app when the branch predates app linkage.
func (s *TenantService) resolveBranchAppID(ctx context.Context, branch *db.BunBranch) (string, error) {
	if strings.TrimSpace(branch.AppID) != "" {
		return branch.AppID, nil
	}
	return s.ResolveAppID(ctx, "")
}

// ensurePermissionDefinitions creates any missing permission definitions
// for the branch from every enabled app's blueprint and returns the branch's
// full definition list. Idempotent: existing definitions are reused, so it is
// safe to call on any branch, new or old — including right before
// resolving permission refs for a role save.
func (s *TenantService) ensurePermissionDefinitions(ctx context.Context, branch *db.BunBranch) ([]*db.BunTenantPermission, error) {
	appIDs, err := s.enabledAppIDs(ctx, branch)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	allPerms := []*db.BunTenantPermission{}
	for _, appID := range appIDs {
		perms, err := s.ensureAppPermissionDefinitions(ctx, branch, appID)
		if err != nil {
			return nil, err
		}
		for _, p := range perms {
			key := p.ID
			if key == "" {
				key = p.Resource + "\x00" + p.Action + "\x00" + p.Scope
			}
			if !seen[key] {
				seen[key] = true
				allPerms = append(allPerms, p)
			}
		}
	}
	return allPerms, nil
}

// ensureAppPermissionDefinitions is the single-app core of
// ensurePermissionDefinitions: create the app's missing blueprint permission
// definitions and return the branch's full definition list.
func (s *TenantService) ensureAppPermissionDefinitions(ctx context.Context, branch *db.BunBranch, appID string) ([]*db.BunTenantPermission, error) {
	var actor *string
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		actor = &ct.UserID
	}
	blueprints, err := s.tenantRepo.ListAppPermissions(ctx, appID)
	if err != nil {
		return nil, err
	}
	existing, err := s.tenantRepo.ListPermissions(ctx, branch.ID)
	if err != nil {
		return nil, err
	}
	havePerm := map[string]*db.BunTenantPermission{}
	for _, p := range existing {
		havePerm[p.Resource+"\x00"+p.Action+"\x00"+p.Scope] = p
	}
	allPerms := []*db.BunTenantPermission{}
	for _, seed := range blueprints {
		key := seed.Resource + "\x00" + seed.Action + "\x00" + seed.Scope
		if p, ok := havePerm[key]; ok {
			allPerms = append(allPerms, p)
			continue
		}
		desc := seed.Description
		if desc == nil {
			d := ""
			desc = &d
		}
		perm := &db.BunTenantPermission{
			ID:          uuid.NewString(),
			Resource:    seed.Resource,
			Action:      seed.Action,
			Scope:       seed.Scope,
			Description: desc,
			TenantID:    &branch.TenantID,
			BranchID:    &branch.ID,
			CreatedBy:   actor,
			UpdatedBy:   actor,
		}
		if err := s.tenantRepo.CreatePermission(ctx, perm); err != nil {
			return nil, err
		}
		havePerm[key] = perm
		allPerms = append(allPerms, perm)
	}
	return allPerms, nil
}

// SeedBranchDefaults makes sure a branch has every enabled app's blueprint
// roles, all permission definitions, and the default role→permission
// mapping. It only fills gaps: roles that already have permissions are left
// untouched, so re-running it never wipes custom access setups. Safe to call
// on any branch, new or old. Returns the branch's blueprint roles afterwards.
func (s *TenantService) SeedBranchDefaults(ctx context.Context, branchID string) ([]*db.BunTenantRole, error) {
	branch, err := s.tenantRepo.FindBranchByID(ctx, branchID)
	if err != nil {
		return nil, err
	}
	if branch == nil {
		return nil, fmt.Errorf("branch not found")
	}

	appIDs, err := s.enabledAppIDs(ctx, branch)
	if err != nil {
		return nil, err
	}
	var result []*db.BunTenantRole
	for _, appID := range appIDs {
		roles, err := s.seedAppDefaults(ctx, branch, branchID, appID)
		if err != nil {
			return nil, err
		}
		result = append(result, roles...)
	}
	return result, nil
}

// enabledAppIDs lists the apps a branch should be seeded for: every active
// branch↔app link, falling back to the branch's own app when no links exist
// (pre-link branches). Order is stable: primary link first.
func (s *TenantService) enabledAppIDs(ctx context.Context, branch *db.BunBranch) ([]string, error) {
	links, err := s.tenantRepo.ListBranchApps(ctx, branch.ID)
	if err != nil {
		return nil, err
	}
	var appIDs []string
	for _, l := range links {
		if l.IsActive {
			appIDs = append(appIDs, l.AppID)
		}
	}
	if len(appIDs) > 0 {
		return appIDs, nil
	}
	appID, err := s.resolveBranchAppID(ctx, branch)
	if err != nil {
		return nil, err
	}
	return []string{appID}, nil
}

// seedAppDefaults seeds one app's blueprint roles, permission definitions,
// and default grants onto a branch. Only fills gaps — see SeedBranchDefaults.
func (s *TenantService) seedAppDefaults(ctx context.Context, branch *db.BunBranch, branchID, appID string) ([]*db.BunTenantRole, error) {
	roles, err := s.tenantRepo.ListRolesByBranch(ctx, branchID)
	if err != nil {
		return nil, err
	}
	roleByName := map[string]*db.BunTenantRole{}
	for _, r := range roles {
		roleByName[r.Name] = r
	}
	var actor *string
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		actor = &ct.UserID
	}

	// 1. Create the app's blueprint roles when missing.
	blueprintRoles, err := s.tenantRepo.ListAppRoles(ctx, appID)
	if err != nil {
		return nil, err
	}
	for _, seed := range blueprintRoles {
		if _, ok := roleByName[seed.Name]; ok {
			continue
		}
		role := &db.BunTenantRole{
			ID:           uuid.NewString(),
			Name:         seed.Name,
			Description:  seed.Description,
			TenantID:     &branch.TenantID,
			BranchID:     &branchID,
			IsSystemRole: seed.IsSystemRole,
			IsActive:     true,
			CreatedBy:    actor,
			UpdatedBy:    actor,
		}
		if err := s.tenantRepo.CreateRole(ctx, role); err != nil {
			return nil, err
		}
		roleByName[seed.Name] = role
	}

	// 2. Create missing permission definitions (idempotent; safe on any branch).
	allPerms, err := s.ensurePermissionDefinitions(ctx, branch)
	if err != nil {
		return nil, err
	}

	// 3. Map default permissions onto roles that lack this app's mapping.
	// Roles already carrying one of THIS app's grants are skipped to preserve
	// custom setups — but a role mapped under another app (e.g. the clinic
	// hr_manager) still receives this app's defaults. Skipping on ANY
	// existing permission would strand cross-app roles without their second
	// app's access forever.
	// The mapping comes from the app's blueprint grants, matched exactly on
	// (resource, action, scope).
	grants, err := s.tenantRepo.ListAppRolePermissions(ctx, appID)
	if err != nil {
		return nil, err
	}
	appRefs := map[string]bool{}
	for _, g := range grants {
		appRefs[g.Resource+"\x00"+g.Action+"\x00"+g.Scope] = true
	}
	permByRef := map[string]*db.BunTenantPermission{}
	for _, p := range allPerms {
		permByRef[p.Resource+"\x00"+p.Action+"\x00"+p.Scope] = p
	}
	result := make([]*db.BunTenantRole, 0, len(blueprintRoles))
	for _, seed := range blueprintRoles {
		role := roleByName[seed.Name]
		result = append(result, role)
		current, err := s.tenantRepo.FindPermissionsByRole(ctx, role.ID)
		if err != nil {
			return nil, err
		}
		// Skip roles already carrying one of this app's grants: re-mapping
		// them could wipe a deliberate customization. Roles mapped under a
		// different app only (e.g. the clinic hr_manager when seeding HR)
		// fall through and receive this app's missing grants additively.
		hasAppGrant := false
		for _, p := range current {
			if appRefs[p.Resource+"\x00"+p.Action+"\x00"+p.Scope] {
				hasAppGrant = true
				break
			}
		}
		if hasAppGrant {
			continue
		}
		seen := map[string]bool{}
		ids := make([]string, 0, len(current)+len(grants))
		for _, p := range current {
			if !seen[p.ID] {
				seen[p.ID] = true
				ids = append(ids, p.ID)
			}
		}
		for _, g := range grants {
			if g.RoleName != seed.Name {
				continue
			}
			if p, ok := permByRef[g.Resource+"\x00"+g.Action+"\x00"+g.Scope]; ok && !seen[p.ID] {
				seen[p.ID] = true
				ids = append(ids, p.ID)
			}
		}
		if err := s.tenantRepo.ReplaceRolePermissions(ctx, role.ID, ids); err != nil {
			return nil, err
		}
	}
	return result, nil
}
