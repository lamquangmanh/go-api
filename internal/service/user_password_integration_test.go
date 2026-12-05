package service

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/config"
	"go-api/internal/repository"
)

func TestCreatedUserAndChangedPasswordCanLogin(t *testing.T) {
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
	q := repository.New(pool)
	users := NewUserService(q, pool)
	email := uuid.NewString() + "@example.test"
	user, errs := users.CreateUser(ctx, CreateUserInput{Username: uuid.NewString(), Email: email, Password: "initial-test-password"})
	if len(errs) != 0 {
		t.Fatalf("create user: %v", errs)
	}
	auth := NewAuthService(q, &config.Config{JWT: config.JWTConfig{Secret: "test-secret"}})
	if _, errs := auth.Login(ctx, LoginInput{Email: email, Password: "initial-test-password"}); len(errs) != 0 {
		t.Fatalf("login after create: %v", errs)
	}
	if errs := users.ChangePassword(ctx, user.UserID.String(), "changed-test-password"); len(errs) != 0 {
		t.Fatalf("change password: %v", errs)
	}
	if _, errs := auth.Login(ctx, LoginInput{Email: email, Password: "initial-test-password"}); len(errs) == 0 {
		t.Fatal("old password still accepted")
	}
	if _, errs := auth.Login(ctx, LoginInput{Email: email, Password: "changed-test-password"}); len(errs) != 0 {
		t.Fatalf("login after password change: %v", errs)
	}
}
