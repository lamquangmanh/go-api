package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
)

type fakeGameBuildChecker struct {
	err   error
	calls int
}

func (c *fakeGameBuildChecker) Validate(_ context.Context, _ string) (bool, error) {
	c.calls++
	return true, c.err
}

func gameServiceForTest(t *testing.T) (*GameService, *fakeGameBuildChecker) {
	t.Helper()
	dsn := os.Getenv("WEBGAME_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set WEBGAME_TEST_DATABASE_URL to an isolated migrated test database")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	checker := &fakeGameBuildChecker{}
	return NewGameService(repository.New(tx), checker), checker
}

func TestGameServiceLifecycle(t *testing.T) {
	ctx := context.Background()
	svc, checker := gameServiceForTest(t)
	actor, slug, key := uuid.NewString(), uuid.NewString(), strings.Repeat("a", 64)
	game, err := svc.Create(ctx, GameCreateInput{Name: " Game ", Slug: slug, BuildKey: key, ActorID: actor})
	if err != nil || game.Name != "Game" || game.Status != "DRAFT" || checker.calls != 1 {
		t.Fatalf("create draft: game=%+v calls=%d err=%v", game, checker.calls, err)
	}
	if _, err := svc.GetPublic(ctx, slug); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("draft should be hidden: %v", err)
	}
	checker.err = errors.New("asset unavailable")
	if _, err := svc.SetPublication(ctx, game.GameID, game.Revision, true, actor); !errors.Is(err, ErrGameBuildUnavailable) {
		t.Fatalf("publish should fail on preflight error: %v", err)
	}
	unchanged, err := svc.GetAdmin(ctx, game.GameID)
	if err != nil || unchanged.Revision != game.Revision || unchanged.Status != "DRAFT" {
		t.Fatalf("failed preflight must not alter game: %+v, %v", unchanged, err)
	}
	checker.err = nil
	published, err := svc.SetPublication(ctx, game.GameID, game.Revision, true, actor)
	if err != nil || published.Status != "PUBLISHED" {
		t.Fatalf("publish: %+v, %v", published, err)
	}
	if _, err := svc.GetPublic(ctx, slug); err != nil {
		t.Fatalf("published game should be visible: %v", err)
	}
	checker.err = errors.New("replacement build unavailable")
	_, err = svc.Update(ctx, GameUpdateInput{
		ID: game.GameID, Revision: published.Revision, Name: "Changed",
		BuildKey: strings.Repeat("b", 64), ActorID: actor,
	})
	if !errors.Is(err, ErrGameBuildUnavailable) {
		t.Fatalf("updating published game with unavailable build must fail: %v", err)
	}
	unchanged, err = svc.GetAdmin(ctx, game.GameID)
	if err != nil || unchanged.Revision != published.Revision || unchanged.Name != published.Name || unchanged.BuildKey != published.BuildKey {
		t.Fatalf("failed update must not alter game: %+v, %v", unchanged, err)
	}
	checker.err = nil
	if _, err := svc.Update(ctx, GameUpdateInput{ID: game.GameID, Revision: game.Revision, Name: "Stale", BuildKey: key, ActorID: actor}); !errors.Is(err, ErrGameConflict) {
		t.Fatalf("stale update should conflict: %v", err)
	}
	if _, err := svc.SetPublication(ctx, game.GameID, published.Revision, true, actor); !errors.Is(err, ErrGameState) {
		t.Fatalf("publishing twice should fail: %v", err)
	}
	hidden, err := svc.SetPublication(ctx, game.GameID, published.Revision, false, actor)
	if err != nil || hidden.Status != "DRAFT" {
		t.Fatalf("unpublish: %+v, %v", hidden, err)
	}
	if _, err := svc.GetPublic(ctx, slug); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("unpublished game should be hidden: %v", err)
	}
	if err := svc.Delete(ctx, game.GameID, hidden.Revision, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetPublic(ctx, slug); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("deleted game should be hidden: %v", err)
	}
	if _, err := svc.Create(ctx, GameCreateInput{Name: "Again", Slug: slug, ActorID: actor}); !errors.Is(err, ErrGameConflict) {
		t.Fatalf("deleted slug must remain reserved: %v", err)
	}
}

func TestGameServicePaginationValidation(t *testing.T) {
	ctx := context.Background()
	svc, _ := gameServiceForTest(t)
	for _, tc := range []struct {
		search      string
		page, limit int32
	}{
		{"", 0, 24}, {"", 1, 0}, {"", 1, 101}, {strings.Repeat("x", 101), 1, 24},
	} {
		if _, _, err := svc.ListPublic(ctx, tc.search, tc.page, tc.limit); !errors.Is(err, ErrGameInvalid) {
			t.Errorf("expected invalid pagination for %+v, got %v", tc, err)
		}
	}
	if _, _, err := svc.ListAdmin(ctx, "", "OTHER", 1, 24); !errors.Is(err, ErrGameInvalid) {
		t.Fatalf("expected invalid status, got %v", err)
	}
	if _, _, err := svc.ListPublic(ctx, "", 2147483647, 100); err != nil {
		t.Fatalf("large valid page must not overflow: %v", err)
	}
}

func TestGameServiceRejectsInvalidInputs(t *testing.T) {
	ctx := context.Background()
	svc, _ := gameServiceForTest(t)
	valid := GameCreateInput{Name: "Game", Slug: uuid.NewString(), ActorID: uuid.NewString()}
	for _, tc := range []struct {
		name string
		edit func(*GameCreateInput)
	}{
		{"name", func(in *GameCreateInput) { in.Name = "  " }},
		{"slug", func(in *GameCreateInput) { in.Slug = "../unsafe" }},
		{"actor", func(in *GameCreateInput) { in.ActorID = "" }},
		{"order", func(in *GameCreateInput) { in.DisplayOrder = -1 }},
		{"summary", func(in *GameCreateInput) { in.Summary = strings.Repeat("x", 501) }},
		{"key", func(in *GameCreateInput) { in.BuildKey = "invalid" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := valid
			tc.edit(&in)
			if _, err := svc.Create(ctx, in); !errors.Is(err, ErrGameInvalid) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
}
