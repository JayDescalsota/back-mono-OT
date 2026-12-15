package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/clinicmanager/services/tenant/db"
	"github.com/clinicmanager/services/tenant/graph/model"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/google/uuid"
	bun "github.com/uptrace/bun"
)

type TenantRepository interface {
	FindTenantByID(ctx context.Context, id string) (*db.BunTenant, error)
	FindTenantBySlug(ctx context.Context, slug string) (*db.BunTenant, error)
	ListTenants(ctx context.Context) ([]*db.BunTenant, error)
	CreateTenant(ctx context.Context, tenant *db.BunTenant) error
	UpdateTenant(ctx context.Context, id string, tenant *db.BunTenant) error
	FindBranchByID(ctx context.Context, id string) (*db.BunBranch, error)
	FindAppByID(ctx context.Context, id string) (*db.BunApp, error)
	FindAppByName(ctx context.Context, name string) (*db.BunApp, error)
	ListApps(ctx context.Context) ([]*db.BunApp, error)
	ListAppRoles(ctx context.Context, appID string) ([]*db.BunAppRole, error)
	ListAppPermissions(ctx context.Context, appID string) ([]*db.BunAppPermission, error)
	ListAppRolePermissions(ctx context.Context, appID string) ([]*db.BunAppRolePermission, error)
	ListBranchAppLinks(ctx context.Context, branchIDs []string) ([]*db.BunBranchApp, error)
	CreateBranch(ctx context.Context, branch *db.BunBranch) error
	UpdateBranch(ctx context.Context, id string, branch *db.BunBranch) error
	UpdateBranchWithAddress(ctx context.Context, id string, branch *db.BunBranch, address *db.BunAddress) error
	FindBranchesByTenant(ctx context.Context, tenantID string) ([]*db.BunBranch, error)
	// Branch↔app links: which apps are enabled on a branch. HR resolvers
	// gate on these (RequireBranchApp) instead of trusting x-app-id.
	ListBranchApps(ctx context.Context, branchID string) ([]*db.BunBranchApp, error)
	BranchHasApp(ctx context.Context, branchID, appID string) (bool, error)
	EnableBranchApp(ctx context.Context, branchID, appID string, primary bool) error
	DisableBranchApp(ctx context.Context, branchID, appID string) error
	FindRoleByID(ctx context.Context, id string) (*db.BunTenantRole, error)
	ListSystemRoles(ctx context.Context) ([]*db.BunTenantRole, error)
	ListTenantRoles(ctx context.Context, tenantID string) ([]*db.BunTenantRole, error)
	ListRolesByBranch(ctx context.Context, branchID string) ([]*db.BunTenantRole, error)
	FindPermissionByID(ctx context.Context, id string) (*db.BunTenantPermission, error)
	FindPermissionsByRole(ctx context.Context, roleID string) ([]*db.BunTenantPermission, error)
	FindPermissionsByRoles(ctx context.Context, roleIDs []string) (map[string][]*db.BunTenantPermission, error)
	ListPermissions(ctx context.Context, branchID string) ([]*db.BunTenantPermission, error)
	CreateRole(ctx context.Context, role *db.BunTenantRole) error
	CreatePermission(ctx context.Context, perm *db.BunTenantPermission) error
	ListModules(ctx context.Context) ([]*db.BunModule, error)
	SetRoleActive(ctx context.Context, id string, isActive bool) (*db.BunTenantRole, error)
	ReplaceRolePermissions(ctx context.Context, roleID string, permissionIDs []string) error
	FindAssignmentsByUser(ctx context.Context, userID string) ([]*model.TenantUserAssignment, error)
	FindAssignmentsByUserAndTenant(ctx context.Context, userID, tenantID string) ([]*model.TenantUserAssignment, error)
	UpsertAssignment(ctx context.Context, userID, branchID, tenantID, roleID string, assignedBy *string) error
	FindAssignmentByID(ctx context.Context, id string) (*model.TenantUserAssignment, error)
	FindAssignmentsByBranch(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error)
	ListAllBranches(ctx context.Context) ([]*db.BunBranch, error)
	ListAllAssignments(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error)
	UpdateAssignmentRole(ctx context.Context, id, roleID string) error
	SetAssignmentActive(ctx context.Context, id string, isActive bool) error
	DeleteAssignment(ctx context.Context, id string) error
	CreateInvite(ctx context.Context, inv *db.BunTenantInvite) error
	FindPendingInvite(ctx context.Context, email, branchID string) (*model.TenantInvite, error)
	FindInviteByID(ctx context.Context, id string) (*model.TenantInvite, error)
	FindInviteByToken(ctx context.Context, token string) (*model.TenantInvite, error)
	InviteToken(ctx context.Context, id string) (string, error)
	SetInviteToken(ctx context.Context, id, token string) error
	ListInvitesByBranch(ctx context.Context, branchID string) ([]*model.TenantInvite, error)
	AcceptInvite(ctx context.Context, email, branchID string) error
	RefreshInvite(ctx context.Context, id string) (*model.TenantInvite, error)
	// Transactional variants of the invite writes. TenantService runs them
	// together with a mail-outbox insert inside ONE transaction, so a
	// committed invite can never be missing its email obligation (and vice
	// versa). The tx is owned by the outbox repository (EnqueueAtomic).
	CreateInviteTx(ctx context.Context, tx bun.Tx, inv *db.BunTenantInvite) error
	SetInviteTokenTx(ctx context.Context, tx bun.Tx, id, token string) error
	RefreshInviteTx(ctx context.Context, tx bun.Tx, id string) error
	FindAddressByID(ctx context.Context, id string) (*db.BunAddress, error)
	CreateAddress(ctx context.Context, addr *db.BunAddress) error
	UpdateAddress(ctx context.Context, id string, addr *db.BunAddress) error
}

