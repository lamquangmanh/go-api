package service

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	basev1 "github.com/lamquangmanh/protobuf/gen/go/proto/base/v1"
	"go-api/internal/repository"
)

func TestRolePermissionsAreSavedAndReplacedAtomically(t *testing.T) {
	dsn := os.Getenv("PERMISSION_MENU_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PERMISSION_MENU_TEST_DATABASE_URL to an isolated migrated test database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	module, resource, otherResource, action := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO modules (module_id,name) VALUES ($1,'role permissions test')`, []any{module}},
		{`INSERT INTO resources (resource_id,module_id,name) VALUES ($1,$2,'test')`, []any{resource, module}},
		{`INSERT INTO resources (resource_id,module_id,name) VALUES ($1,$2,'other')`, []any{otherResource, module}},
		{`INSERT INTO actions (action_id,resource_id,name,request_type,url,method) VALUES ($1,$2,'test','VIEW','/test','GET')`, []any{action, resource}},
	} {
		if _, err := pool.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewRoleService(repository.New(pool), pool)
	input := CreateRoleInput{
		Name: "test-" + uuid.NewString(), ModuleID: module.String(),
		Permissions: []RolePermissionInput{{ResourceID: resource.String(), ActionID: action.String()}},
	}
	role, errs := svc.CreateRole(ctx, input)
	if len(errs) > 0 {
		t.Fatalf("create role: %v", errs)
	}
	var permissionID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT permission_id FROM permissions WHERE role_id=$1 AND deleted_at IS NULL`, role.RoleID).Scan(&permissionID); err != nil {
		t.Fatal(err)
	}
	filter := &basev1.Filter{Field: "roleId", Operator: basev1.FilterOperator_FILTER_OPERATOR_IN, StringValues: []string{role.RoleID.String()}}
	rows, total, err := NewPermissionService(repository.New(pool)).List(ctx, 10, 0, []*basev1.Filter{filter}, nil)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].PermissionID != permissionID {
		t.Fatalf("role-filtered permissions = %v, total %d: %v", rows, total, err)
	}
	if _, err := NewPermissionService(repository.New(pool)).Create(ctx, role.RoleID, otherResource, action, ""); err == nil {
		t.Fatal("direct permission creation accepted action from another resource")
	}
	update := UpdateRoleInput{ID: role.RoleID.String(), Name: input.Name, ModuleID: input.ModuleID, Permissions: input.Permissions}
	if _, errs := svc.UpdateRole(ctx, update); len(errs) > 0 {
		t.Fatalf("update role: %v", errs)
	}
	var sameID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT permission_id FROM permissions WHERE role_id=$1 AND deleted_at IS NULL`, role.RoleID).Scan(&sameID); err != nil || sameID != permissionID {
		t.Fatalf("unchanged permission not preserved: %v", err)
	}
	update.Name = "changed"
	update.Permissions = []RolePermissionInput{{ResourceID: uuid.NewString(), ActionID: action.String()}}
	if _, errs := svc.UpdateRole(ctx, update); len(errs) == 0 {
		t.Fatal("accepted action belonging to another resource")
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM roles WHERE role_id=$1`, role.RoleID).Scan(&name); err != nil || name != input.Name {
		t.Fatalf("invalid update was not rolled back: %q, %v", name, err)
	}
	update.Name = input.Name
	update.Permissions = nil
	if _, errs := svc.UpdateRole(ctx, update); len(errs) > 0 {
		t.Fatalf("remove permission: %v", errs)
	}
	var deleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM permissions WHERE permission_id=$1`, permissionID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("permission not soft deleted: %v", err)
	}
	if _, errs := svc.CreateRole(ctx, CreateRoleInput{Name: "administrator", ModuleID: module.String()}); len(errs) == 0 {
		t.Fatal("created reserved administrator role through application")
	}
	update.Name = "aDmInIsTrAtOr"
	if _, errs := svc.UpdateRole(ctx, update); len(errs) == 0 {
		t.Fatal("renamed an existing role to administrator")
	}
	var adminID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT role_id FROM roles WHERE name='Administrator' AND deleted_at IS NULL LIMIT 1`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if errs := svc.DeleteRole(ctx, adminID.String(), ""); len(errs) == 0 {
		t.Fatal("deleted the administrator role through application")
	}
}
