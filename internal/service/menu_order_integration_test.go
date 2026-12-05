package service

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMenuDescriptionAndAtomicSiblingOrder(t *testing.T) {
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
	svc := NewMenuService(repository.New(pool), pool)
	description := "Parent description"
	parent, err := svc.SaveMenuItem(ctx, MenuItemInput{Name: "order test", Description: &description, Active: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.DeleteMenuItem(ctx, parent.MenuItemID.String(), "test-cleanup")
	a, err := svc.SaveMenuItem(ctx, MenuItemInput{ParentID: parent.MenuItemID.String(), Name: "A", Active: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.SaveMenuItem(ctx, MenuItemInput{ParentID: parent.MenuItemID.String(), Name: "B", Order: 1, Active: false}, false)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: parent.MenuItemID.String(), Name: "renamed", Active: true}, true)
	if err != nil || updated.Description != description {
		t.Fatalf("legacy update lost description: %v, %v", updated, err)
	}
	if err := svc.ReorderMenuItems(ctx, parent.MenuItemID.String(), []string{b.MenuItemID.String(), a.MenuItemID.String()}, "reorder-test"); err != nil {
		t.Fatal(err)
	}
	checkOrder := func() {
		t.Helper()
		rows, err := svc.ListMenuItems(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range rows {
			switch item.MenuItemID {
			case b.MenuItemID:
				if item.MenuOrder != 0 || item.Active {
					t.Fatal("reorder did not preserve inactive state/order")
				}
			case a.MenuItemID:
				if item.MenuOrder != 1 {
					t.Fatal("incorrect sibling order")
				}
			}
		}
	}
	checkOrder()
	for _, ids := range [][]string{
		{a.MenuItemID.String(), a.MenuItemID.String()},
		{a.MenuItemID.String()},
		{a.MenuItemID.String(), parent.MenuItemID.String()},
	} {
		err := svc.ReorderMenuItems(ctx, parent.MenuItemID.String(), ids, "reorder-test")
		if status.Code(err) != codes.InvalidArgument && status.Code(err) != codes.Aborted {
			t.Fatalf("accepted invalid sibling set %v: %v", ids, err)
		}
		checkOrder()
	}
	var actor string
	if err := pool.QueryRow(ctx, `SELECT updated_user_id FROM menu_items WHERE menu_item_id=$1`, a.MenuItemID).Scan(&actor); err != nil || actor != "reorder-test" {
		t.Fatalf("reorder audit not saved: %q, %v", actor, err)
	}
	empty := ""
	cleared, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: parent.MenuItemID.String(), Name: "renamed", Description: &empty, Active: true}, true)
	if err != nil || cleared.Description != "" {
		t.Fatalf("explicit description clearing failed: %v", err)
	}
	limit := strings.Repeat("界", 500)
	limited, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: parent.MenuItemID.String(), Name: "renamed", Description: &limit, Active: true}, true)
	if err != nil || limited.Description != limit {
		t.Fatalf("valid 500-character description rejected: %v", err)
	}
	for _, invalid := range []string{limit + "界", string([]byte{0xff})} {
		_, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: parent.MenuItemID.String(), Name: "renamed", Description: &invalid, Active: true}, true)
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid description accepted: %v", err)
		}
		stored, err := repository.New(pool).GetMenuItem(ctx, parent.MenuItemID)
		if err != nil || stored.Description != limit {
			t.Fatalf("invalid update changed description: %v", err)
		}
	}
	name := strings.Repeat("界", 100)
	if _, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: parent.MenuItemID.String(), Name: name, Active: true}, true); err != nil {
		t.Fatalf("valid 100-character name rejected: %v", err)
	}
	if _, err := svc.SaveMenuItem(ctx, MenuItemInput{ID: parent.MenuItemID.String(), Name: name + "界", Active: true}, true); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("overlong name accepted: %v", err)
	}
	rootRows, err := svc.ListMenuItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var roots []string
	for _, row := range rootRows {
		if !row.ParentID.Valid {
			roots = append(roots, row.MenuItemID.String())
			defer func() {
				if _, err := pool.Exec(ctx, `UPDATE menu_items SET menu_order=$2 WHERE menu_item_id=$1`, row.MenuItemID, row.MenuOrder); err != nil {
					t.Errorf("restore root order: %v", err)
				}
			}()
		}
	}
	for left, right := 0, len(roots)-1; left < right; left, right = left+1, right-1 {
		roots[left], roots[right] = roots[right], roots[left]
	}
	if err := svc.ReorderMenuItems(ctx, "", roots, "root-order-test"); err != nil {
		t.Fatal(err)
	}
	for index, id := range roots {
		var order int32
		if err := pool.QueryRow(ctx, `SELECT menu_order FROM menu_items WHERE menu_item_id=$1`, id).Scan(&order); err != nil || order != int32(index) {
			t.Fatalf("incorrect root order for %s: %d, %v", id, order, err)
		}
	}
}
