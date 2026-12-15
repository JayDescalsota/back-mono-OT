package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/graph/model"
	hrdb "github.com/clinicmanager/services/hr/db"
	tenantdb "github.com/clinicmanager/services/tenant/db"
	usermodel "github.com/clinicmanager/services/user/graph/model"
	sharedCtx "github.com/clinicmanager/shared/context"
)

// parseOptionalTime parses an RFC 3339 timestamp or returns nil for empty
// input, so optional clock times stay null instead of erroring.
//
// Lives here (not in schema.resolvers.go) so gqlgen regeneration never
// relocates it into a commented-out block.
func parseOptionalTime(s *string, field string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(*s))
	if err != nil {
		return nil, fmt.Errorf("%s must be an RFC 3339 timestamp", field)
	}
	return &t, nil
}

// suspendBranchAccessOnTermination deactivates a user's assignments on a
// branch when HR ends their employment (HR-wins roster sync). Shared by
// profile upserts and status changes so both paths enforce the rule
// identically. Reactivation is always manual — HR enrollment alone never
// restores access.
func (r *mutationResolver) suspendBranchAccessOnTermination(ctx context.Context, branchID string, profile *hrdb.BunHRStaffProfile) error {
	if profile == nil || profile.Status != "terminated" {
		return nil
	}
	return r.TenantService.DeactivateUserBranchAssignments(ctx, profile.UserID, branchID)
}

// requireSystemRoleEditor refuses the mutation when the target role is a
// system role and the caller is not a super-admin. Regular roles stay
// editable by branch admins exactly as before.
//
// Lives here (not in schema.resolvers.go) so gqlgen regeneration never
// relocates it.
func (r *mutationResolver) requireSystemRoleEditor(ctx context.Context, roleID string) error {
	role, err := r.TenantService.GetRoleByID(ctx, roleID)
	if err != nil || role == nil {
		// Unknown role: let the service produce its own "not found" error.
		return err
	}
	if role.IsSystemRole {
		return r.Resolver.requirePlatformAdmin(ctx)
	}
	return nil
}

// requireHRApp gates every HR operation on an active HR-app link for the
// branch. Clinic context alone is never enough, even for branch admins:
// without this, any authenticated caller with a tenant header could read or
// write employment records.
func (r *Resolver) requireHRApp(ctx context.Context, branchID string) error {
	return r.TenantService.RequireHRApp(ctx, branchID)
}

// canSeePayroll decides whether the caller may view someone else's pay.
// HR-app context is required first; then either the caller is looking at
// their own payslips, or they hold hr.payroll read/write on the branch.
func (r *Resolver) canSeePayroll(ctx context.Context, branchID, targetUserID string) error {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID != "" && tctx.UserID == targetUserID {
		return nil
	}
	return r.requireHRPermission(ctx, branchID, "hr.payroll", "read")
}

// requireHRPermission gates an HR capability beyond app context: the caller
// must hold the given resource+action on the branch (write implies read).
// Super-admins bypass the role check (platform-admin override, mirroring
// requirePlatformAdmin elsewhere); the HR app-context check still applies.
func (r *Resolver) requireHRPermission(ctx context.Context, branchID, resource, action string) error {
	if err := r.requireHRApp(ctx, branchID); err != nil {
		return err
	}
	if err := r.requirePlatformAdmin(ctx); err == nil {
		return nil
	}
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" || tctx.TenantID == "" {
		return fmt.Errorf("user not authenticated")
	}
	assignments, err := r.TenantService.GetAssignmentsByUserAndTenant(ctx, tctx.UserID, tctx.TenantID)
	if err != nil {
		return err
	}
	for _, a := range assignments {
		if a == nil || !a.IsActive || a.Branch == nil || a.Branch.ID != branchID || a.Role == nil {
			continue
		}
		perms, err := r.TenantService.GetPermissionsByRole(ctx, a.Role.ID)
		if err != nil {
			return err
		}
		for _, p := range perms {
			if p.Resource != resource {
				continue
			}
			if p.Action == action || (action == "read" && p.Action == "write") {
				return nil
			}
		}
	}
	return fmt.Errorf("forbidden: hr %s %s access required", resource, action)
}

