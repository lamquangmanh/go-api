package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go-api/internal/repository"
)

type testMenuQueries struct {
	rows    []*repository.ListMenuItemsRow
	actions []*repository.ListEffectiveActionsByUserRow
	action  *repository.GetMenuResourceViewActionRow
	err     error
}

func (q *testMenuQueries) IsAdministratorByUser(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

func (q *testMenuQueries) ListEffectiveActionsByUser(context.Context, uuid.UUID) ([]*repository.ListEffectiveActionsByUserRow, error) {
	return q.actions, nil
}

func (q *testMenuQueries) ListMenuItems(context.Context) ([]*repository.ListMenuItemsRow, error) {
	return q.rows, nil
}

func (q *testMenuQueries) GetMenuResourceViewAction(context.Context, uuid.UUID) (*repository.GetMenuResourceViewActionRow, error) {
	return q.action, q.err
}

func TestMenuUsesPermissionForLinkedViewAction(t *testing.T) {
	root, child, resource, selected, other := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q := &testMenuQueries{
		rows: []*repository.ListMenuItemsRow{
			{MenuItemID: root, Name: "Root", Active: true},
			{MenuItemID: child, ParentID: pgtype.UUID{Bytes: root, Valid: true}, ResourceID: pgtype.UUID{Bytes: resource, Valid: true}, Name: "Child", Active: true},
		},
		actions: []*repository.ListEffectiveActionsByUserRow{
			{ActionID: other, ResourceID: resource, RequestType: repository.RequestTypeVIEW, Url: "/other"},
		},
		action: &repository.GetMenuResourceViewActionRow{ActionID: selected, Url: "/selected"},
	}
	svc := &MenuService{q: q}
	user := uuid.NewString()

	menus, err := svc.GetSuperMenus(context.Background(), user)
	if err != nil || len(menus) != 0 {
		t.Fatalf("different VIEW action must not grant menu: menus=%+v err=%v", menus, err)
	}
	q.actions[0].ActionID = selected
	menus, err = svc.GetSuperMenus(context.Background(), user)
	if err != nil || len(menus) != 1 || len(menus[0].Children) != 1 || menus[0].Children[0].URL != "/selected" {
		t.Fatalf("expected selected action's menu: menus=%+v err=%v", menus, err)
	}
}

func TestMenuDistinguishesMissingViewFromDatabaseFailure(t *testing.T) {
	root, child, resource := uuid.New(), uuid.New(), uuid.New()
	q := &testMenuQueries{
		rows: []*repository.ListMenuItemsRow{
			{MenuItemID: root, Active: true},
			{MenuItemID: child, ParentID: pgtype.UUID{Bytes: root, Valid: true}, ResourceID: pgtype.UUID{Bytes: resource, Valid: true}, Active: true},
		},
		err: pgx.ErrNoRows,
	}

	svc := &MenuService{q: q}
	user := uuid.NewString()
	menus, err := svc.GetSuperMenus(context.Background(), user)
	if err != nil || len(menus) != 0 {
		t.Fatalf("missing view should hide menu: menus=%+v err=%v", menus, err)
	}
	dbErr := errors.New("database unavailable")
	q.err = dbErr
	_, err = svc.GetSuperMenus(context.Background(), user)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}
}
