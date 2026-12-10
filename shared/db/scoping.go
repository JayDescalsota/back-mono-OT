package db

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	sharedctx "github.com/clinicmanager/shared/context"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/schema"
)

var (
	ErrMissingBranchContext = errors.New("missing branch context")
	ErrScopeMismatch        = errors.New("model scope does not match context")
)

// Scope controls which context values are applied as WHERE filters automatically.
type Scope int

const (
	// ScopeBranch filters by both tenant_id AND branch_id (default — most restrictive).
	ScopeBranch Scope = iota
	// ScopeTenant filters by tenant_id only (cross-branch access).
	ScopeTenant
	// ScopeAll applies no automatic filters (unscoped/admin access).
	ScopeAll
)

// ScopedDB wraps a *bun.DB and automatically injects tenant_id and branch_id
// WHERE clauses based on context and scope configuration.
type ScopedDB struct {
	raw   *bun.DB
	conn  bun.IDB
	scope Scope
}

// DBSet holds the 3 standard database scoping levels for a service.
type DBSet struct {
	// BranchDB: tenant_id + branch_id scoped (default — use for almost all queries).
	BranchDB *ScopedDB
	// TenantDB: tenant_id scoped only (use for cross-branch queries within a tenant).
	TenantDB *ScopedDB
	// AllDB: unscoped (use ONLY for global admin or identity queries).
	AllDB *ScopedDB
}

// NewDBSet creates a DBSet with all 3 scoping levels initialized.
func NewDBSet(raw *bun.DB) *DBSet {
	return &DBSet{
		BranchDB: &ScopedDB{raw: raw, conn: raw, scope: ScopeBranch},
		TenantDB: &ScopedDB{raw: raw, conn: raw, scope: ScopeTenant},
		AllDB:    &ScopedDB{raw: raw, conn: raw, scope: ScopeAll},
	}
}

func modelTable(raw *bun.DB, model any) *schema.Table {
	if model == nil {
		return nil
	}
	t := reflect.TypeOf(model)
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	return raw.Table(t)
}

type scopeCondition struct {
	column string
	value  string
}

func (s *ScopedDB) conditions(ctx context.Context, model any) ([]scopeCondition, error) {
	if s.scope == ScopeAll {
		return nil, nil
	}
	table := modelTable(s.raw, model)
	if table == nil {
		return nil, nil
	}
	tc := sharedctx.FromContext(ctx)
	conditions := make([]scopeCondition, 0, 2)
	if table.FieldMap["tenant_id"] != nil && tc.TenantID != "" {
		conditions = append(conditions, scopeCondition{table.Alias + ".tenant_id", tc.TenantID})
	}
	if s.scope == ScopeBranch && table.FieldMap["branch_id"] != nil {
		if tc.BranchID == "" {
			return nil, ErrMissingBranchContext
		}
		conditions = append(conditions, scopeCondition{table.Alias + ".branch_id", tc.BranchID})
	}
	return conditions, nil
}

// NewSelect returns a query scoped to columns present on the model.
func (s *ScopedDB) NewSelect(ctx context.Context, model any) *bun.SelectQuery {
	q := s.conn.NewSelect().Model(model)
	conditions, err := s.conditions(ctx, model)
	if err != nil {
		return q.Err(err)
	}
	for _, condition := range conditions {
		q.Where("? = ?", bun.Ident(condition.column), condition.value)
	}
	return q
}

// NewUpdate returns an update scoped to columns present on the model.
func (s *ScopedDB) NewUpdate(ctx context.Context, model any) *bun.UpdateQuery {
	q := s.conn.NewUpdate().Model(model)
	conditions, err := s.conditions(ctx, model)
	if err != nil {
		return q.Err(err)
	}
	for _, condition := range conditions {
		q.Where("? = ?", bun.Ident(condition.column), condition.value)
	}
	return q
}

// NewDelete returns a delete scoped to columns present on the model.
func (s *ScopedDB) NewDelete(ctx context.Context, model any) *bun.DeleteQuery {
	q := s.conn.NewDelete().Model(model)
	conditions, err := s.conditions(ctx, model)
	if err != nil {
		return q.Err(err)
	}
	for _, condition := range conditions {
		q.Where("? = ?", bun.Ident(condition.column), condition.value)
	}
	return q
}

type scopeAssignment struct {
	field reflect.Value
	value string
}

