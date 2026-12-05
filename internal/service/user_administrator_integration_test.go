package service

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
)

func TestUserUpdatesPreserveButCannotGrantAdministrator(t *testing.T) {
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
	admin, other, role := uuid.New(), uuid.New(), uuid.UUID{}
	if err := pool.QueryRow(ctx, `SELECT role_id FROM roles WHERE name='Administrator' AND deleted_at IS NULL LIMIT 1`).Scan(&role); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{admin, other} {
		if _, err := pool.Exec(ctx, `INSERT INTO users (user_id,user_name,email,password) VALUES ($1,$2,$3,'x')`, id, id.String(), id.String()+"@example.test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id,role_id) VALUES ($1,$2)`, admin, role); err != nil {
		t.Fatal(err)
	}
	svc := NewUserService(repository.New(pool), pool)
	if _, errs := svc.UpdateUser(ctx, UpdateUserInput{ID: admin.String()}); len(errs) != 0 {
		t.Fatalf("update administrator user: %v", errs)
	}
	if _, errs := svc.UpdateUser(ctx, UpdateUserInput{ID: admin.String(), RoleIDs: []string{role.String()}}); len(errs) != 0 {
		t.Fatalf("preserve administrator role: %v", errs)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_roles WHERE user_id=$1 AND role_id=$2 AND deleted_at IS NULL`, admin, role).Scan(&count); err != nil || count != 1 {
		t.Fatalf("administrator assignment count %d: %v", count, err)
	}
	if _, errs := svc.UpdateUser(ctx, UpdateUserInput{ID: other.String(), RoleIDs: []string{role.String()}}); len(errs) == 0 {
		t.Fatal("granted administrator through application")
	}
}
