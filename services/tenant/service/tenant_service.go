package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	maildb "github.com/clinicmanager/services/mail/db"
	mailrepo "github.com/clinicmanager/services/mail/repository"
	"github.com/clinicmanager/services/tenant/db"
	"github.com/clinicmanager/services/tenant/graph/model"
	"github.com/clinicmanager/services/tenant/repository"
	"github.com/clinicmanager/shared/cache"
	sharedctx "github.com/clinicmanager/shared/context"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/uptrace/bun"
)

// UserCredentials is the authenticated account backing an invite acceptance.
type UserCredentials struct {
	UserID       string
	Token        string
	RefreshToken string
	Email        string
}

// UserAccountClient provisions/authenticates accounts in the user service.
// Tenant owns invites but must never touch the users table (separate database);
// all account operations go through this client (HTTP in prod, fake in tests).
// The invite token is verified inside the user service against the tenant,
// so inbox control is proven before the account is marked validated.
type UserAccountClient interface {
	AcceptInvite(ctx context.Context, token, name, password string) (*UserCredentials, error)
}

type TenantService struct {
	tenantRepo repository.TenantRepository
	Cache      *redis.Client

	// Optional integrations, wired in main.go. Nil-safe: with no MailOutbox
	// the invite flows persist invites without an email obligation (legacy
	// wiring and unit tests).
	MailOutbox   mailrepo.OutboxRepository
	UserAccounts UserAccountClient
	FrontendURL  string
	UserSvcURL   string
}

func NewTenantService(tenantRepo repository.TenantRepository, cacheClient *redis.Client) *TenantService {
	return &TenantService{tenantRepo: tenantRepo, Cache: cacheClient}
}

func newInviteToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *TenantService) inviteLink(token string) string {
	base := strings.TrimRight(s.FrontendURL, "/")
	if base == "" {
		return ""
	}
	return base + "/auth/accept-invite?token=" + token
}

// inviteMailContent builds the invite email's subject and body. It returns an
// empty subject when no frontend URL is configured, because an invite email
// without its link is useless — the caller then skips the outbox row.
func (s *TenantService) inviteMailContent(branchName, roleName, token string) (subject, body string) {
	link := s.inviteLink(token)
	if link == "" {
		return "", ""
	}
	subject = fmt.Sprintf("You're invited to join %s", branchName)
	body = fmt.Sprintf("You've been invited to join %s as %s.\n\nCreate your account here:\n%s\n\nThis link expires in 7 days.", branchName, roleName, link)
	return subject, body
}

// writeInvite commits the invite change (create, or refresh with optional
// token backfill) TOGETHER with its email obligation in one transaction via
// the outbox: either both exist or neither does, so a persisted invite can
// never be missing its mail. Delivery itself is the worker's job.
//
// When no MailOutbox is wired (or there is no link to send), it falls back to
// the plain repo calls — the invite still persists, just without the durable
// email guarantee.
func (s *TenantService) writeInvite(ctx context.Context, email, refreshID, setTokenID, token string, inv *db.BunTenantInvite, subject, body string, refID *string) error {
	write := func(ctx context.Context, tx bun.Tx) error {
		if setTokenID != "" {
			if err := s.tenantRepo.SetInviteTokenTx(ctx, tx, setTokenID, token); err != nil {
				return err
			}
		}
		if refreshID != "" {
			return s.tenantRepo.RefreshInviteTx(ctx, tx, refreshID)
		}
		return s.tenantRepo.CreateInviteTx(ctx, tx, inv)
	}
	if s.MailOutbox == nil || subject == "" {
		if setTokenID != "" {
			if err := s.tenantRepo.SetInviteToken(ctx, setTokenID, token); err != nil {
				return err
			}
		}
		if refreshID != "" {
			_, err := s.tenantRepo.RefreshInvite(ctx, refreshID)
			return err
		}
		return s.tenantRepo.CreateInvite(ctx, inv)
	}
	return s.MailOutbox.EnqueueAtomic(ctx, maildb.NewOutboxRow(email, subject, body, maildb.KindInvite, refID), write)
}

