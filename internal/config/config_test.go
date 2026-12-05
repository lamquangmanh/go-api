package config

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestDatabaseDSNPreservesValues(t *testing.T) {
	for _, password := range []string{"", `pass word'\test`} {
		db := DatabaseConfig{
			Host: "/tmp", Port: 5432, User: "test user",
			Password: password, Name: "test database", SSLMode: "disable",
		}
		parsed, err := pgx.ParseConfig(db.DSN())
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Host != db.Host || parsed.User != db.User || parsed.Password != password || parsed.Database != db.Name {
			t.Fatalf("DSN did not preserve database configuration")
		}
	}
}
