package service

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
)

func TestMenuManagementValidatesHierarchyAndDefaultView(t *testing.T) {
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
	module, resource, action := uuid.New(), uuid.New(), uuid.New()
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO modules (module_id,name) VALUES ($1,'menu management test')`, []any{module}},
		{`INSERT INTO resources (resource_id,module_id,name) VALUES ($1,$2,'test')`, []any{resource, module}},
		{`INSERT INTO actions (action_id,resource_id,name,request_type,url,method) VALUES ($1,$2,'test','VIEW','/test','GET')`, []any{action, resource}},
	} {
		if _, err := pool.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewMenuService(repository.New(pool), pool)
	root, err := svc.SaveMenuItem(ctx, MenuItemInput{Name: "root", Active: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	childInput := MenuItemInput{ParentID: root.MenuItemID.String(), Name: "child", ResourceID: resource.String(), Active: true}
	if _, err := svc.SaveMenuItem(ctx, childInput, false); err == nil {
		t.Fatal("accepted menu without a default view")
	}
	if err := svc.SetDefaultView(ctx, resource.String(), action.String(), ""); err != nil {
		t.Fatal(err)
	}
	child, err := svc.SaveMenuItem(ctx, childInput, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: root.MenuItemID.String(), ParentID: child.MenuItemID.String(), Name: "root", Active: true}, true); err == nil {
		t.Fatal("accepted a cyclic menu hierarchy")
	}
	if _, err := pool.Exec(ctx, `UPDATE actions SET url='' WHERE action_id=$1`, action); err != nil {
		t.Fatal(err)
	}
	childInput.ID = child.MenuItemID.String()
	if _, err := svc.SaveMenuItem(ctx, childInput, true); err == nil {
		t.Fatal("reactivated a menu without a valid default URL")
	}
	if err := svc.DeleteMenuItem(ctx, root.MenuItemID.String(), ""); err != nil {
		t.Fatal(err)
	}
	var deleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM menu_items WHERE menu_item_id=$1`, child.MenuItemID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("child menu not soft deleted: %v", err)
	}
}