// userAccounts returns the configured client or a default HTTP client.
func (s *TenantService) userAccounts() UserAccountClient {
	if s.UserAccounts != nil {
		return s.UserAccounts
	}
	// Proxy: nil — service-to-service calls must stay on the docker network.
	// (The runtime injects HTTP(S)_PROXY without clinic hosts in NO_PROXY,
	// which otherwise routes internal calls to an external proxy → 502.)
	transport := &http.Transport{Proxy: nil}
	return &httpUserClient{baseURL: strings.TrimRight(s.UserSvcURL, "/"), http: &http.Client{Timeout: 10 * time.Second, Transport: transport}}
}

// httpUserClient talks to the user service's public REST + GraphQL endpoints.
type httpUserClient struct {
	baseURL string
	http    *http.Client
}

type authPayload struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refreshToken"`
	User         struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

func (c *httpUserClient) postJSON(ctx context.Context, path string, reqBody interface{}) (int, []byte, error) {
	data, err := json.Marshal(reqBody)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

// AcceptInvite provisions (or authenticates) the account behind an invite link
// and returns session credentials. Inbox control is proven by the token,
// which the user service re-verifies against the tenant before proceeding.
func (c *httpUserClient) AcceptInvite(ctx context.Context, token, name, password string) (*UserCredentials, error) {
	status, body, err := c.postJSON(ctx, "/invite-accept", map[string]string{"token": token, "name": name, "password": password})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("account setup failed (HTTP %d): %s", status, strings.TrimSpace(string(body)))
	}
	var p authPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	if p.User.ID == "" || p.Token == "" {
		return nil, fmt.Errorf("account setup returned an incomplete session")
	}
	return &UserCredentials{UserID: p.User.ID, Token: p.Token, RefreshToken: p.RefreshToken, Email: p.User.Email}, nil
}

func (s *TenantService) cacheGet(ctx context.Context, key string, dest interface{}) (bool, error) {
	if s.Cache == nil {
		return false, nil
	}
	val, err := s.Cache.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(val, dest); err != nil {
		return false, err
	}
	return true, nil
}

func (s *TenantService) cacheSet(ctx context.Context, key string, val interface{}) error {
	if s.Cache == nil {
		return nil
	}
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return s.Cache.Set(ctx, key, data, cache.DefaultTTL).Err()
}

func (s *TenantService) cacheDel(ctx context.Context, keys ...string) {
	if s.Cache == nil {
		return
	}
	s.Cache.Del(ctx, keys...)
}

