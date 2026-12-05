package grpc

import (
	"context"
	"testing"

	"github.com/google/uuid"
	gamev1 "github.com/lamquangmanh/protobuf/gen/go/proto/game/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPublicationRejectsInvalidTarget(t *testing.T) {
	handler := NewGameHandler(nil, "")
	for _, target := range []gamev1.GameStatus{
		gamev1.GameStatus_GAME_STATUS_UNSPECIFIED,
		gamev1.GameStatus(99),
	} {
		_, err := handler.SetGamePublication(context.Background(), &gamev1.SetGamePublicationRequest{
			GameId: uuid.NewString(), ExpectedRevision: 1, TargetStatus: target, ActorId: uuid.NewString(),
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("target %v: expected InvalidArgument, got %v", target, err)
		}
	}
}

func TestGameListsRejectExplicitInvalidPagination(t *testing.T) {
	handler := NewGameHandler(nil, "")
	for _, values := range [][2]int32{{0, 10}, {-1, 10}, {1, 0}, {1, -1}, {1, 101}} {
		page, limit := values[0], values[1]
		pagination := &gamev1.GamePageRequest{Page: &page, Limit: &limit}
		_, err := handler.ListPublicGames(context.Background(), &gamev1.ListPublicGamesRequest{Pagination: pagination})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("public page/limit %v: got %v", values, err)
		}
		_, err = handler.ListAdminGames(context.Background(), &gamev1.ListAdminGamesRequest{Pagination: pagination})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("admin page/limit %v: got %v", values, err)
		}
	}
}
