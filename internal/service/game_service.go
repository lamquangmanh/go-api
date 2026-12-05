package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"go-api/internal/repository"
)

var (
	ErrGameInvalid          = errors.New("invalid game input")
	ErrGameNotFound         = errors.New("game not found")
	ErrGameConflict         = errors.New("game conflict")
	ErrGameState            = errors.New("invalid game state transition")
	ErrGameBuildUnavailable = errors.New("game build preflight failed")
	gameSlugPattern         = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
)

type GameBuildChecker interface {
	Validate(context.Context, string) (bool, error)
}

type GameService struct {
	q       *repository.Queries
	checker GameBuildChecker
}

func NewGameService(q *repository.Queries, checker GameBuildChecker) *GameService {
	return &GameService{q: q, checker: checker}
}

type GameCreateInput struct {
	Name, Slug, Summary, BuildKey, ActorID string
	DisplayOrder                           int32
}

type GameUpdateInput struct {
	ID                               uuid.UUID
	Revision                         int64
	Name, Summary, BuildKey, ActorID string
	DisplayOrder                     int32
}

func validateGameFields(name, summary, key, actor string, order int32) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 120 ||
		!utf8.ValidString(summary) || utf8.RuneCountInString(summary) > 500 || order < 0 ||
		(key != "" && !gameBuildKeyPattern.MatchString(key)) {
		return "", fmt.Errorf("%w: name, summary, build key or display order", ErrGameInvalid)
	}
	if id, err := uuid.Parse(actor); err != nil || id == uuid.Nil {
		return "", fmt.Errorf("%w: actor", ErrGameInvalid)
	}
	return name, nil
}

func gameText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func (s *GameService) checkBuild(ctx context.Context, key string) (pgtype.Bool, error) {
	if key == "" {
		return pgtype.Bool{}, nil
	}
	if s.checker == nil {
		return pgtype.Bool{}, fmt.Errorf("%w: validator is not configured", ErrGameBuildUnavailable)
	}
	mobile, err := s.checker.Validate(ctx, key)
	if err != nil {
		return pgtype.Bool{}, fmt.Errorf("%w: %v", ErrGameBuildUnavailable, err)
	}
	return pgtype.Bool{Bool: mobile, Valid: true}, nil
}

