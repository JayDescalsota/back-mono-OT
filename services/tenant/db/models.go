package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunTenant maps to the tenants table.
// Fields with json:"-" are DB-only and hidden from the GraphQL schema.
type BunTenant struct {
	bun.BaseModel `bun:"table:tenants"`

	ID     string  `bun:"id,pk"                           json:"id"`
	Name   string  `bun:"name,notnull"                    json:"name"`
	Slug   string  `bun:"slug,notnull,unique"             json:"slug"`
	Domain *string `bun:"domain"                          json:"domain,omitempty"`
	Status string  `bun:"status,notnull,default:'active'" json:"status"`

	CreatedAt     time.Time `bun:"created_at,default:current_timestamp" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at,default:current_timestamp" json:"-"`
	CreatedBy     *string   `bun:"created_by"                           json:"-"`
	CreatedAction string    `bun:"created_action"                       json:"-"`
	UpdatedBy     *string   `bun:"updated_by"                           json:"-"`
	UpdatedAction string    `bun:"updated_action"                       json:"-"`
}

func (BunTenant) IsEntity() {}

// BunBranch maps to the branches table.
type BunBranch struct {
	bun.BaseModel `bun:"table:tenant_branches"`

	ID        string  `bun:"id,pk"                           json:"id"`
	TenantID  string  `bun:"tenant_id,notnull"               json:"tenantId"`
	Name      string  `bun:"name,notnull"                    json:"name"`
	AddressID *string `bun:"address_id"                     json:"addressId,omitempty"`
	Timezone  string  `bun:"timezone,notnull,default:'UTC'"  json:"timezone"`
	Phone     *string `bun:"phone"                           json:"phone,omitempty"`
	IsActive  bool    `bun:"is_active,notnull,default:true"  json:"isActive"`

	// AppID links the branch to the apps catalog (Clinic, Analytics,
	// Guardian Mobile, ...) so clients can group branches by app type.
	AppID string `bun:"app_id,notnull" json:"appId"`

	// MeasurementSystem selects how clinical measurements are entered and
	// displayed for this branch: "metric" (cm/kg) or "imperial" (ft·in/lbs).
	MeasurementSystem string `bun:"measurement_system,notnull,default:'metric'" json:"measurementSystem"`

	// Currency is the ISO 4217 code used to format money at this branch.
	Currency string `bun:"currency,notnull,default:'PHP'" json:"currency"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunBranch) IsEntity() {}

// BunBranchApp links a branch to the apps catalog. A branch always has its
// primary app (backfilled from tenant_branches.app_id) and may have more —
// e.g. every branch also carries the HR app. Services check these links
// (BranchHasApp/RequireBranchApp) instead of trusting the client's x-app-id.
type BunBranchApp struct {
	bun.BaseModel `bun:"table:tenant_branch_apps"`

	BranchID  string `bun:"branch_id,pk"                    json:"branchId"`
	AppID     string `bun:"app_id,pk"                       json:"appId"`
	IsPrimary bool   `bun:"is_primary,notnull,default:false" json:"isPrimary"`
	IsActive  bool   `bun:"is_active,notnull,default:true"   json:"isActive"`

	CreatedAt time.Time `bun:"created_at" json:"-"`
}

func (BunBranchApp) IsEntity() {}

// BunApp maps to the platform apps catalog. Read-only from the tenant
// service's perspective — rows are code-seeded, never written here.
type BunApp struct {
	bun.BaseModel `bun:"table:apps"`

	ID          string  `bun:"id,pk"        json:"id"`
	Name        string  `bun:"name,notnull" json:"name"`
	DisplayName string  `bun:"display_name,notnull" json:"displayName"`
	Description *string `bun:"description"  json:"description,omitempty"`
}

func (BunApp) IsEntity() {}

// BunAppRole is one row of the per-app seed blueprint: a default role every
// new branch of the app receives. System blueprints seed system roles that
// branch admins cannot edit (super-admins only).
type BunAppRole struct {
	bun.BaseModel `bun:"table:tenant_app_roles"`

	ID           string  `bun:"id,pk"                                   json:"id"`
	AppID        string  `bun:"app_id,notnull"                         json:"appId"`
	Name         string  `bun:"name,notnull"                           json:"name"`
	Description  *string `bun:"description"                            json:"description,omitempty"`
	IsSystemRole bool    `bun:"is_system_role,notnull,default:false"   json:"isSystemRole"`
	SortOrder    int     `bun:"sort_order,notnull"                    json:"sortOrder"`
}

// BunAppPermission is one row of the per-app seed blueprint: a permission
// definition every new branch of the app receives.
type BunAppPermission struct {
	bun.BaseModel `bun:"table:tenant_app_permissions"`

	ID          string  `bun:"id,pk"           json:"id"`
	AppID       string  `bun:"app_id,notnull"  json:"appId"`
	Resource    string  `bun:"resource,notnull" json:"resource"`
	Action      string  `bun:"action,notnull"  json:"action"`
	Scope       string  `bun:"scope,notnull"   json:"scope"`
	Description *string `bun:"description"     json:"description,omitempty"`
}

// BunAppRolePermission is one row of the per-app seed blueprint: a default
// (role, permission) grant applied to matching roles at branch creation.
type BunAppRolePermission struct {
	bun.BaseModel `bun:"table:tenant_app_role_permissions"`

	ID       string `bun:"id,pk"            json:"id"`
	AppID    string `bun:"app_id,notnull"   json:"appId"`
	RoleName string `bun:"role_name,notnull" json:"roleName"`
	Resource string `bun:"resource,notnull" json:"resource"`
	Action   string `bun:"action,notnull"   json:"action"`
	Scope    string `bun:"scope,notnull"    json:"scope"`
}

type BunAddress struct {
	bun.BaseModel `bun:"table:tenant_addresses"`

	ID        string `bun:"id,pk"            json:"id"`
	Address   string `bun:"address,notnull"  json:"address"`
	Baranggay string `bun:"baranggay,notnull" json:"baranggay"`
	City      string `bun:"city,notnull"     json:"city"`
	State     string `bun:"state,notnull"    json:"state"`
	ZipCode   string `bun:"zip_code,notnull" json:"zipCode"`
	Country   string `bun:"country,notnull"  json:"country"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunAddress) IsEntity() {}