type TenantRepo struct {
	// branchdb: tenant_id + branch_id scoped (default, most restrictive).
	branchdb *shareddb.ScopedDB
	// tenantdb: tenant_id scoped only (cross-branch access e.g. listing a tenant's branches).
	tenantdb *shareddb.ScopedDB
	// alldb: no automatic filters (for root entities like tenants themselves, or system-level data).
	alldb *shareddb.ScopedDB
	// raw: underlying *bun.DB for NewRaw queries that cannot be intercepted by ScopedDB.
	// SECURITY: raw SQL queries in this file apply manual tenant/branch filtering via sharedctx.
	raw *bun.DB
}

func NewTenantRepo(dbs *shareddb.DBSet) *TenantRepo {
	return &TenantRepo{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
		raw:      dbs.AllDB.Raw(),
	}
}

func (r *TenantRepo) FindTenantByID(ctx context.Context, id string) (*db.BunTenant, error) {
	// r.db safely checks if BunTenant has tenant/branch columns (skips if absent).
	tenant := new(db.BunTenant)
	err := r.branchdb.NewSelect(ctx, tenant).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return tenant, nil
}

func (r *TenantRepo) FindTenantBySlug(ctx context.Context, slug string) (*db.BunTenant, error) {
	tenant := new(db.BunTenant)
	err := r.branchdb.NewSelect(ctx, tenant).Where("slug = ?", slug).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return tenant, nil
}

func (r *TenantRepo) ListTenants(ctx context.Context) ([]*db.BunTenant, error) {
	// Admin-only: tenants table has no tenant_id column.
	var tenants []*db.BunTenant
	err := r.branchdb.NewSelect(ctx, &tenants).Scan(ctx)
	return tenants, err
}

// CreateTenant inserts a new client. Tenants are root entities (no tenant_id
// column), so this always uses the unscoped connection.
func (r *TenantRepo) CreateTenant(ctx context.Context, tenant *db.BunTenant) error {
	_, err := r.alldb.NewInsert(ctx, tenant).Exec(ctx)
	return err
}

func (r *TenantRepo) UpdateTenant(ctx context.Context, id string, tenant *db.BunTenant) error {
	_, err := r.alldb.NewUpdate(ctx, tenant).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *TenantRepo) FindBranchByID(ctx context.Context, id string) (*db.BunBranch, error) {
	// Branches have tenant_id — tenantdb enforces it automatically.
	branch := new(db.BunBranch)
	err := r.tenantdb.NewSelect(ctx, branch).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return branch, nil
}

// FindAppByID reads one row from the platform apps catalog.
func (r *TenantRepo) FindAppByID(ctx context.Context, id string) (*db.BunApp, error) {
	app := new(db.BunApp)
	err := r.alldb.NewSelect(ctx, app).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return app, nil
}

// FindAppByName reads one app by its unique name (e.g. "clinic-web").
func (r *TenantRepo) FindAppByName(ctx context.Context, name string) (*db.BunApp, error) {
	app := new(db.BunApp)
	err := r.alldb.NewSelect(ctx, app).Where("name = ?", name).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return app, nil
}

// ListApps returns the whole apps catalog in seed order (created_at).
func (r *TenantRepo) ListApps(ctx context.Context) ([]*db.BunApp, error) {
	var apps []*db.BunApp
	err := r.alldb.NewSelect(ctx, &apps).Order("created_at ASC").Scan(ctx)
	return apps, err
}

// ListAppRoles returns the seed blueprint roles for an app, in sort order.
func (r *TenantRepo) ListAppRoles(ctx context.Context, appID string) ([]*db.BunAppRole, error) {
	var roles []*db.BunAppRole
	err := r.alldb.NewSelect(ctx, &roles).Where("app_id = ?", appID).Order("sort_order ASC").Scan(ctx)
	return roles, err
}