func (s *TenantService) GetTenantByID(ctx context.Context, id string) (*db.BunTenant, error) {
	ck := cache.Key("tenant", "tenant", id)
	var cached db.BunTenant
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.tenantRepo.FindTenantByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *TenantService) GetBranchByID(ctx context.Context, id string) (*db.BunBranch, error) {
	ck := cache.Key("tenant", "branch", id)
	var cached db.BunBranch
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.tenantRepo.FindBranchByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

// HRAppName is the apps-catalog name of the HR application. App IDs are
// seed data (never hardcoded); resolve through FindAppByName instead.
const HRAppName = "hr-web"

// ListBranchApps returns every app link on a branch, primary first.
func (s *TenantService) ListBranchApps(ctx context.Context, branchID string) ([]*db.BunBranchApp, error) {
	return s.tenantRepo.ListBranchApps(ctx, branchID)
}

// ListMyBranchApps returns the active app links for every branch the caller
// is assigned to. The selector uses this to show each app workspace (Clinic,
// HR) the branch carries — assignments alone only carry the primary app.
func (s *TenantService) ListMyBranchApps(ctx context.Context) ([]*db.BunBranchApp, error) {
	tctx := sharedctx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	assignments, err := s.tenantRepo.FindAssignmentsByUser(ctx, tctx.UserID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var branchIDs []string
	for _, a := range assignments {
		if a == nil || !a.IsActive || a.Branch == nil || a.Branch.ID == "" {
			continue
		}
		if !seen[a.Branch.ID] {
			seen[a.Branch.ID] = true
			branchIDs = append(branchIDs, a.Branch.ID)
		}
	}
	return s.tenantRepo.ListBranchAppLinks(ctx, branchIDs)
}

// EnableBranchApp links an app to a branch (idempotent). Only the primary
// flag is mutable on re-enable; use DisableBranchApp to switch an app off.
func (s *TenantService) EnableBranchApp(ctx context.Context, branchID, appID string, primary bool) error {
	return s.tenantRepo.EnableBranchApp(ctx, branchID, appID, primary)
}

// DisableBranchApp deactivates an app link without deleting history.
func (s *TenantService) DisableBranchApp(ctx context.Context, branchID, appID string) error {
	return s.tenantRepo.DisableBranchApp(ctx, branchID, appID)
}

// RequireBranchApp enforces that an app is enabled on a branch. HR resolvers
// call this (via RequireHRApp) instead of trusting the client-supplied
// x-app-id header: a valid link must exist and be active.
func (s *TenantService) RequireBranchApp(ctx context.Context, branchID, appID string) error {
	ok, err := s.tenantRepo.BranchHasApp(ctx, branchID, appID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("app is not enabled for this branch")
	}
	return nil
}

// RequireHRApp gates every HR operation on two facts: the caller is acting in
// HR app context (x-app-id == the HR app, never clinic), AND the branch
// carries an active HR link. Clinic context alone is never enough, even for
// branch admins or super-admins — HR data requires HR context, period.
func (s *TenantService) RequireHRApp(ctx context.Context, branchID string) error {
	app, err := s.tenantRepo.FindAppByName(ctx, HRAppName)
	if err != nil {
		return err
	}
	if app == nil {
		return fmt.Errorf("HR app is not installed")
	}
	if sharedctx.FromContext(ctx).AppID != app.ID {
		return fmt.Errorf("HR app context required")
	}
	return s.RequireBranchApp(ctx, branchID, app.ID)
}

// NormalizeMeasurementSystem validates the branch measurement preference and
// returns its canonical lowercase form ("metric" or "imperial").
func (s *TenantService) NormalizeMeasurementSystem(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "metric":
		return "metric", nil
	case "imperial":
		return "imperial", nil
	default:
		return "", fmt.Errorf("measurement system must be \"metric\" or \"imperial\"")
	}
}

// NormalizeCurrency validates an ISO 4217 branch currency code.
func (s *TenantService) NormalizeCurrency(value string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(value))
	if code == "" {
		return "", fmt.Errorf("currency is required")
	}
	if len(code) != 3 {
		return "", fmt.Errorf("currency must be a 3-letter ISO 4217 code")
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return "", fmt.Errorf("currency must be a 3-letter ISO 4217 code")
		}
	}
	return code, nil
}

func (s *TenantService) UpdateBranch(ctx context.Context, id string, branch *db.BunBranch) error {
	err := s.tenantRepo.UpdateBranch(ctx, id, branch)
	if err == nil {
		s.cacheDel(ctx, cache.Key("tenant", "branch", id))
	}
	return err
}

func (s *TenantService) UpdateBranchWithAddress(ctx context.Context, id string, branch *db.BunBranch, address *db.BunAddress) error {
	err := s.tenantRepo.UpdateBranchWithAddress(ctx, id, branch, address)
	if err == nil {
		s.cacheDel(ctx, cache.Key("tenant", "branch", id))
	}
	return err
}

func (s *TenantService) GetRoleByID(ctx context.Context, id string) (*db.BunTenantRole, error) {
	ck := cache.Key("tenant", "role", id)
	var cached db.BunTenantRole
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.tenantRepo.FindRoleByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *TenantService) GetRolesByBranch(ctx context.Context, branchID string) ([]*db.BunTenantRole, error) {
	roles, err := s.tenantRepo.ListRolesByBranch(ctx, branchID)
	if err != nil {
		return nil, err
	}
	if err := s.loadRolePermissions(ctx, roles); err != nil {
		return nil, err
	}
	return roles, nil
}

