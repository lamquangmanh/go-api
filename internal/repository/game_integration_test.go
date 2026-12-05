package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func gameTestPool(t *testing.T) *pgxpool.Pool {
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
	return pool
}

func TestGameSlugRemainsReservedAfterDeletion(t *testing.T) {
	ctx := context.Background()
	pool := gameTestPool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	slug := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO games (name, slug) VALUES ('Game', $1)`, slug); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE games SET deleted_at = NOW() WHERE slug = $1`, slug); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO games (name, slug) VALUES ('Another', $1)`, slug)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected unique violation for deleted slug, got %v", err)
	}
}

func TestGameStorageRejectsInvalidValues(t *testing.T) {
	ctx := context.Background()
	pool := gameTestPool(t)
	for _, tc := range []struct {
		name, query string
	}{
		{"empty name", `INSERT INTO games (name, slug) VALUES ('', 'invalid-name')`},
		{"invalid slug", `INSERT INTO games (name, slug) VALUES ('Game', '-invalid')`},
		{"negative order", `INSERT INTO games (name, slug, display_order) VALUES ('Game', 'negative-order', -1)`},
		{"invalid status", `INSERT INTO games (name, slug, status) VALUES ('Game', 'invalid-status', 'OTHER')`},
		{"invalid build key", `INSERT INTO games (name, slug, build_key) VALUES ('Game', 'invalid-build', 'abc')`},
		{"invalid revision", `INSERT INTO games (name, slug, revision) VALUES ('Game', 'invalid-revision', 0)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			_, err = tx.Exec(ctx, tc.query)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
				t.Fatalf("expected check violation, got %v", err)
			}
		})
	}
}

func TestGameRevisionPreventsLostUpdates(t *testing.T) {
	ctx := context.Background()
	pool := gameTestPool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	q := New(tx)
	game, err := q.CreateGame(ctx, CreateGameParams{Name: "Game", Slug: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	update := UpdateGameParams{GameID: game.GameID, ExpectedRevision: game.Revision, Name: "Updated"}
	updated, err := q.UpdateGame(ctx, update)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != game.Revision+1 {
		t.Fatalf("expected revision %d, got %d", game.Revision+1, updated.Revision)
	}
	update.Name = "Stale"
	_, err = q.UpdateGame(ctx, update)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected stale update to affect no rows, got %v", err)
	}
}

func TestPublicGameQueriesExcludeUnpublishedAndDeleted(t *testing.T) {
	ctx := context.Background()
	pool := gameTestPool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	defer tx.Rollback(ctx)
	q := New(tx)
	prefix := uuid.NewString()
	build := pgtype.Text{String: strings.Repeat("a", 64), Valid: true}

	makeGame := func(suffix string, order int32, publish, deleted bool) *Game {
		t.Helper()
		game, err := q.CreateGame(ctx, CreateGameParams{
			Name: prefix + " % " + suffix, Slug: prefix + "-" + suffix,
			BuildKey: build, DisplayOrder: order,
		})
		if err != nil {
			t.Fatal(err)
		}
		if publish {
			game, err = q.SetGamePublication(ctx, SetGamePublicationParams{
				GameID: game.GameID, ExpectedRevision: game.Revision, NewStatus: "PUBLISHED",
				MobileSupported: pgtype.Bool{Bool: true, Valid: true},
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if deleted {
			_, err = q.DeleteGame(ctx, DeleteGameParams{GameID: game.GameID, ExpectedRevision: game.Revision})
			if err != nil {
				t.Fatal(err)
			}
		}
		return game
	}
	first := makeGame("a", 1, true, false)
	second := makeGame("b", 1, true, false)
	draft := makeGame("draft", 0, false, false)
	removed := makeGame("deleted", 0, true, true)

	for _, game := range []*Game{draft, removed} {
		if _, err := q.GetPublicGame(ctx, game.Slug); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("expected %s to be hidden, got %v", game.Slug, err)
		}
	}
	if _, err := q.GetPublicGame(ctx, first.Slug); err != nil {
		t.Fatalf("published game should be visible: %v", err)
	}
	count, err := q.CountPublicGames(ctx, strings.ToUpper(prefix)+" %")
	if err != nil || count != 2 {
		t.Fatalf("expected two matching public games, got %d, %v", count, err)
	}
	page, err := q.ListPublicGames(ctx, ListPublicGamesParams{PSearch: prefix + " %", PLimit: 1, POffset: 1})
	if err != nil || len(page) != 1 || page[0].Slug != second.Slug {
		t.Fatalf("unexpected second page: %v, %v", page, err)
	}
	count, err = q.CountPublicGames(ctx, prefix+" _")
	if err != nil || count != 0 {
		t.Fatalf("search should treat wildcard characters literally, got %d, %v", count, err)
	}
}

func TestGameConcurrentUpdatesAllowOnlyOneWriter(t *testing.T) {
	ctx := context.Background()
	pool := gameTestPool(t)
	q := New(pool)
	game, err := q.CreateGame(ctx, CreateGameParams{Name: "Game", Slug: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM games WHERE game_id = $1`, game.GameID); err != nil {
			t.Errorf("cleanup game: %v", err)
		}
	})
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, name := range []string{"First", "Second"} {
		go func(name string) {
			<-start
			_, err := q.UpdateGame(ctx, UpdateGameParams{GameID: game.GameID, ExpectedRevision: game.Revision, Name: name})
			results <- err
		}(name)
	}
	close(start)
	succeeded, conflicted := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, pgx.ErrNoRows):
			conflicted++
		default:
			t.Fatalf("unexpected update error: %v", err)
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("expected one successful update and one stale update; got %d and %d", succeeded, conflicted)
	}
}

func TestGameConcurrentCreationReservesSlug(t *testing.T) {
	ctx := context.Background()
	pool := gameTestPool(t)
	q := New(pool)
	slug := uuid.NewString()
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM games WHERE slug = $1`, slug); err != nil {
			t.Errorf("cleanup game: %v", err)
		}
	})
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, err := q.CreateGame(ctx, CreateGameParams{Name: "Game", Slug: slug})
			results <- err
		}()
	}
	close(start)
	succeeded, duplicate := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		var pgErr *pgconn.PgError
		switch {
		case err == nil:
			succeeded++
		case errors.As(err, &pgErr) && pgErr.Code == "23505":
			duplicate++
		default:
			t.Fatalf("unexpected create error: %v", err)
		}
	}
	if succeeded != 1 || duplicate != 1 {
		t.Fatalf("expected one successful create and one duplicate; got %d and %d", succeeded, duplicate)
	}
}