// ListAppPermissions returns the seed blueprint permission definitions for an app.
func (r *TenantRepo) ListAppPermissions(ctx context.Context, appID string) ([]*db.BunAppPermission, error) {
	var perms []*db.BunAppPermission
	err := r.alldb.NewSelect(ctx, &perms).Where("app_id = ?", appID).Order("resource ASC, action ASC, scope ASC").Scan(ctx)
	return perms, err
}

// ListAppRolePermissions returns the seed blueprint role grants for an app.
func (r *TenantRepo) ListAppRolePermissions(ctx context.Context, appID string) ([]*db.BunAppRolePermission, error) {
	var grants []*db.BunAppRolePermission
	err := r.alldb.NewSelect(ctx, &grants).Where("app_id = ?", appID).Scan(ctx)
	return grants, err
}

// ListBranchAppLinks returns active app links for the given branches. The
// branch IDs always come from the caller's own assignments (already
// tenant-scoped upstream), so the unscoped read cannot leak other tenants.
func (r *TenantRepo) ListBranchAppLinks(ctx context.Context, branchIDs []string) ([]*db.BunBranchApp, error) {
	var links []*db.BunBranchApp
	if len(branchIDs) == 0 {
		return links, nil
	}
	err := r.alldb.NewSelect(ctx, &links).
		Where("branch_id IN (?)", bun.In(branchIDs)).
		Where("is_active = ?", true).
		Scan(ctx)
	return links, err
}

func (r *TenantRepo) UpdateBranch(ctx context.Context, id string, branch *db.BunBranch) error {
	_, err := r.tenantdb.NewUpdate(ctx, branch).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *TenantRepo) UpdateBranchWithAddress(ctx context.Context, id string, branch *db.BunBranch, address *db.BunAddress) error {
	tc := sharedctx.FromContext(ctx)
	if tc.TenantID == "" {
		return fmt.Errorf("missing tenant context")
	}
	if address == nil {
		return fmt.Errorf("address is required")
	}

	tx, err := r.branchdb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	txDB := r.branchdb.WithTx(tx)

	current := new(db.BunBranch)
	err = txDB.NewSelect(ctx, current).
		Column("id", "address_id").
		Where("id = ?", id).
		Where("tenant_id = ?", tc.TenantID).
		For("UPDATE").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return fmt.Errorf("branch not found")
	}
	if err != nil {
		return err
	}

	var addressID string
	if current.AddressID == nil {
		address.ID = uuid.NewString()
		if tc.UserID != "" {
			address.CreatedBy = &tc.UserID
			address.UpdatedBy = &tc.UserID
		}
		_, err = txDB.NewInsert(ctx, address).
			Column("id", "address", "baranggay", "city", "state", "zip_code", "country", "created_by", "updated_by").
			Exec(ctx)
		if err != nil {
			return err
		}
		addressID = address.ID
	} else {
		addressID = *current.AddressID
		update := txDB.NewUpdate(ctx, (*db.BunAddress)(nil)).
			Set("address = ?", address.Address).
			Set("baranggay = ?", address.Baranggay).
			Set("city = ?", address.City).
			Set("state = ?", address.State).
			Set("zip_code = ?", address.ZipCode).
			Set("country = ?", address.Country).
			Set("updated_at = NOW()").
			Where("id = ?", addressID)
		if tc.UserID != "" {
			update = update.Set("updated_by = ?", tc.UserID)
		}
		result, updateErr := update.Exec(ctx)
		if updateErr != nil {
			return updateErr
		}
		affected, updateErr := result.RowsAffected()
		if updateErr != nil {
			return updateErr
		}
		if affected != 1 {
			return fmt.Errorf("branch address not found")
		}
	}

	update := txDB.NewUpdate(ctx, (*db.BunBranch)(nil)).
		Set("name = ?", branch.Name).
		Set("timezone = ?", branch.Timezone).
		Set("phone = ?", branch.Phone).
		Set("is_active = ?", branch.IsActive).
		Set("measurement_system = ?", branch.MeasurementSystem).
		Set("currency = ?", branch.Currency).
		Set("address_id = ?", addressID).
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Where("tenant_id = ?", tc.TenantID)
	if tc.UserID != "" {
		update = update.Set("updated_by = ?", tc.UserID)
	}
	result, err := update.Exec(ctx)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("branch not found")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	branch.AddressID = &addressID
	return nil
}

// CreateBranch inserts a branch for a tenant. Platform-level write, so it
// uses the unscoped connection (the caller stamps TenantID explicitly).
func (r *TenantRepo) CreateBranch(ctx context.Context, branch *db.BunBranch) error {
	_, err := r.alldb.NewInsert(ctx, branch).Exec(ctx)
	return err
}