func (s *TenantService) loadRolePermissions(ctx context.Context, roles []*db.BunTenantRole) error {
	roleIDs := make([]string, 0, len(roles))
	seen := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		if role == nil {
			continue
		}
		if _, ok := seen[role.ID]; !ok {
			seen[role.ID] = struct{}{}
			roleIDs = append(roleIDs, role.ID)
		}
	}
	permissionsByRole, err := s.tenantRepo.FindPermissionsByRoles(ctx, roleIDs)
	if err != nil {
		return err
	}
	for _, role := range roles {
		if role != nil {
			role.Permissions = permissionsByRole[role.ID]
			if role.Permissions == nil {
				role.Permissions = []*db.BunTenantPermission{}
			}
		}
	}
	return nil
}

func (s *TenantService) GetPermissionByID(ctx context.Context, id string) (*db.BunTenantPermission, error) {
	ck := cache.Key("tenant", "permission", id)
	var cached db.BunTenantPermission
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.tenantRepo.FindPermissionByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *TenantService) GetPermissionsByRole(ctx context.Context, roleID string) ([]*db.BunTenantPermission, error) {
	return s.tenantRepo.FindPermissionsByRole(ctx, roleID)
}

func (s *TenantService) ListPermissions(ctx context.Context, branchID string) ([]*db.BunTenantPermission, error) {
	return s.tenantRepo.ListPermissions(ctx, branchID)
}

func (s *TenantService) ListModules(ctx context.Context) ([]*db.BunModule, error) {
	return s.tenantRepo.ListModules(ctx)
}

func (s *TenantService) CreateTenantRole(ctx context.Context, name, branchID string, description *string, isSystemRole bool) (*db.BunTenantRole, error) {
	branch, err := s.tenantRepo.FindBranchByID(ctx, branchID)
	if err != nil {
		return nil, err
	}
	if branch == nil {
		return nil, fmt.Errorf("branch not found")
	}
	role := &db.BunTenantRole{
		ID:           uuid.NewString(),
		Name:         name,
		Description:  description,
		TenantID:     &branch.TenantID,
		BranchID:     &branchID,
		IsSystemRole: isSystemRole,
		IsActive:     true,
	}
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		role.CreatedBy = &ct.UserID
		role.UpdatedBy = &ct.UserID
	}
	if err := s.tenantRepo.CreateRole(ctx, role); err != nil {
		return nil, err
	}
	return role, nil
}

func (s *TenantService) SetRoleActive(ctx context.Context, id string, isActive bool) (*db.BunTenantRole, error) {
	role, err := s.tenantRepo.SetRoleActive(ctx, id, isActive)
	if err == nil {
		s.cacheDel(ctx, cache.Key("tenant", "role", id))
	}
	return role, err
}

// managedPageResources mirrors the frontend access-management modules
// (web/src/lib/permissions.ts MODULES). Saves from that UI replace links
// for these resources only; anything else linked to the role is preserved.
var managedPageResources = map[string]bool{
	"dashboard":                     true,
	"patients":                      true,
	"patient-detail":                true,
	"patient-detail.soap":           true,
	"patient-detail.goals":          true,
	"patient-detail.treatment_plan": true,
	"patient-detail.assessments":    true,
	"schedule":                      true,
	"assessments":                   true,
	"messaging":                     true,
	"billing":                       true,
	"referrals":                     true,
	"staff":                         true,
	"admin":                         true,
	"admin.branch-settings":         true,
	"admin.access-management":       true,
	"admin.user-management":         true,
	"admin.appearance":              true,
	"admin.services":                true,
	"admin.templates":               true,
	"settings":                      true,
}

