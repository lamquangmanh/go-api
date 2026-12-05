package repository

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEffectiveActionsReflectRolesAndSoftDeletes(t *testing.T) {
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

	user, module, resource := uuid.New(), uuid.New(), uuid.New()
	role1, role2 := uuid.New(), uuid.New()
	action1, action2, invalidAction := uuid.New(), uuid.New(), uuid.New()
	otherResource := uuid.New()
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (user_id,user_name,email,password) VALUES ($1,'user',$2,'x')`, []any{user, user.String() + "@example.test"}},
		{`INSERT INTO modules (module_id,name) VALUES ($1,'module')`, []any{module}},
		{`INSERT INTO resources (resource_id,module_id,name) VALUES ($1,$3,'resource'),($2,$3,'other')`, []any{resource, otherResource, module}},
		{`INSERT INTO roles (role_id,module_id,name) VALUES ($1,$3,'role1'),($2,$3,'role2')`, []any{role1, role2, module}},
		{`INSERT INTO user_roles (user_id,role_id) VALUES ($1,$2),($1,$3)`, []any{user, role1, role2}},
		{`INSERT INTO actions (action_id,resource_id,name,request_type,url,method) VALUES ($1,$4,'first','VIEW','/first','GET'),($2,$4,'second','GRAPHQL','/graphql','second'),($3,$5,'invalid','GRAPHQL','/graphql','invalid')`, []any{action1, action2, invalidAction, resource, otherResource}},
		{`INSERT INTO permissions (role_id,resource_id,action_id) VALUES ($1,$3,$4),($2,$3,$4),($2,$3,$5),($1,$3,$6)`, []any{role1, role2, resource, action1, action2, invalidAction}},
	} {
		if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	q := New(tx)
	assertActions := func(want ...uuid.UUID) {
		t.Helper()
		actions, err := q.ListEffectiveActionsByUser(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[uuid.UUID]bool)
		for _, action := range actions {
			got[action.ActionID] = true
		}
		if len(actions) != len(want) || len(got) != len(want) {
			t.Fatalf("expected %v, got %+v", want, actions)
		}
		for _, id := range want {
			if !got[id] {
				t.Fatalf("expected action %s in %+v", id, actions)
			}
		}
	}

	assertActions(action1, action2)
	if _, err := tx.Exec(ctx, `UPDATE user_roles SET deleted_at = NOW() WHERE user_id = $1 AND role_id = $2`, user, role2); err != nil {
		t.Fatal(err)
	}
	assertActions(action1)
	if _, err := tx.Exec(ctx, `UPDATE actions SET deleted_at = NOW() WHERE action_id = $1`, action1); err != nil {
		t.Fatal(err)
	}
	assertActions()
	if _, err := tx.Exec(ctx, `UPDATE actions SET deleted_at = NULL WHERE action_id = $1`, action1); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE resources SET deleted_at = NOW() WHERE resource_id = $1`, resource); err != nil {
		t.Fatal(err)
	}
	assertActions()
	if _, err := tx.Exec(ctx, `UPDATE resources SET deleted_at = NULL WHERE resource_id = $1`, resource); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		remove, restore string
		id              uuid.UUID
	}{
		{`UPDATE permissions SET deleted_at = NOW() WHERE role_id = $1`, `UPDATE permissions SET deleted_at = NULL WHERE role_id = $1`, role1},
		{`UPDATE roles SET deleted_at = NOW() WHERE role_id = $1`, `UPDATE roles SET deleted_at = NULL WHERE role_id = $1`, role1},
		{`UPDATE modules SET deleted_at = NOW() WHERE module_id = $1`, `UPDATE modules SET deleted_at = NULL WHERE module_id = $1`, module},
	} {
		if _, err := tx.Exec(ctx, step.remove, step.id); err != nil {
			t.Fatal(err)
		}
		assertActions()
		if _, err := tx.Exec(ctx, step.restore, step.id); err != nil {
			t.Fatal(err)
		}
		assertActions(action1)
	}
	product := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO products (product_id, name) VALUES ($1,'product')`, product); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE modules SET product_id = $1 WHERE module_id = $2`, product, module); err != nil {
		t.Fatal(err)
	}
	assertActions(action1)
	if _, err := tx.Exec(ctx, `UPDATE products SET deleted_at = NOW() WHERE product_id = $1`, product); err != nil {
		t.Fatal(err)
	}
	assertActions()
	if _, err := tx.Exec(ctx, `UPDATE products SET deleted_at = NULL WHERE product_id = $1`, product); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET status = 'DEACTIVATED' WHERE user_id = $1`, user); err != nil {
		t.Fatal(err)
	}
	assertActions()
	if _, err := tx.Exec(ctx, `UPDATE users SET status = 'ACTIVE', deleted_at = NOW() WHERE user_id = $1`, user); err != nil {
		t.Fatal(err)
	}
	assertActions()
}