func checkInsertField(record reflect.Value, field *schema.Field, value string) (*scopeAssignment, error) {
	v := field.Value(record)
	current := v
	if current.Kind() == reflect.Ptr {
		if current.Type().Elem().Kind() != reflect.String {
			return nil, fmt.Errorf("unsupported %s field type %s", field.Name, current.Type())
		}
		if current.IsNil() {
			if !current.CanSet() {
				return nil, fmt.Errorf("cannot set %s on insert model", field.Name)
			}
			return &scopeAssignment{v, value}, nil
		}
		current = current.Elem()
	}
	if current.Kind() != reflect.String {
		return nil, fmt.Errorf("unsupported %s field type %s", field.Name, current.Type())
	}
	if current.String() != "" && current.String() != value {
		return nil, fmt.Errorf("%w: %s", ErrScopeMismatch, field.Name)
	}
	if current.String() == "" {
		if !current.CanSet() {
			return nil, fmt.Errorf("cannot set %s on insert model", field.Name)
		}
		return &scopeAssignment{v, value}, nil
	}
	return nil, nil
}

func scopeInsert(model any, table *schema.Table, tc sharedctx.TenantCtx, scope Scope) error {
	if table == nil || scope == ScopeAll {
		return nil
	}

	fields := make([]struct {
		field *schema.Field
		value string
	}, 0, 2)
	if scope == ScopeBranch && table.FieldMap["branch_id"] != nil {
		if tc.BranchID == "" {
			return ErrMissingBranchContext
		}
		fields = append(fields, struct {
			field *schema.Field
			value string
		}{table.FieldMap["branch_id"], tc.BranchID})
	}
	if field := table.FieldMap["tenant_id"]; field != nil && tc.TenantID != "" {
		fields = append(fields, struct {
			field *schema.Field
			value string
		}{field, tc.TenantID})
	}

	v := reflect.ValueOf(model)
	for v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return fmt.Errorf("cannot scope a nil insert model")
		}
		v = v.Elem()
	}
	records := []reflect.Value{v}
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		records = make([]reflect.Value, v.Len())
		for i := range records {
			records[i] = v.Index(i)
		}
	}
	var assignments []scopeAssignment
	for _, record := range records {
		for record.Kind() == reflect.Ptr {
			if record.IsNil() {
				return fmt.Errorf("cannot scope a nil insert model")
			}
			record = record.Elem()
		}
		if record.Kind() != reflect.Struct {
			return fmt.Errorf("cannot scope insert model of type %s", record.Type())
		}
		for _, field := range fields {
			assignment, err := checkInsertField(record, field.field, field.value)
			if err != nil {
				return err
			}
			if assignment != nil {
				assignments = append(assignments, *assignment)
			}
		}
	}
	for _, assignment := range assignments {
		field := assignment.field
		if field.Kind() == reflect.Ptr {
			if field.IsNil() {
				field.Set(reflect.New(field.Type().Elem()))
			}
			field = field.Elem()
		}
		field.SetString(assignment.value)
	}
	return nil
}

// NewInsert fills and validates scope columns for branch-owned models.
func (s *ScopedDB) NewInsert(ctx context.Context, model any) *bun.InsertQuery {
	if err := scopeInsert(model, modelTable(s.raw, model), sharedctx.FromContext(ctx), s.scope); err != nil {
		return s.conn.NewInsert().Err(err)
	}
	value := reflect.ValueOf(model)
	if value.IsValid() && (value.Kind() == reflect.Slice || value.Kind() == reflect.Array) {
		modelPtr := reflect.New(value.Type())
		modelPtr.Elem().Set(value)
		model = modelPtr.Interface()
	}
	return s.conn.NewInsert().Model(model)
}

func (s *ScopedDB) branch() *ScopedDB {
	return &ScopedDB{raw: s.raw, conn: s.conn, scope: ScopeBranch}
}

func (s *ScopedDB) NewBranchSelect(ctx context.Context, model any) *bun.SelectQuery {
	return s.branch().NewSelect(ctx, model)
}

func (s *ScopedDB) NewBranchInsert(ctx context.Context, model any) *bun.InsertQuery {
	return s.branch().NewInsert(ctx, model)
}

func (s *ScopedDB) NewBranchUpdate(ctx context.Context, model any) *bun.UpdateQuery {
	return s.branch().NewUpdate(ctx, model)
}

func (s *ScopedDB) NewBranchDelete(ctx context.Context, model any) *bun.DeleteQuery {
	return s.branch().NewDelete(ctx, model)
}

// WithTx retains the same scope while executing queries in tx.
func (s *ScopedDB) WithTx(tx bun.Tx) *ScopedDB {
	return &ScopedDB{raw: s.raw, conn: tx, scope: s.scope}
}

// Raw returns the underlying *bun.DB for operations that require it directly
// (e.g. transactions). Use sparingly — prefer the scoped methods above.
func (s *ScopedDB) Raw() *bun.DB {
	return s.raw
}