func (s *TenantService) SetRolePermissions(ctx context.Context, roleID string, permissionIDs []string) (*db.BunTenantRole, error) {
	role, err := s.tenantRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, fmt.Errorf("role not found")
	}
	// Self-heal the branch catalog so refs saved by clients always resolve.
	// Idempotent: only missing definitions are created.
	if role.BranchID != nil {
		branch, err := s.tenantRepo.FindBranchByID(ctx, *role.BranchID)
		if err != nil {
			return nil, err
		}
		if branch != nil {
			if _, err := s.ensurePermissionDefinitions(ctx, branch); err != nil {
				return nil, err
			}
		}
	}
	// The frontend sends permission refs as "resource:action" strings; also
	// accept raw permission UUIDs for API callers.
	resolved := make([]string, 0, len(permissionIDs))
	var needLookup bool
	for _, pid := range permissionIDs {
		if strings.Contains(pid, ":") {
			needLookup = true
			break
		}
	}
	byRef := map[string]string{}
	if needLookup {
		branchID := ""
		if role.BranchID != nil {
			branchID = *role.BranchID
		}
		perms, err := s.tenantRepo.ListPermissions(ctx, branchID)
		if err != nil {
			return nil, err
		}
		for _, p := range perms {
			byRef[p.Resource+":"+p.Action] = p.ID
		}
	}
	for _, pid := range permissionIDs {
		if strings.Contains(pid, ":") {
			id, ok := byRef[pid]
			if !ok {
				return nil, fmt.Errorf("unknown permission ref %q for this branch", pid)
			}
			resolved = append(resolved, id)
			continue
		}
		if perm, err := s.tenantRepo.FindPermissionByID(ctx, pid); err != nil || perm == nil {
			if err == nil {
				err = fmt.Errorf("permission not found: %s", pid)
			}
			return nil, err
		}
		resolved = append(resolved, pid)
	}
	// Preserve permissions the access-management UI does not model (record-
	// level access, scope variants): only page-module links are replaced so
	// saving a role never wipes seed-managed access. The one exception is an
	// explicitly empty grant list — the UI only produces that when every
	// module is set to "none", which must mean deny everything, or the role
	// could never be locked out through the UI.
	current, err := s.tenantRepo.FindPermissionsByRole(ctx, roleID)
	if err != nil {
		return nil, err
	}
	final := []string{}
	if len(resolved) > 0 {
		seen := map[string]bool{}
		for _, p := range current {
			if managedPageResources[p.Resource] {
				continue
			}
			if !seen[p.ID] {
				seen[p.ID] = true
				final = append(final, p.ID)
			}
		}
		for _, id := range resolved {
			if !seen[id] {
				seen[id] = true
				final = append(final, id)
			}
		}
	}
	if err := s.tenantRepo.ReplaceRolePermissions(ctx, roleID, final); err != nil {
		return nil, err
	}
	return role, nil
}

func (s *TenantService) GetAssignmentsByUser(ctx context.Context, userID string) ([]*model.TenantUserAssignment, error) {
	return s.tenantRepo.FindAssignmentsByUser(ctx, userID)
}

func (s *TenantService) GetAssignmentsByUserWithPermissions(ctx context.Context, userID string) ([]*model.TenantUserAssignment, error) {
	assignments, err := s.tenantRepo.FindAssignmentsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles := make([]*db.BunTenantRole, 0, len(assignments))
	for _, assignment := range assignments {
		if assignment != nil && assignment.Role != nil {
			roles = append(roles, assignment.Role)
		}
	}
	if err := s.loadRolePermissions(ctx, roles); err != nil {
		return nil, err
	}
	return assignments, nil
}

func (s *TenantService) GetAssignmentsByUserAndTenant(ctx context.Context, userID, tenantID string) ([]*model.TenantUserAssignment, error) {
	return s.tenantRepo.FindAssignmentsByUserAndTenant(ctx, userID, tenantID)
}

func (s *TenantService) ListAssignmentsByBranch(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error) {
	return s.tenantRepo.FindAssignmentsByBranch(ctx, branchID)
}

// ListAllBranches returns every branch across all tenants, ignoring header
// tenant scoping. Callers must require platform admin (super_admin).
func (s *TenantService) ListAllBranches(ctx context.Context) ([]*db.BunBranch, error) {
	return s.tenantRepo.ListAllBranches(ctx)
}