func (r *TenantRepo) FindBranchesByTenant(ctx context.Context, tenantID string) ([]*db.BunBranch, error) {
	var branches []*db.BunBranch
	// tenantdb auto-applies ctx tenant_id. If no ctx tenant, fall back to the explicit param.
	scopedTenantID := sharedctx.TenantIDFromCtx(ctx)
	if scopedTenantID != "" {
		err := r.tenantdb.NewSelect(ctx, &branches).Scan(ctx)
		return branches, err
	}
	err := r.branchdb.NewSelect(ctx, &branches).Where("tenant_id = ?", tenantID).Scan(ctx)
	return branches, err
}

// ListAllBranches returns every branch across all tenants, unscoped.
// Platform-admin only: callers must enforce RequireSuperAdmin.
func (r *TenantRepo) ListAllBranches(ctx context.Context) ([]*db.BunBranch, error) {
	var branches []*db.BunBranch
	err := r.alldb.NewSelect(ctx, &branches).Order("name ASC").Scan(ctx)
	return branches, err
}

// ListBranchApps returns every app link on a branch, primary first.
func (r *TenantRepo) ListBranchApps(ctx context.Context, branchID string) ([]*db.BunBranchApp, error) {
	var links []*db.BunBranchApp
	err := r.tenantdb.NewSelect(ctx, &links).
		Where("branch_id = ?", branchID).
		Order("is_primary DESC", "app_id ASC").
		Scan(ctx)
	return links, err
}

// BranchHasApp reports whether an app is enabled (active link) on a branch.
// This is the check behind RequireBranchApp: callers must never trust the
// client-supplied x-app-id header on its own.
func (r *TenantRepo) BranchHasApp(ctx context.Context, branchID, appID string) (bool, error) {
	return r.tenantdb.NewSelect(ctx, (*db.BunBranchApp)(nil)).
		Where("branch_id = ? AND app_id = ? AND is_active = ?", branchID, appID, true).
		Exists(ctx)
}

// EnableBranchApp links an app to a branch (idempotent). The first link can
// be marked primary; enabling an already-linked app only reactivates it.
func (r *TenantRepo) EnableBranchApp(ctx context.Context, branchID, appID string, primary bool) error {
	_, err := r.tenantdb.NewInsert(ctx, &db.BunBranchApp{
		BranchID:  branchID,
		AppID:     appID,
		IsPrimary: primary,
		IsActive:  true,
	}).On("CONFLICT (branch_id, app_id) DO UPDATE SET is_active = true, is_primary = EXCLUDED.is_primary").
		Exec(ctx)
	return err
}

// DisableBranchApp deactivates an app link without deleting history.
func (r *TenantRepo) DisableBranchApp(ctx context.Context, branchID, appID string) error {
	_, err := r.tenantdb.NewUpdate(ctx, (*db.BunBranchApp)(nil)).
		Set("is_active = ?", false).
		Where("branch_id = ? AND app_id = ?", branchID, appID).
		Exec(ctx)
	return err
}

// ListAllAssignments returns assignments across all tenants, optionally
// filtered to one branch, deliberately ignoring header tenant scoping.
// Platform-admin only: callers must enforce RequireSuperAdmin.
func (r *TenantRepo) ListAllAssignments(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error) {
	var rows []*assignmentRow
	query := assignmentJoin
	args := []interface{}{}
	if branchID != "" {
		query += ` WHERE tua.branch_id = ?`
		args = append(args, branchID)
	}
	if err := r.raw.NewRaw(query, args...).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	result := make([]*model.TenantUserAssignment, len(rows))
	for i, row := range rows {
		result[i] = toAssignmentModel(row)
	}
	return result, nil
}

func (r *TenantRepo) FindRoleByID(ctx context.Context, id string) (*db.BunTenantRole, error) {
	// Roles can be system-level (no tenant_id) — use alldb to avoid silently filtering them out.
	role := new(db.BunTenantRole)
	err := r.branchdb.NewSelect(ctx, role).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return role, nil
}

func (r *TenantRepo) ListSystemRoles(ctx context.Context) ([]*db.BunTenantRole, error) {
	var roles []*db.BunTenantRole
	err := r.branchdb.NewSelect(ctx, &roles).Where("is_system_role = ?", true).Scan(ctx)
	return roles, err
}

func (r *TenantRepo) ListTenantRoles(ctx context.Context, tenantID string) ([]*db.BunTenantRole, error) {
	var roles []*db.BunTenantRole
	// Roles overlap: tenant-specific AND system roles. Cannot use automatic scoping here
	// because system roles have tenant_id = NULL — tenantdb would filter them out.
	scopedTenantID := sharedctx.TenantIDFromCtx(ctx)
	if scopedTenantID == "" {
		scopedTenantID = tenantID
	}
	err := r.alldb.NewSelect(ctx, &roles).
		Where("(tenant_id = ? OR is_system_role = ?)", scopedTenantID, true).
		Scan(ctx)
	return roles, err
}

