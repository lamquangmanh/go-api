package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"go-api/internal/repository"
)

func TestMenuRetainsOnlyVisibleBranchesAtEveryLevel(t *testing.T) {
	root, folder, leaf, empty, resource, action := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q := &testMenuQueries{
		rows: []*repository.ListMenuItemsRow{
			{MenuItemID: root, Name: "Root", Active: true},
			{MenuItemID: folder, ParentID: pgtype.UUID{Bytes: root, Valid: true}, Name: "Folder", Active: true},
			{MenuItemID: empty, ParentID: pgtype.UUID{Bytes: root, Valid: true}, Name: "Empty", Active: true},
			{MenuItemID: leaf, ParentID: pgtype.UUID{Bytes: folder, Valid: true}, ResourceID: pgtype.UUID{Bytes: resource, Valid: true}, Name: "Leaf", Active: true},
		},
		actions: []*repository.ListEffectiveActionsByUserRow{{ActionID: action, RequestType: repository.RequestTypeVIEW, Url: "/leaf"}},
		action:  &repository.GetMenuResourceViewActionRow{ActionID: action, Url: "/leaf"},
	}
	menus, err := (&MenuService{q: q}).GetSuperMenus(context.Background(), uuid.NewString())
	if err != nil || len(menus) != 1 || len(menus[0].Children) != 1 || len(menus[0].Children[0].Children) != 1 || menus[0].Children[0].Children[0].URL != "/leaf" {
		t.Fatalf("unexpected menu tree: %+v, %v", menus, err)
	}
}
