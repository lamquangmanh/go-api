package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const gameManifestLimit = 32 * 1024

var gameBuildKeyPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type GameBuildValidator struct {
	origin string
	client http.Client
}

func NewGameBuildValidator(origin string, client *http.Client) (*GameBuildValidator, error) {
	u, err := url.Parse(origin)
	if err != nil {
		return nil, fmt.Errorf("invalid game asset origin: %w", err)
	}
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("game asset origin must be an HTTPS origin without credentials, path, query or fragment")
	}
	if client == nil {
		client = http.DefaultClient
	}
	safeClient := *client
	safeClient.Timeout = 3 * time.Second
	safeClient.Jar = nil
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &GameBuildValidator{origin: "https://" + u.Host, client: safeClient}, nil
}

func (v *GameBuildValidator) Validate(ctx context.Context, key string) (bool, error) {
	if !gameBuildKeyPattern.MatchString(key) {
		return false, fmt.Errorf("invalid game build key")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	base := v.origin + "/" + key + "/"

	data, err := v.fetch(ctx, base+"manifest.json", "application/json", true)
	if err != nil {
		return false, fmt.Errorf("game build manifest: %w", err)
	}
	var manifest struct {
		SchemaVersion   int    `json:"schema_version"`
		BuildKey        string `json:"build_key"`
		MobileSupported *bool  `json:"mobile_supported"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return false, fmt.Errorf("decode game build manifest: %w", err)
	}
	if manifest.SchemaVersion != 1 || manifest.BuildKey != key || manifest.MobileSupported == nil {
		return false, fmt.Errorf("game build manifest does not match the required schema or key")
	}
	if _, err := v.fetch(ctx, base+"index.html", "text/html", false); err != nil {
		return false, fmt.Errorf("game build index: %w", err)
	}
	if _, err := v.fetch(ctx, base+"cover.webp", "image/webp", false); err != nil {
		return false, fmt.Errorf("game build cover: %w", err)
	}
	return *manifest.MobileSupported, nil
}

func (v *GameBuildValidator) fetch(ctx context.Context, address, contentType string, readBody bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := v.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status %d", response.StatusCode)
	}
	actualType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || actualType != contentType {
		return nil, fmt.Errorf("unexpected content type %q, expected %s", response.Header.Get("Content-Type"), contentType)
	}
	if !readBody {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, gameManifestLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > gameManifestLimit {
		return nil, fmt.Errorf("game build manifest exceeds %d bytes", gameManifestLimit)
	}
	return data, nil
}