func (r *TenantRepo) ListRolesByBranch(ctx context.Context, branchID string) ([]*db.BunTenantRole, error) {
	var roles []*db.BunTenantRole
	// Include branch-scoped roles and tenant-level roles for this branch's tenant
	// without a separate branch lookup.
	err := r.alldb.NewSelect(ctx, &roles).
		Where("branch_id = ?", branchID).
		WhereOr("(tenant_id = (SELECT tenant_id FROM tenant_branches WHERE id = ?) AND branch_id IS NULL)", branchID).
		Order("name ASC").
		Scan(ctx)
	return roles, err
}

func (r *TenantRepo) FindPermissionByID(ctx context.Context, id string) (*db.BunTenantPermission, error) {
	// Permissions are system-level definitions — use alldb.
	perm := new(db.BunTenantPermission)
	err := r.branchdb.NewSelect(ctx, perm).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return perm, nil
}

func (r *TenantRepo) ListPermissions(ctx context.Context, branchID string) ([]*db.BunTenantPermission, error) {
	var permissions []*db.BunTenantPermission
	// Permissions are seeded per-branch. Use alldb (unscoped) with an explicit
	// branch filter so callers without branch context still get correct results.
	q := r.alldb.NewSelect(ctx, &permissions)
	if branchID != "" {
		q = q.Where("branch_id = ?", branchID)
	}
	err := q.Order("resource ASC", "action ASC").Scan(ctx)
	return permissions, err
}

func (r *TenantRepo) ListModules(ctx context.Context) ([]*db.BunModule, error) {
	var modules []*db.BunModule
	// The module catalog is global (not branch-scoped).
	err := r.alldb.NewSelect(ctx, &modules).Where("is_active = true").Order("sort_order ASC").Scan(ctx)
	return modules, err
}

func (r *TenantRepo) CreateRole(ctx context.Context, role *db.BunTenantRole) error {
	_, err := r.alldb.NewInsert(ctx, role).Exec(ctx)
	return err
}

// CreatePermission inserts one branch-scoped permission definition.
// Callers dedupe first (match on resource+action+scope); the table has no
// uniqueness guard beyond the primary key.
func (r *TenantRepo) CreatePermission(ctx context.Context, perm *db.BunTenantPermission) error {
	_, err := r.alldb.NewInsert(ctx, perm).Exec(ctx)
	return err
}

func (r *TenantRepo) SetRoleActive(ctx context.Context, id string, isActive bool) (*db.BunTenantRole, error) {
	role := new(db.BunTenantRole)
	if err := r.alldb.NewSelect(ctx, role).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, err
	}
	role.IsActive = isActive
	if _, err := r.alldb.NewUpdate(ctx, role).Where("id = ?", id).Exec(ctx); err != nil {
		return nil, err
	}
	return role, nil
}

// tenantRolePermissionRow maps the tenant_role_permissions join table.
type tenantRolePermissionRow struct {
	bun.BaseModel `bun:"table:tenant_role_permissions"`
	RoleID        string `bun:"role_id,pk"`
	PermissionID  string `bun:"permission_id,pk"`
}

func (r *TenantRepo) ReplaceRolePermissions(ctx context.Context, roleID string, permissionIDs []string) error {
	// Deduplicate to avoid PK conflicts on bulk insert.
	seen := make(map[string]struct{}, len(permissionIDs))
	rows := make([]tenantRolePermissionRow, 0, len(permissionIDs))
	for _, pid := range permissionIDs {
		if _, ok := seen[pid]; ok {
			continue
		}
		seen[pid] = struct{}{}
		rows = append(rows, tenantRolePermissionRow{RoleID: roleID, PermissionID: pid})
	}
	if _, err := r.raw.NewDelete().Table("tenant_role_permissions").Where("role_id = ?", roleID).Exec(ctx); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	_, err := r.raw.NewInsert().Model(&rows).On("CONFLICT (role_id, permission_id) DO NOTHING").Exec(ctx)
	return err
}

func (r *TenantRepo) FindPermissionsByRole(ctx context.Context, roleID string) ([]*db.BunTenantPermission, error) {
	var permissions []*db.BunTenantPermission
	// JOIN query — model is tenant_role_permissions, not BunTenantPermission directly.
	// Use r.raw directly since the primary model isn't BunTenantPermission.
	err := r.raw.NewSelect().
		Model(&permissions).
		Column("p.*").
		TableExpr("tenant_role_permissions AS trp").
		Join("JOIN tenant_permissions AS p ON p.id = trp.permission_id").
		Where("trp.role_id = ?", roleID).
		Scan(ctx)
	return permissions, err
}

type tenantRolePermissionDetail struct {
	RoleID      string  `bun:"role_id"`
	ID          string  `bun:"id"`
	Resource    string  `bun:"resource"`
	Action      string  `bun:"action"`
	Scope       string  `bun:"scope"`
	Description *string `bun:"description"`
	TenantID    *string `bun:"tenant_id"`
	BranchID    *string `bun:"branch_id"`
}

