package service

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
)

func TestUpdateResourcePreservesActionPermission(t *testing.T) {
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

	moduleID, resourceID, roleID := uuid.New(), uuid.New(), uuid.New()
	keepID, removeID := uuid.New(), uuid.New()
	for _, step := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO modules (module_id, name) VALUES ($1, 'test module')`, []any{moduleID}},
		{`INSERT INTO resources (resource_id, module_id, name) VALUES ($1, $2, 'before')`, []any{resourceID, moduleID}},
		{`INSERT INTO roles (role_id, module_id, name) VALUES ($1, $2, 'test role')`, []any{roleID, moduleID}},
		{`INSERT INTO actions (action_id, resource_id, name, request_type, url, method) VALUES ($1, $3, 'keep', 'VIEW', '/old', 'GET'), ($2, $3, 'remove', 'VIEW', '/remove', 'GET')`, []any{keepID, removeID, resourceID}},
		{`INSERT INTO permissions (role_id, resource_id, action_id) VALUES ($1, $2, $3)`, []any{roleID, resourceID, keepID}},
	} {
		if _, err := pool.Exec(ctx, step.query, step.args...); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewResourceService(repository.New(pool), pool)
	input := UpdateResourceInput{
		ID: resourceID.String(), ModuleID: moduleID.String(), Name: "after",
		Actions: []ResourceActionInput{
			{ID: keepID.String(), Name: "renamed", RequestType: repository.RequestTypeVIEW, URL: "/new", Method: "GET"},
			{Name: "new", RequestType: repository.RequestTypeGRAPHQL, URL: "/graphql", Method: "resource"},
		},
	}
	if _, errs := svc.UpdateResource(ctx, input); len(errs) != 0 {
		t.Fatalf("update failed: %v", errs)
	}

	var preserved bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM permissions p JOIN actions a ON a.action_id = p.action_id WHERE p.role_id = $1 AND a.action_id = $2 AND a.name = 'renamed' AND a.url = '/new' AND a.deleted_at IS NULL)`, roleID, keepID).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("permission or action was not preserved: %v", err)
	}
	var removed bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM actions WHERE action_id = $1`, removeID).Scan(&removed); err != nil || !removed {
		t.Fatalf("omitted action was not soft deleted: %v", err)
	}
	var created int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM actions WHERE resource_id = $1 AND name = 'new' AND method = 'resource' AND deleted_at IS NULL`, resourceID).Scan(&created); err != nil || created != 1 {
		t.Fatalf("new action was not created: count=%d error=%v", created, err)
	}

	input.Name = "must roll back"
	input.Actions = []ResourceActionInput{{ID: uuid.NewString(), Name: "foreign"}}
	if _, errs := svc.UpdateResource(ctx, input); len(errs) == 0 {
		t.Fatal("foreign action ID was accepted")
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM resources WHERE resource_id = $1`, resourceID).Scan(&name); err != nil || name != "after" {
		t.Fatalf("resource update did not roll back: name=%q error=%v", name, err)
	}
}
