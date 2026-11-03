package scrape

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// SteamGridDB finds vertical box art (600x900 "grids") by title. Needs a free API key
// from steamgriddb.com/profile/preferences/api.
type SteamGridDB struct {
	Key  string
	Base string // overridable for tests
}

func NewSteamGridDB(key string) *SteamGridDB {
	return &SteamGridDB{Key: key, Base: "https://www.steamgriddb.com/api/v2"}
}

func (s *SteamGridDB) Name() string   { return "steamgriddb" }
func (s *SteamGridDB) Supplies() Need { return Need{Cover: true} }

func (s *SteamGridDB) Find(ctx context.Context, g library.Game) (Result, error) {
	var search struct {
		Data []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := s.getJSON(ctx, "/search/autocomplete/"+url.PathEscape(library.Title(g.Name)), &search); err != nil {
		return Result{}, err
	}
	if len(search.Data) == 0 {
		return Result{}, ErrNotFound
	}
	var grids struct {
		Data []struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	path := "/grids/game/" + strconv.Itoa(search.Data[0].ID) + "?dimensions=600x900&types=static&nsfw=false&humor=false"
	if err := s.getJSON(ctx, path, &grids); err != nil {
		return Result{}, err
	}
	if len(grids.Data) == 0 {
		return Result{}, ErrNotFound
	}
	return Result{Cover: grids.Data[0].URL}, nil
}

func (s *SteamGridDB) getJSON(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", s.Base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Key)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusUnauthorized:
		return fmt.Errorf("API key rejected; check it in settings")
	default:
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
