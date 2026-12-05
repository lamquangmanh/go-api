package repository

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdministratorMustBeActive(t *testing.T) {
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

	user, module, role, resource, action := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (user_id,user_name,email,password) VALUES ($1,'admin',$2,'x')`, []any{user, user.String() + "@example.test"}},
		{`INSERT INTO modules (module_id,name) VALUES ($1,'test module')`, []any{module}},
		{`INSERT INTO roles (role_id,module_id,name) VALUES ($1,$2,'Administrator')`, []any{role, module}},
		{`INSERT INTO user_roles (user_id,role_id) VALUES ($1,$2)`, []any{user, role}},
		{`INSERT INTO resources (resource_id,module_id,name) VALUES ($1,$2,'test resource')`, []any{resource, module}},
		{`INSERT INTO actions (action_id,resource_id,name,request_type,url,method) VALUES ($1,$2,'test','VIEW','/test','GET')`, []any{action, resource}},
	} {
		if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	q := New(tx)
	assertAdmin := func(want bool) {
		t.Helper()
		isAdmin, err := q.IsAdministratorByUser(ctx, user)
		if err != nil || isAdmin != want {
			t.Fatalf("administrator = %v, want %v: %v", isAdmin, want, err)
		}
		actions, err := q.ListEffectiveActionsByUser(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, got := range actions {
			found = found || got.ActionID == action
		}
		if found != want {
			t.Fatalf("administrator action present = %v, want %v", found, want)
		}
	}
	assertAdmin(true)
	if _, err := tx.Exec(ctx, `UPDATE users SET status = 'DEACTIVATED' WHERE user_id = $1`, user); err != nil {
		t.Fatal(err)
	}
	assertAdmin(false)
	if _, err := tx.Exec(ctx, `UPDATE users SET status = 'ACTIVE', deleted_at = NOW() WHERE user_id = $1`, user); err != nil {
		t.Fatal(err)
	}
	assertAdmin(false)
}