func tenantAddressFromInput(input model.AddressInput) *tenantdb.BunAddress {
	baranggay := ""
	if input.Baranggay != nil {
		baranggay = *input.Baranggay
	}
	country := "Philippines"
	if input.Country != nil {
		country = *input.Country
	}
	return &tenantdb.BunAddress{
		Address:   input.Address,
		Baranggay: baranggay,
		City:      input.City,
		State:     input.State,
		ZipCode:   input.ZipCode,
		Country:   country,
	}
}

// toSvc converts a monolith graph model input into the sibling service
// graph model input. Shapes are generated from identical schema fragments,
// so a JSON round-trip is exact.
func toSvc[To any](in any) (To, error) {
	var out To
	raw, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	return out, nil
}

func mustToSvc[To any](in any) To {
	out, err := toSvc[To](in)
	if err != nil {
		panic(err)
	}
	return out
}

// fromSvc converts a service graph model output into the monolith model.
func fromSvc[To any](in any) (To, error) {
	var out To
	raw, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	return out, nil
}

// enrichUser fills assignments + full profile address for a monolith User
// converted from the user service model.
func (r *Resolver) enrichUser(ctx context.Context, u *model.User) (*model.User, error) {
	if u == nil {
		return nil, nil
	}
	aa, err := r.TenantService.GetAssignmentsByUser(ctx, u.ID)
	if err == nil && aa != nil {
		conv, err := fromSvc[[]*model.TenantUserAssignment](aa)
		if err == nil {
			u.Assignments = conv
		}
	}
	if u.Assignments == nil {
		u.Assignments = []*model.TenantUserAssignment{}
	}
	if u.Profile != nil && u.Profile.Address != nil && u.Profile.Address.ID != "" {
		if full, err := r.TenantService.GetAddressByID(ctx, u.Profile.Address.ID); err == nil && full != nil {
			u.Profile.Address = full
		}
	}
	return u, nil
}

func (r *Resolver) userFromSvc(ctx context.Context, svcUser *usermodel.User) (*model.User, error) {
	if svcUser == nil {
		return nil, nil
	}
	u, err := fromSvc[*model.User](svcUser)
	if err != nil {
		return nil, err
	}
	return r.enrichUser(ctx, u)
}

func (r *Resolver) practitionerUser(ctx context.Context, id *string) (*model.User, error) {
	if id == nil || *id == "" {
		return nil, nil
	}
	su, err := r.UserService.FindUserByID(ctx, *id)
	if err != nil || su == nil {
		// Fall back to an ID-only stub (federation-era behavior) so
		// appointment queries keep working when the account is gone.
		return &model.User{ID: *id, Assignments: []*model.TenantUserAssignment{}}, nil
	}
	return r.userFromSvc(ctx, su)
}

// requirePlatformAdmin gates platform-admin operations on the super_admin
// app role (checked against the database, never the JWT). Call it as the
// first line of every platform-only resolver.
func (r *Resolver) requirePlatformAdmin(ctx context.Context) error {
	return r.UserService.RequireSuperAdmin(ctx)
}

// matchUserSearch reports whether a user matches a free-text search against
// their email or profile name (case-insensitive, partial).
func matchUserSearch(u *model.User, search string) bool {
	needle := strings.ToLower(strings.TrimSpace(search))
	haystacks := []string{strings.ToLower(u.Email)}
	if u.Profile != nil {
		fullName := u.Profile.FirstName
		if u.Profile.LastName != nil {
			fullName = strings.TrimSpace(fullName + " " + *u.Profile.LastName)
		}
		haystacks = append(haystacks, strings.ToLower(u.Profile.FirstName), strings.ToLower(fullName))
	}
	for _, h := range haystacks {
		if h != "" && strings.Contains(h, needle) {
			return true
		}
	}
	return false
}

// hasAppRoleName reports whether a user holds an app role by name.
func hasAppRoleName(u *model.User, roleName string) bool {
	for _, role := range u.AppRoles {
		if role.Name == roleName {
			return true
		}
	}
	return false
}