func (r *TenantRepo) FindPermissionsByRoles(ctx context.Context, roleIDs []string) (map[string][]*db.BunTenantPermission, error) {
	permissionsByRole := make(map[string][]*db.BunTenantPermission, len(roleIDs))
	for _, roleID := range roleIDs {
		permissionsByRole[roleID] = []*db.BunTenantPermission{}
	}
	if len(roleIDs) == 0 {
		return permissionsByRole, nil
	}

	var rows []*tenantRolePermissionDetail
	err := r.raw.NewRaw(`
		SELECT trp.role_id, p.id, p.resource, p.action, p.scope,
		       p.description, p.tenant_id, p.branch_id
		FROM tenant_role_permissions AS trp
		JOIN tenant_permissions AS p ON p.id = trp.permission_id
		WHERE trp.role_id IN (?)
		ORDER BY trp.role_id, p.resource, p.action`, bun.In(roleIDs)).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		permissionsByRole[row.RoleID] = append(permissionsByRole[row.RoleID], &db.BunTenantPermission{
			ID:          row.ID,
			Resource:    row.Resource,
			Action:      row.Action,
			Scope:       row.Scope,
			Description: row.Description,
			TenantID:    row.TenantID,
			BranchID:    row.BranchID,
		})
	}
	return permissionsByRole, nil
}

func (r *TenantRepo) FindAssignmentsByUser(ctx context.Context, userID string) ([]*model.TenantUserAssignment, error) {
	var rows []*assignmentRow
	// SECURITY NOTE: This is a complex multi-JOIN raw query. ScopedDB cannot intercept NewRaw.
	// Tenant/branch scoping is applied manually here via sharedctx.
	query := `
		SELECT tua.*, tr.name AS role_name, tr.description AS role_description,
		       b.name AS branch_name, b.app_id AS branch_app_id, t.name AS tenant_name, t.slug AS tenant_slug
		FROM tenant_user_assignments AS tua
		JOIN tenant_roles AS tr ON tr.id = tua.role_id
		JOIN tenant_branches AS b ON b.id = tua.branch_id
		JOIN tenants AS t ON t.id = tua.tenant_id
		WHERE tua.user_id = ? AND tua.is_active = ?`
	args := []interface{}{userID, true}
	tctx := sharedctx.FromContext(ctx)
	if tctx.TenantID != "" {
		query += " AND tua.tenant_id = ?"
		args = append(args, tctx.TenantID)
	}
	if tctx.BranchID != "" {
		query += " AND tua.branch_id = ?"
		args = append(args, tctx.BranchID)
	}
	err := r.raw.NewRaw(query, args...).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	result := make([]*model.TenantUserAssignment, len(rows))
	for i, row := range rows {
		result[i] = toAssignmentModel(row)
	}
	return result, nil
}

func (r *TenantRepo) FindAssignmentsByUserAndTenant(ctx context.Context, userID, tenantID string) ([]*model.TenantUserAssignment, error) {
	var rows []*assignmentRow
	// SECURITY NOTE: This is a complex multi-JOIN raw query. ScopedDB cannot intercept NewRaw.
	// Tenant/branch scoping is applied manually here via sharedctx.
	query := `
		SELECT tua.*, tr.name AS role_name, tr.description AS role_description,
		       b.name AS branch_name, b.app_id AS branch_app_id, t.name AS tenant_name, t.slug AS tenant_slug
		FROM tenant_user_assignments AS tua
		JOIN tenant_roles AS tr ON tr.id = tua.role_id
		JOIN tenant_branches AS b ON b.id = tua.branch_id
		JOIN tenants AS t ON t.id = tua.tenant_id
		WHERE tua.user_id = ? AND tua.tenant_id = ? AND tua.is_active = ?`
	args := []interface{}{userID, tenantID, true}
	tctx := sharedctx.FromContext(ctx)
	if tctx.BranchID != "" {
		query += " AND tua.branch_id = ?"
		args = append(args, tctx.BranchID)
	}
	err := r.raw.NewRaw(query, args...).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	result := make([]*model.TenantUserAssignment, len(rows))
	for i, row := range rows {
		result[i] = toAssignmentModel(row)
	}
	return result, nil
}

// assignmentInsert maps the tenant_user_assignments table for writes.
type assignmentInsert struct {
	bun.BaseModel `bun:"table:tenant_user_assignments"`
	ID            string  `bun:"id,pk"`
	UserID        string  `bun:"user_id,notnull"`
	BranchID      string  `bun:"branch_id,notnull"`
	TenantID      string  `bun:"tenant_id,notnull"`
	RoleID        string  `bun:"role_id,notnull"`
	AssignedBy    *string `bun:"assigned_by"`
}

