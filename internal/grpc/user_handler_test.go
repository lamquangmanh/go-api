package grpc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	userv1 "github.com/lamquangmanh/protobuf/gen/go/proto/user/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go-api/internal/repository"
	"go-api/internal/service"
)

type userRolesErrorDB struct{}

func (userRolesErrorDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (userRolesErrorDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return nil, errors.New("roles query failed")
}

func (userRolesErrorDB) QueryRow(context.Context, string, ...interface{}) pgx.Row {
	return userRow{}
}

type userRow struct{}

func (userRow) Scan(dest ...interface{}) error {
	*dest[0].(*uuid.UUID) = uuid.MustParse("b9939e3b-8ee8-4805-a739-66fe35ae3e08")
	return nil
}

func TestGetUserReturnsErrorWhenRolesQueryFails(t *testing.T) {
	handler := NewUserHandler(service.NewUserService(repository.New(userRolesErrorDB{}), nil))
	response, err := handler.GetUser(context.Background(), &userv1.GetUserRequest{
		UserId: "b9939e3b-8ee8-4805-a739-66fe35ae3e08",
	})
	if response != nil {
		t.Fatalf("expected no user response, got %+v", response)
	}
	if status.Code(err) != codes.Internal || !strings.Contains(status.Convert(err).Message(), "roles query failed") {
		t.Fatalf("expected internal error containing roles query failure, got %v", err)
	}
}
