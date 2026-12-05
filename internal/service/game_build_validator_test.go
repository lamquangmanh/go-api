package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGameBuildValidator(t *testing.T) {
	key := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name        string
		manifest    string
		indexStatus int
		coverType   string
		wantErr     bool
	}{
		{"valid", fmt.Sprintf(`{"schema_version":1,"build_key":%q,"mobile_supported":false}`, key), 200, "image/webp", false},
		{"wrong key", `{"schema_version":1,"build_key":"wrong","mobile_supported":true}`, 200, "image/webp", true},
		{"missing mobile", fmt.Sprintf(`{"schema_version":1,"build_key":%q}`, key), 200, "image/webp", true},
		{"invalid schema", fmt.Sprintf(`{"schema_version":2,"build_key":%q,"mobile_supported":true}`, key), 200, "image/webp", true},
		{"malformed json", `{"schema_version":`, 200, "image/webp", true},
		{"oversized manifest", strings.Repeat(" ", 32*1024+1), 200, "image/webp", true},
		{"max manifest size", fmt.Sprintf(`{"schema_version":1,"build_key":%q,"mobile_supported":false}`, key) + strings.Repeat(" ", 32*1024-len(fmt.Sprintf(`{"schema_version":1,"build_key":%q,"mobile_supported":false}`, key))), 200, "image/webp", false},
		{"redirect index", fmt.Sprintf(`{"schema_version":1,"build_key":%q,"mobile_supported":true}`, key), 302, "image/webp", true},
		{"missing index", fmt.Sprintf(`{"schema_version":1,"build_key":%q,"mobile_supported":true}`, key), 404, "image/webp", true},
		{"wrong cover mime", fmt.Sprintf(`{"schema_version":1,"build_key":%q,"mobile_supported":true}`, key), 200, "text/html", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/" + key + "/manifest.json":
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, tc.manifest)
				case "/" + key + "/index.html":
					w.Header().Set("Content-Type", "text/html")
					w.Header().Set("Location", "/elsewhere")
					w.WriteHeader(tc.indexStatus)
				case "/" + key + "/cover.webp":
					w.Header().Set("Content-Type", tc.coverType)
				default:
					t.Errorf("unexpected request path: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			validator, err := NewGameBuildValidator(server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			mobile, err := validator.Validate(context.Background(), key)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected validation result: mobile=%v err=%v", mobile, err)
			}
			if !tc.wantErr && mobile {
				t.Fatal("expected mobile_supported=false from manifest")
			}
		})
	}
}

func TestGameBuildValidatorRequestTimeout(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	validator, err := NewGameBuildValidator(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := validator.Validate(context.Background(), strings.Repeat("a", 64)); err == nil {
		t.Fatal("expected per-request timeout")
	}
	if elapsed := time.Since(start); elapsed < 2800*time.Millisecond || elapsed > 5*time.Second {
		t.Fatalf("expected a three-second timeout, got %s", elapsed)
	}
}

func TestGameBuildValidatorRejectsUnsafeInput(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid input must not cause a network request")
	}))
	defer server.Close()
	for _, origin := range []string{"http://example.com", "https://user@example.com", "https://example.com/path", "https://example.com?q=1"} {
		if _, err := NewGameBuildValidator(origin, server.Client()); err == nil {
			t.Errorf("expected invalid origin %q to be rejected", origin)
		}
	}
	validator, err := NewGameBuildValidator(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "../secret", strings.Repeat("A", 64), strings.Repeat("a", 63)} {
		if _, err := validator.Validate(context.Background(), key); err == nil {
			t.Errorf("expected invalid key %q to be rejected", key)
		}
	}
}

func TestGameBuildValidatorHonorsContextCancellation(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	validator, err := NewGameBuildValidator(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := validator.Validate(ctx, strings.Repeat("a", 64)); err == nil {
		t.Fatal("expected timeout error")
	}
}