// ListAllAssignments returns assignments across all tenants, optionally
// filtered to one branch. Callers must require platform admin.
func (s *TenantService) ListAllAssignments(ctx context.Context, branchID string) ([]*model.TenantUserAssignment, error) {
	return s.tenantRepo.ListAllAssignments(ctx, branchID)
}

func (s *TenantService) ListInvitesByBranch(ctx context.Context, branchID string) ([]*model.TenantInvite, error) {
	return s.tenantRepo.ListInvitesByBranch(ctx, branchID)
}

// checkRoleForBranch ensures a role may be granted in the given branch.
func checkRoleForBranch(role *db.BunTenantRole, branch *db.BunBranch) error {
	if role.BranchID != nil && *role.BranchID != branch.ID {
		return fmt.Errorf("role does not belong to this branch")
	}
	if role.BranchID == nil && role.TenantID != nil && *role.TenantID != branch.TenantID {
		return fmt.Errorf("role does not belong to this tenant")
	}
	return nil
}

func (s *TenantService) InviteUser(ctx context.Context, email, branchID, roleID string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return false, fmt.Errorf("email is required")
	}
	branch, err := s.tenantRepo.FindBranchByID(ctx, branchID)
	if err != nil {
		return false, err
	}
	if branch == nil {
		return false, fmt.Errorf("branch not found")
	}
	role, err := s.tenantRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		return false, err
	}
	if role == nil {
		return false, fmt.Errorf("role not found")
	}
	if err := checkRoleForBranch(role, branch); err != nil {
		return false, err
	}
	var assignedBy *string
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		assignedBy = &ct.UserID
	}
	// The tenant database cannot resolve emails to user IDs (users live in the
	// user service's database), so every invite becomes a pending invite with
	// an emailed link — including for addresses that already have accounts.
	// Idempotent per email+branch.
	pending, err := s.tenantRepo.FindPendingInvite(ctx, email, branchID)
	if err != nil {
		return false, err
	}
	var token string
	var inv *db.BunTenantInvite
	setTokenID := ""
	if pending != nil {
		token, err = s.tenantRepo.InviteToken(ctx, pending.ID)
		if err != nil {
			return false, err
		}
		if token == "" {
			// Legacy row without a token: backfill it inside the same
			// transaction as the refresh below (see writeInvite).
			token, err = newInviteToken()
			if err != nil {
				return false, err
			}
			setTokenID = pending.ID
		}
	} else {
		token, err = newInviteToken()
		if err != nil {
			return false, err
		}
		inv = &db.BunTenantInvite{
			ID:        uuid.NewString(),
			Email:     email,
			BranchID:  branchID,
			TenantID:  branch.TenantID,
			RoleID:    roleID,
			Status:    "pending",
			Token:     &token,
			InvitedBy: assignedBy,
			ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		}
	}

	// The invite change and its email obligation are ONE unit: both commit or
	// neither does (writeInvite enqueues the mail via the outbox).
	subject, body := s.inviteMailContent(branch.Name, role.Name, token)
	refreshID := ""
	var refID *string
	if pending != nil {
		refreshID = pending.ID
		refID = &pending.ID
	} else {
		refID = &inv.ID
	}
	if err := s.writeInvite(ctx, email, refreshID, setTokenID, token, inv, subject, body, refID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *TenantService) ResendInvite(ctx context.Context, id string) (*model.TenantInvite, error) {
	inv, err := s.tenantRepo.FindInviteByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return nil, fmt.Errorf("invite not found")
	}
	if inv.Status == "accepted" {
		return nil, fmt.Errorf("invite already accepted")
	}
	token, err := s.tenantRepo.InviteToken(ctx, id)
	if err != nil {
		return nil, err
	}
	setTokenID := ""
	if token == "" {
		token, err = newInviteToken()
		if err != nil {
			return nil, err
		}
		setTokenID = id
	}
	// Refresh and email obligation commit together (writeInvite enqueues the
	// mail via the outbox); re-read afterwards for the refreshed row.
	subject, body := s.inviteMailContent(inv.Branch.Name, inv.Role.Name, token)
	if err := s.writeInvite(ctx, inv.Email, id, setTokenID, token, nil, subject, body, &inv.ID); err != nil {
		return nil, err
	}
	return s.tenantRepo.FindInviteByID(ctx, id)
}