func (r *TenantRepo) UpsertAssignment(ctx context.Context, userID, branchID, tenantID, roleID string, assignedBy *string) error {
	row := &assignmentInsert{
		ID:         uuid.NewString(),
		UserID:     userID,
		BranchID:   branchID,
		TenantID:   tenantID,
		RoleID:     roleID,
		AssignedBy: assignedBy,
	}
	_, err := r.raw.NewInsert().Model(row).
		On("CONFLICT (user_id, branch_id, tenant_id, role_id) DO UPDATE SET is_active = true, updated_at = NOW()").
		Exec(ctx)
	return err
}

const assignmentJoin = `
	SELECT tua.*, tr.name AS role_name, tr.description AS role_description,
	       b.name AS branch_name, b.app_id AS branch_app_id, t.name AS tenant_name, t.slug AS tenant_slug
	FROM tenant_user_assignments AS tua
	JOIN tenant_roles AS tr ON tr.id = tua.role_id
	JOIN tenant_branches AS b ON b.id = tua.branch_id
	JOIN tenants AS t ON t.id = tua.tenant_id`

func (r *TenantRepo) FindAssignmentByID(ctx context.Context, id string) (*model.TenantUserAssignment, error) {
	row := new(assignmentRow)
	err := r.raw.NewRaw(assignmentJoin+` WHERE tua.id = ?`, id).Scan(ctx, row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return toAssignmentModel(row), nil
}

func (r *TenantRepo) FindAssignmentsByBranch(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error) {
	var rows []*assignmentRow
	// SECURITY NOTE: raw query — tenant scoping applied manually via sharedctx.
	query := assignmentJoin + ` WHERE tua.branch_id = ?`
	args := []interface{}{branchID}
	if tctx := sharedctx.FromContext(ctx); tctx.TenantID != "" {
		query += " AND tua.tenant_id = ?"
		args = append(args, tctx.TenantID)
	}
	if err := r.raw.NewRaw(query, args...).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	result := make([]*model.TenantUserAssignment, len(rows))
	for i, row := range rows {
		result[i] = toAssignmentModel(row)
	}
	return result, nil
}

func (r *TenantRepo) UpdateAssignmentRole(ctx context.Context, id, roleID string) error {
	_, err := r.raw.NewUpdate().Table("tenant_user_assignments").
		Set("role_id = ?", roleID).
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *TenantRepo) SetAssignmentActive(ctx context.Context, id string, isActive bool) error {
	_, err := r.raw.NewUpdate().Table("tenant_user_assignments").
		Set("is_active = ?", isActive).
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// DeleteAssignment removes a branch assignment entirely. Use it when someone
// should no longer belong to a branch at all (deactivation keeps the row for
// history; deletion removes the association).
func (r *TenantRepo) DeleteAssignment(ctx context.Context, id string) error {
	_, err := r.raw.NewDelete().Table("tenant_user_assignments").Where("id = ?", id).Exec(ctx)
	return err
}

// inviteRow joins an invite with its branch/role names for the list view.
type inviteRow struct {
	ID         string     `bun:"id"`
	Email      string     `bun:"email"`
	BranchID   string     `bun:"branch_id"`
	BranchName string     `bun:"branch_name"`
	RoleID     string     `bun:"role_id"`
	RoleName   string     `bun:"role_name"`
	RoleDesc   *string    `bun:"role_description"`
	Status     string     `bun:"status"`
	CreatedAt  time.Time  `bun:"created_at"`
	AcceptedAt *time.Time `bun:"accepted_at"`
	ExpiresAt  time.Time  `bun:"expires_at"`
}

func toInviteModel(row *inviteRow) *model.TenantInvite {
	var acceptedAt *string
	if row.AcceptedAt != nil {
		s := row.AcceptedAt.Format(time.RFC3339)
		acceptedAt = &s
	}
	exp := row.ExpiresAt.Format(time.RFC3339)
	return &model.TenantInvite{
		ID:    row.ID,
		Email: row.Email,
		Branch: &db.BunBranch{
			ID:       row.BranchID,
			Name:     row.BranchName,
			Timezone: "UTC",
		},
		Role: &db.BunTenantRole{
			ID:          row.RoleID,
			Name:        row.RoleName,
			Description: row.RoleDesc,
		},
		Status:     row.Status,
		InvitedAt:  row.CreatedAt.Format(time.RFC3339),
		AcceptedAt: acceptedAt,
		ExpiresAt:  exp,
	}
}

const inviteJoin = `
	SELECT ti.id, ti.email, ti.branch_id, b.name AS branch_name,
	       ti.role_id, tr.name AS role_name, tr.description AS role_description,
	       ti.status, ti.created_at, ti.accepted_at, ti.expires_at
	FROM tenant_invites AS ti
	JOIN tenant_branches AS b ON b.id = ti.branch_id
	JOIN tenant_roles AS tr ON tr.id = ti.role_id`

func (r *TenantRepo) scanInvite(ctx context.Context, where string, args ...interface{}) (*model.TenantInvite, error) {
	row := new(inviteRow)
	err := r.raw.NewRaw(inviteJoin+" WHERE "+where, args...).Scan(ctx, row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return toInviteModel(row), nil
}

func (r *TenantRepo) CreateInvite(ctx context.Context, inv *db.BunTenantInvite) error {
	_, err := r.alldb.NewInsert(ctx, inv).Exec(ctx)
	return err
}

func (r *TenantRepo) FindPendingInvite(ctx context.Context, email, branchID string) (*model.TenantInvite, error) {
	return r.scanInvite(ctx, "lower(ti.email) = lower(?) AND ti.branch_id = ? AND ti.status = 'pending'", email, branchID)
}

func (r *TenantRepo) FindInviteByID(ctx context.Context, id string) (*model.TenantInvite, error) {
	return r.scanInvite(ctx, "ti.id = ?", id)
}

// FindInviteByToken resolves a public invite link. Only live (pending,
// unexpired) invites resolve — anything else behaves as "not found" so link
// validity is never leaked.
func (r *TenantRepo) FindInviteByToken(ctx context.Context, token string) (*model.TenantInvite, error) {
	if token == "" {
		return nil, nil
	}
	return r.scanInvite(ctx, "ti.token = ? AND ti.status = 'pending' AND ti.expires_at > NOW()", token)
}

func (r *TenantRepo) InviteToken(ctx context.Context, id string) (string, error) {
	inv := new(db.BunTenantInvite)
	if err := r.alldb.NewSelect(ctx, inv).Column("token").Where("id = ?", id).Scan(ctx); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	if inv.Token == nil {
		return "", nil
	}
	return *inv.Token, nil
}

func (r *TenantRepo) SetInviteToken(ctx context.Context, id, token string) error {
	_, err := r.raw.NewUpdate().Table("tenant_invites").
		Set("token = ?", token).
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// CreateInviteTx inserts the invite row on the caller's transaction.
func (r *TenantRepo) CreateInviteTx(ctx context.Context, tx bun.Tx, inv *db.BunTenantInvite) error {
	_, err := tx.NewInsert().Model(inv).Exec(ctx)
	return err
}

// SetInviteTokenTx is SetInviteToken bound to the caller's transaction.
func (r *TenantRepo) SetInviteTokenTx(ctx context.Context, tx bun.Tx, id, token string) error {
	_, err := tx.NewUpdate().Table("tenant_invites").
		Set("token = ?", token).
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// RefreshInviteTx extends the invite's expiry on the caller's transaction.
// Unlike RefreshInvite it does not re-read the row; the caller re-reads
// outside the transaction if it needs the refreshed values.
func (r *TenantRepo) RefreshInviteTx(ctx context.Context, tx bun.Tx, id string) error {
	_, err := tx.NewUpdate().Table("tenant_invites").
		Set("status = 'pending'").
		Set("expires_at = NOW() + INTERVAL '7 days'").
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *TenantRepo) ListInvitesByBranch(ctx context.Context, branchID string) ([]*model.TenantInvite, error) {
	var rows []*inviteRow
	query := inviteJoin + ` WHERE ti.branch_id = ? ORDER BY ti.created_at DESC`
	if err := r.raw.NewRaw(query, branchID).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	result := make([]*model.TenantInvite, len(rows))
	for i, row := range rows {
		result[i] = toInviteModel(row)
	}
	return result, nil
}

func (r *TenantRepo) AcceptInvite(ctx context.Context, email, branchID string) error {
	_, err := r.raw.NewUpdate().Table("tenant_invites").
		Set("status = 'accepted'").
		Set("accepted_at = NOW()").
		Set("updated_at = NOW()").
		Where("lower(email) = lower(?)", email).
		Where("branch_id = ?", branchID).
		Where("status = 'pending'").
		Exec(ctx)
	return err
}

func (r *TenantRepo) RefreshInvite(ctx context.Context, id string) (*model.TenantInvite, error) {
	if _, err := r.raw.NewUpdate().Table("tenant_invites").
		Set("status = 'pending'").
		Set("expires_at = NOW() + INTERVAL '7 days'").
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx); err != nil {
		return nil, err
	}
	return r.FindInviteByID(ctx, id)
}

func (r *TenantRepo) FindAddressByID(ctx context.Context, id string) (*db.BunAddress, error) {
	addr := new(db.BunAddress)
	err := r.branchdb.NewSelect(ctx, addr).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return addr, nil
}

func (r *TenantRepo) CreateAddress(ctx context.Context, addr *db.BunAddress) error {
	_, err := r.branchdb.NewInsert(ctx, addr).Exec(ctx)
	return err
}

func (r *TenantRepo) UpdateAddress(ctx context.Context, id string, addr *db.BunAddress) error {
	_, err := r.branchdb.NewUpdate(ctx, addr).Where("id = ?", id).Exec(ctx)
	return err
}
