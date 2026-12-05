package grpc

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	gamev1 "github.com/lamquangmanh/protobuf/gen/go/proto/game/v1"
	"go-api/internal/repository"
	"go-api/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GameHandler struct {
	gamev1.UnimplementedGameServiceServer
	service *service.GameService
	origin  string
}

func NewGameHandler(svc *service.GameService, origin string) *GameHandler {
	return &GameHandler{service: svc, origin: origin}
}

func gameStatusError(err error) error {
	switch {
	case errors.Is(err, service.ErrGameInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, service.ErrGameNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, service.ErrGameConflict):
		return status.Error(codes.Aborted, err.Error())
	case errors.Is(err, service.ErrGameState):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, service.ErrGameBuildUnavailable):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func gameStatusToProto(value string) gamev1.GameStatus {
	if value == "PUBLISHED" {
		return gamev1.GameStatus_GAME_STATUS_PUBLISHED
	}
	return gamev1.GameStatus_GAME_STATUS_DRAFT
}

func adminGameToProto(game *repository.Game) *gamev1.AdminGame {
	buildKey, createdAt, createdUser, updatedAt, updatedUser := "", "", "", "", ""
	if game.BuildKey.Valid {
		buildKey = game.BuildKey.String
	}
	if game.CreatedAt.Valid {
		createdAt = game.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if game.CreatedUserID.Valid {
		createdUser = game.CreatedUserID.String
	}
	if game.UpdatedAt.Valid {
		updatedAt = game.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	if game.UpdatedUserID.Valid {
		updatedUser = game.UpdatedUserID.String
	}
	return &gamev1.AdminGame{
		GameId: game.GameID.String(), Name: game.Name, Slug: game.Slug, Summary: game.Summary,
		BuildKey: buildKey, DisplayOrder: game.DisplayOrder, Status: gameStatusToProto(game.Status),
		Revision: game.Revision, CreatedAt: createdAt, CreatedUserId: createdUser,
		UpdatedAt: updatedAt, UpdatedUserId: updatedUser,
	}
}

func (h *GameHandler) ListPublicGames(ctx context.Context, req *gamev1.ListPublicGamesRequest) (*gamev1.ListPublicGamesResponse, error) {
	page, limit := int32(1), int32(24)
	search := ""
	if p := req.GetPagination(); p != nil {
		if p.Page != nil {
			page = p.GetPage()
		}
		if p.Limit != nil {
			limit = p.GetLimit()
		}
		search = p.GetSearch()
	}
	rows, total, err := h.service.ListPublic(ctx, search, page, limit)
	if err != nil {
		return nil, gameStatusError(err)
	}
	items := make([]*gamev1.PublicGame, 0, len(rows))
	for _, row := range rows {
		buildKey := ""
		if row.BuildKey.Valid {
			buildKey = row.BuildKey.String
		}
		items = append(items, &gamev1.PublicGame{
			Name: row.Name, Slug: row.Slug, Summary: row.Summary,
			CoverUrl: h.origin + "/" + buildKey + "/cover.webp",
		})
	}
	return &gamev1.ListPublicGamesResponse{
		Games:      items,
		Pagination: &gamev1.GamePageResponse{Page: page, Limit: limit, TotalItems: total},
	}, nil
}

func (h *GameHandler) GetPublicGame(ctx context.Context, req *gamev1.GetPublicGameRequest) (*gamev1.GetPublicGameResponse, error) {
	row, err := h.service.GetPublic(ctx, req.GetSlug())
	if err != nil {
		return nil, gameStatusError(err)
	}
	buildKey := ""
	if row.BuildKey.Valid {
		buildKey = row.BuildKey.String
	}
	mobile := false
	if row.MobileSupported.Valid {
		mobile = row.MobileSupported.Bool
	}
	return &gamev1.GetPublicGameResponse{Game: &gamev1.PublicGameDetail{
		Game: &gamev1.PublicGame{Name: row.Name, Slug: row.Slug, Summary: row.Summary,
			CoverUrl: h.origin + "/" + buildKey + "/cover.webp"},
		FrameUrl:        h.origin + "/" + buildKey + "/index.html",
		MobileSupported: mobile,
	}}, nil
}

func (h *GameHandler) ListAdminGames(ctx context.Context, req *gamev1.ListAdminGamesRequest) (*gamev1.ListAdminGamesResponse, error) {
	page, limit := int32(1), int32(24)
	search, statusValue := "", ""
	if p := req.GetPagination(); p != nil {
		if p.Page != nil {
			page = p.GetPage()
		}
		if p.Limit != nil {
			limit = p.GetLimit()
		}
		search = p.GetSearch()
	}
	if req.GetStatus() == gamev1.GameStatus_GAME_STATUS_DRAFT {
		statusValue = "DRAFT"
	}
	if req.GetStatus() == gamev1.GameStatus_GAME_STATUS_PUBLISHED {
		statusValue = "PUBLISHED"
	}
	rows, total, err := h.service.ListAdmin(ctx, search, statusValue, page, limit)
	if err != nil {
		return nil, gameStatusError(err)
	}
	items := make([]*gamev1.AdminGame, 0, len(rows))
	for _, row := range rows {
		items = append(items, adminGameToProto(row))
	}
	return &gamev1.ListAdminGamesResponse{
		Games:      items,
		Pagination: &gamev1.GamePageResponse{Page: page, Limit: limit, TotalItems: total},
	}, nil
}

func (h *GameHandler) GetAdminGame(ctx context.Context, req *gamev1.GetAdminGameRequest) (*gamev1.GetAdminGameResponse, error) {
	id, err := uuid.Parse(req.GetGameId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid game id")
	}
	row, err := h.service.GetAdmin(ctx, id)
	if err != nil {
		return nil, gameStatusError(err)
	}
	return &gamev1.GetAdminGameResponse{Game: adminGameToProto(row)}, nil
}

func (h *GameHandler) CreateGame(ctx context.Context, req *gamev1.CreateGameRequest) (*gamev1.CreateGameResponse, error) {
	row, err := h.service.Create(ctx, service.GameCreateInput{
		Name: req.GetName(), Slug: req.GetSlug(), Summary: req.GetSummary(),
		BuildKey: req.GetBuildKey(), DisplayOrder: req.GetDisplayOrder(), ActorID: req.GetActorId(),
	})
	if err != nil {
		return nil, gameStatusError(err)
	}
	return &gamev1.CreateGameResponse{Game: adminGameToProto(row)}, nil
}

func (h *GameHandler) UpdateGame(ctx context.Context, req *gamev1.UpdateGameRequest) (*gamev1.UpdateGameResponse, error) {
	id, err := uuid.Parse(req.GetGameId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid game id")
	}
	row, err := h.service.Update(ctx, service.GameUpdateInput{
		ID: id, Revision: req.GetExpectedRevision(), Name: req.GetName(), Summary: req.GetSummary(),
		BuildKey: req.GetBuildKey(), DisplayOrder: req.GetDisplayOrder(), ActorID: req.GetActorId(),
	})
	if err != nil {
		return nil, gameStatusError(err)
	}
	return &gamev1.UpdateGameResponse{Game: adminGameToProto(row)}, nil
}

func (h *GameHandler) SetGamePublication(ctx context.Context, req *gamev1.SetGamePublicationRequest) (*gamev1.SetGamePublicationResponse, error) {
	if req.GetTargetStatus() != gamev1.GameStatus_GAME_STATUS_DRAFT &&
		req.GetTargetStatus() != gamev1.GameStatus_GAME_STATUS_PUBLISHED {
		return nil, status.Error(codes.InvalidArgument, "invalid target game status")
	}
	id, err := uuid.Parse(req.GetGameId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid game id")
	}
	row, err := h.service.SetPublication(ctx, id, req.GetExpectedRevision(),
		req.GetTargetStatus() == gamev1.GameStatus_GAME_STATUS_PUBLISHED, req.GetActorId())
	if err != nil {
		return nil, gameStatusError(err)
	}
	return &gamev1.SetGamePublicationResponse{Game: adminGameToProto(row)}, nil
}

func (h *GameHandler) DeleteGame(ctx context.Context, req *gamev1.DeleteGameRequest) (*gamev1.DeleteGameResponse, error) {
	id, err := uuid.Parse(req.GetGameId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid game id")
	}
	if err := h.service.Delete(ctx, id, req.GetExpectedRevision(), req.GetActorId()); err != nil {
		return nil, gameStatusError(err)
	}
	return &gamev1.DeleteGameResponse{Success: true}, nil
}