func (s *TenantService) InviteByToken(ctx context.Context, token string) (*model.TenantInvite, error) {
	return s.tenantRepo.FindInviteByToken(ctx, token)
}

// AcceptInvite converts a pending invite link into an account + assignment.
// The email is fixed from the invite (never client-supplied). Account
// provisioning goes through the user service; the assignment is written here.
func (s *TenantService) AcceptInvite(ctx context.Context, token, name, password string) (*model.AcceptInvitePayload, error) {
	inv, err := s.tenantRepo.FindInviteByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return nil, fmt.Errorf("invalid or expired invite link")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if len(password) < 8 {
		return nil, fmt.Errorf("password must be at least 8 characters")
	}
	creds, err := s.userAccounts().AcceptInvite(ctx, token, name, password)
	if err != nil {
		return nil, err
	}
	var assignedBy *string
	if ct := sharedctx.FromContext(ctx); ct.UserID != "" {
		assignedBy = &ct.UserID
	}
	branch, err := s.tenantRepo.FindBranchByID(ctx, inv.Branch.ID)
	if err != nil {
		return nil, err
	}
	if branch == nil {
		return nil, fmt.Errorf("branch not found")
	}
	if err := s.tenantRepo.UpsertAssignment(ctx, creds.UserID, branch.ID, branch.TenantID, inv.Role.ID, assignedBy); err != nil {
		return nil, err
	}
	if err := s.tenantRepo.AcceptInvite(ctx, inv.Email, branch.ID); err != nil {
		return nil, err
	}
	return &model.AcceptInvitePayload{
		Token:        creds.Token,
		RefreshToken: creds.RefreshToken,
		UserID:       creds.UserID,
		Email:        inv.Email,
	}, nil
}

func (s *TenantService) UpdateAssignment(ctx context.Context, id, roleID string) (*model.TenantUserAssignment, error) {
	current, err := s.tenantRepo.FindAssignmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, fmt.Errorf("assignment not found")
	}
	role, err := s.tenantRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, fmt.Errorf("role not found")
	}
	if role.BranchID != nil && *role.BranchID != current.Branch.ID {
		return nil, fmt.Errorf("role does not belong to this branch")
	}
	if err := s.tenantRepo.UpdateAssignmentRole(ctx, id, roleID); err != nil {
		return nil, err
	}
	return s.tenantRepo.FindAssignmentByID(ctx, id)
}

func (s *TenantService) SetAssignmentActive(ctx context.Context, id string, isActive bool) (*model.TenantUserAssignment, error) {
	current, err := s.tenantRepo.FindAssignmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, fmt.Errorf("assignment not found")
	}
	// Nobody may deactivate/reactivate their own branch assignment — the
	// user-management toggle must not lock out the caller's own account.
	// Empty caller (unit tests, internal callers) skips the check.
	if caller := sharedctx.UserIDFromCtx(ctx); caller != "" && strings.EqualFold(caller, current.UserID) {
		return nil, fmt.Errorf("you cannot change your own assignment status")
	}
	if err := s.tenantRepo.SetAssignmentActive(ctx, id, isActive); err != nil {
		return nil, err
	}
	updated, err := s.tenantRepo.FindAssignmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, fmt.Errorf("assignment not found")
	}
	return updated, nil
}

func (s *TenantService) GetAddressByID(ctx context.Context, id string) (*db.BunAddress, error) {
	return s.tenantRepo.FindAddressByID(ctx, id)
}

func (s *TenantService) CreateAddress(ctx context.Context, addr *db.BunAddress) error {
	return s.tenantRepo.CreateAddress(ctx, addr)
}

func (s *TenantService) UpdateAddress(ctx context.Context, id string, addr *db.BunAddress) error {
	return s.tenantRepo.UpdateAddress(ctx, id, addr)
}