// BunTenantRole maps to the tenant_roles table.
// Permissions is a relation — gqlgen will generate a field resolver for it.
type BunTenantRole struct {
	bun.BaseModel `bun:"table:tenant_roles"`

	ID           string  `bun:"id,pk"                                json:"id"`
	Name         string  `bun:"name,notnull"                         json:"name"`
	Description  *string `bun:"description"                          json:"description,omitempty"`
	TenantID     *string `bun:"tenant_id"                            json:"tenantId,omitempty"`
	BranchID     *string `bun:"branch_id"                            json:"branchId,omitempty"`
	IsSystemRole bool    `bun:"is_system_role,notnull,default:false" json:"isSystemRole"`
	IsActive     bool    `bun:"is_active,notnull,default:true"       json:"isActive"`

	CreatedAt     time.Time              `bun:"created_at" json:"-"`
	CreatedBy     *string                `bun:"created_by" json:"-"`
	CreatedAction string                 `bun:"created_action" json:"-"`
	UpdatedAt     *time.Time             `bun:"updated_at" json:"-"`
	UpdatedBy     *string                `bun:"updated_by" json:"-"`
	UpdatedAction string                 `bun:"updated_action" json:"-"`
	Permissions   []*BunTenantPermission `bun:"-" json:"permissions,omitempty"`
}

func (BunTenantRole) IsEntity() {}

// BunTenantPermission maps to the tenant_permissions table.
type BunTenantPermission struct {
	bun.BaseModel `bun:"table:tenant_permissions"`

	ID          string  `bun:"id,pk"                        json:"id"`
	Resource    string  `bun:"resource,notnull"             json:"resource"`
	Action      string  `bun:"action,notnull"               json:"action"`
	Scope       string  `bun:"scope,notnull,default:'branch'"  json:"scope"`
	Description *string `bun:"description"                  json:"description,omitempty"`
	TenantID    *string `bun:"tenant_id"                    json:"tenantId,omitempty"`
	BranchID    *string `bun:"branch_id"                    json:"branchId,omitempty"`

	CreatedAt     time.Time  `bun:"created_at" json:"-"`
	CreatedBy     *string    `bun:"created_by" json:"-"`
	CreatedAction string     `bun:"created_action" json:"-"`
	UpdatedAt     *time.Time `bun:"updated_at" json:"-"`
	UpdatedBy     *string    `bun:"updated_by" json:"-"`
	UpdatedAction string     `bun:"updated_action" json:"-"`
}

func (BunTenantPermission) IsEntity() {}

// BunModule maps to the modules table: the page-module catalog rendered by
// the access-management UI (labels, hierarchy, order, level caps).
type BunModule struct {
	bun.BaseModel `bun:"table:modules"`

	ID             string  `bun:"id,pk"                        json:"id"`
	Resource       string  `bun:"resource,notnull"             json:"resource"`
	Label          string  `bun:"label,notnull"                json:"label"`
	ParentResource *string `bun:"parent_resource"              json:"parentResource,omitempty"`
	SortOrder      int     `bun:"sort_order,notnull,default:0" json:"sortOrder"`
	MaxLevel       *string `bun:"max_level"                    json:"maxLevel,omitempty"`
	IsActive       bool    `bun:"is_active,notnull,default:true" json:"isActive"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	UpdatedAt *time.Time `bun:"updated_at" json:"-"`
}

func (BunModule) IsEntity() {}

// BunTenantInvite maps to the tenant_invites table.
// Pending invites are emails without an account yet; once the user registers
// (or if they already exist) InviteUser converts them into assignments.
type BunTenantInvite struct {
	bun.BaseModel `bun:"table:tenant_invites"`

	ID         string     `bun:"id,pk"                    json:"id"`
	Email      string     `bun:"email,notnull"            json:"email"`
	BranchID   string     `bun:"branch_id,notnull"        json:"branchId"`
	TenantID   string     `bun:"tenant_id,notnull"        json:"-"`
	RoleID     string     `bun:"role_id,notnull"          json:"-"`
	Status     string     `bun:"status,notnull,default:'pending'" json:"status"`
	Token      *string    `bun:"token,unique"             json:"-"`
	InvitedBy  *string    `bun:"invited_by"               json:"-"`
	AcceptedAt *time.Time `bun:"accepted_at"              json:"-"`
	ExpiresAt  time.Time  `bun:"expires_at,notnull"       json:"-"`

	CreatedAt time.Time `bun:"created_at" json:"-"`
	UpdatedAt time.Time `bun:"updated_at" json:"-"`
}
