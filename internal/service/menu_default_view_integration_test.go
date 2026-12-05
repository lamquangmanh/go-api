package service

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
)

func TestMenuDefaultViewAndInvalidation(t *testing.T) {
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
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	user, module, role, resource := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	first, second, root, child := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (user_id,user_name,email,password) VALUES ($1,'menu-test',$2,'x')`, []any{user, user.String() + "@example.test"}},
		{`INSERT INTO modules (module_id,name) VALUES ($1,'test')`, []any{module}},
		{`INSERT INTO roles (role_id,module_id,name) VALUES ($1,$2,'test')`, []any{role, module}},
		{`INSERT INTO user_roles (user_id,role_id) VALUES ($1,$2)`, []any{user, role}},
		{`INSERT INTO resources (resource_id,module_id,name) VALUES ($1,$2,'test')`, []any{resource, module}},
		{`INSERT INTO actions (action_id,resource_id,name,request_type,url,method) VALUES ($1,$3,'one','VIEW','/one','GET'),($2,$3,'two','VIEW','/two','GET')`, []any{first, second, resource}},
		{`INSERT INTO permissions (role_id,resource_id,action_id) VALUES ($1,$2,$3)`, []any{role, resource, first}},
		{`INSERT INTO menu_items (menu_item_id,name) VALUES ($1,'root')`, []any{root}},
		{`INSERT INTO menu_items (menu_item_id,parent_id,resource_id,name) VALUES ($1,$2,$3,'child')`, []any{child, root, resource}},
	} {
		if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	q := repository.New(tx)
	setDefault := func(id uuid.UUID) {
		t.Helper()
		if err := q.SetResourceDefaultView(ctx, repository.SetResourceDefaultViewParams{ResourceID: resource, ActionID: pgtype.UUID{Bytes: id, Valid: true}}); err != nil {
			t.Fatal(err)
		}
	}
	setDefault(first)
	svc := NewMenuService(q, pool)
	menus, err := svc.GetSuperMenus(ctx, user.String())
	if err != nil || len(menus) != 1 || menus[0].Children[0].URL != "/one" {
		t.Fatalf("expected first default view, got %+v: %v", menus, err)
	}
	setDefault(second)
	var active bool
	if err := tx.QueryRow(ctx, `SELECT active FROM menu_items WHERE menu_item_id=$1`, child).Scan(&active); err != nil || active {
		t.Fatalf("changing default view must deactivate menu: %v", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE menu_items SET active=true WHERE menu_item_id=$1`, child); err != nil {
		t.Fatal(err)
	}
	menus, err = svc.GetSuperMenus(ctx, user.String())
	if err != nil || len(menus) != 0 {
		t.Fatalf("different action permission must not expose default view: %+v, %v", menus, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE actions SET url='/changed' WHERE action_id=$1`, second); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT active FROM menu_items WHERE menu_item_id=$1`, child).Scan(&active); err != nil || active {
		t.Fatalf("changing default URL must deactivate menu: %v", err)
	}
}