func (s *GameService) Create(ctx context.Context, in GameCreateInput) (*repository.Game, error) {
	name, err := validateGameFields(in.Name, in.Summary, in.BuildKey, in.ActorID, in.DisplayOrder)
	if err != nil {
		return nil, err
	}
	if len(in.Slug) > 80 || !gameSlugPattern.MatchString(in.Slug) {
		return nil, fmt.Errorf("%w: slug", ErrGameInvalid)
	}
	if _, err := s.checkBuild(ctx, in.BuildKey); err != nil {
		return nil, err
	}
	game, err := s.q.CreateGame(ctx, repository.CreateGameParams{
		Name: name, Slug: in.Slug, Summary: in.Summary, BuildKey: gameText(in.BuildKey),
		DisplayOrder: in.DisplayOrder, ActorID: gameText(in.ActorID),
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "games_slug_key" {
			return nil, fmt.Errorf("%w: slug already exists", ErrGameConflict)
		}
		return nil, fmt.Errorf("create game: %w", err)
	}
	return game, nil
}

func (s *GameService) GetAdmin(ctx context.Context, id uuid.UUID) (*repository.Game, error) {
	game, err := s.q.GetAdminGame(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGameNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get admin game: %w", err)
	}
	return game, nil
}

func (s *GameService) GetPublic(ctx context.Context, slug string) (*repository.GetPublicGameRow, error) {
	game, err := s.q.GetPublicGame(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGameNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get public game: %w", err)
	}
	return game, nil
}

func (s *GameService) current(ctx context.Context, id uuid.UUID, revision int64, actor string) (*repository.Game, error) {
	if id == uuid.Nil || revision < 1 {
		return nil, fmt.Errorf("%w: game id or revision", ErrGameInvalid)
	}
	if actorID, err := uuid.Parse(actor); err != nil || actorID == uuid.Nil {
		return nil, fmt.Errorf("%w: actor", ErrGameInvalid)
	}
	game, err := s.GetAdmin(ctx, id)
	if err != nil {
		return nil, err
	}
	if game.Revision != revision {
		return nil, ErrGameConflict
	}
	return game, nil
}

func (s *GameService) casError(ctx context.Context, id uuid.UUID, err error) error {
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err := s.GetAdmin(ctx, id); err != nil {
		return err
	}
	return ErrGameConflict
}

func (s *GameService) Update(ctx context.Context, in GameUpdateInput) (*repository.Game, error) {
	name, err := validateGameFields(in.Name, in.Summary, in.BuildKey, in.ActorID, in.DisplayOrder)
	if err != nil {
		return nil, err
	}
	current, err := s.current(ctx, in.ID, in.Revision, in.ActorID)
	if err != nil {
		return nil, err
	}
	if current.Status == "PUBLISHED" && in.BuildKey == "" {
		return nil, fmt.Errorf("%w: published game requires a build", ErrGameInvalid)
	}
	mobile, err := s.checkBuild(ctx, in.BuildKey)
	if err != nil {
		return nil, err
	}
	game, err := s.q.UpdateGame(ctx, repository.UpdateGameParams{
		GameID: in.ID, ExpectedRevision: in.Revision, Name: name, Summary: in.Summary,
		BuildKey: gameText(in.BuildKey), MobileSupported: mobile, DisplayOrder: in.DisplayOrder, ActorID: gameText(in.ActorID),
	})
	if err != nil {
		return nil, fmt.Errorf("update game: %w", s.casError(ctx, in.ID, err))
	}
	return game, nil
}

func (s *GameService) SetPublication(ctx context.Context, id uuid.UUID, revision int64, publish bool, actor string) (*repository.Game, error) {
	current, err := s.current(ctx, id, revision, actor)
	if err != nil {
		return nil, err
	}
	target := "DRAFT"
	mobile := current.MobileSupported
	if publish {
		target = "PUBLISHED"
	}
	if current.Status == target {
		return nil, ErrGameState
	}
	if publish {
		if !current.BuildKey.Valid {
			return nil, fmt.Errorf("%w: build is required", ErrGameInvalid)
		}
		mobile, err = s.checkBuild(ctx, current.BuildKey.String)
		if err != nil {
			return nil, err
		}
	}
	game, err := s.q.SetGamePublication(ctx, repository.SetGamePublicationParams{
		GameID: id, ExpectedRevision: revision, NewStatus: target, MobileSupported: mobile, ActorID: gameText(actor),
	})
	if err != nil {
		return nil, fmt.Errorf("change game publication: %w", s.casError(ctx, id, err))
	}
	return game, nil
}

func (s *GameService) Delete(ctx context.Context, id uuid.UUID, revision int64, actor string) error {
	if _, err := s.current(ctx, id, revision, actor); err != nil {
		return err
	}
	_, err := s.q.DeleteGame(ctx, repository.DeleteGameParams{GameID: id, ExpectedRevision: revision, ActorID: gameText(actor)})
	if err != nil {
		return fmt.Errorf("delete game: %w", s.casError(ctx, id, err))
	}
	return nil
}

func gamePagination(search string, page, limit int32) (string, int64, error) {
	search = strings.TrimSpace(search)
	if !utf8.ValidString(search) || utf8.RuneCountInString(search) > 100 || page < 1 || limit < 1 || limit > 100 {
		return "", 0, fmt.Errorf("%w: search or pagination", ErrGameInvalid)
	}
	return search, int64(page-1) * int64(limit), nil
}

func (s *GameService) ListPublic(ctx context.Context, search string, page, limit int32) ([]*repository.ListPublicGamesRow, int64, error) {
	search, offset, err := gamePagination(search, page, limit)
	if err != nil {
		return nil, 0, err
	}
	items, err := s.q.ListPublicGames(ctx, repository.ListPublicGamesParams{PSearch: search, POffset: offset, PLimit: limit})
	if err != nil {
		return nil, 0, fmt.Errorf("list public games: %w", err)
	}
	count, err := s.q.CountPublicGames(ctx, search)
	if err != nil {
		return nil, 0, fmt.Errorf("count public games: %w", err)
	}
	return items, count, nil
}

func (s *GameService) ListAdmin(ctx context.Context, search, status string, page, limit int32) ([]*repository.Game, int64, error) {
	search, offset, err := gamePagination(search, page, limit)
	if err != nil {
		return nil, 0, err
	}
	if status != "" && status != "DRAFT" && status != "PUBLISHED" {
		return nil, 0, fmt.Errorf("%w: status", ErrGameInvalid)
	}
	items, err := s.q.ListAdminGames(ctx, repository.ListAdminGamesParams{PStatus: status, PSearch: search, POffset: offset, PLimit: limit})
	if err != nil {
		return nil, 0, fmt.Errorf("list admin games: %w", err)
	}
	count, err := s.q.CountAdminGames(ctx, repository.CountAdminGamesParams{PStatus: status, PSearch: search})
	if err != nil {
		return nil, 0, fmt.Errorf("count admin games: %w", err)
	}
	return items, count, nil
}
