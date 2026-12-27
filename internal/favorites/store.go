// Package favorites persists location bookmarks on this Mac.
package favorites

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yeshan333/ios-location-mygo/internal/atomicfile"
	"github.com/yeshan333/ios-location-mygo/internal/geo"
)

// Favorite is a user-saved location bookmark.
type Favorite struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	CreatedAt string  `json:"createdAt"`
}

// Store reads and writes the existing favorites.json file in the app data directory.
type Store struct {
	path string
	mu   sync.Mutex
}

func New(dir string) *Store {
	return &Store{path: filepath.Join(dir, "favorites.json")}
}

func (s *Store) List() ([]Favorite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list()
}

func (s *Store) list() ([]Favorite, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Favorite{}, nil
		}
		return nil, err
	}
	var favs []Favorite
	if err := json.Unmarshal(raw, &favs); err != nil {
		// Never replace an unreadable collection on the next Add or Delete.
		return nil, fmt.Errorf("favorites.json: %w", err)
	}
	if favs == nil {
		return nil, fmt.Errorf("favorites.json: expected an array")
	}
	return favs, nil
}

func (s *Store) save(favs []Favorite) error {
	path := s.path
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(favs, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data)
}

func (s *Store) Add(name string, lat, lng float64) (Favorite, error) {
	if err := geo.Validate(lat, lng); err != nil {
		return Favorite{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("%.4f, %.4f", lat, lng)
	}
	if len([]rune(name)) > 40 {
		name = string([]rune(name)[:40])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	favs, err := s.list()
	if err != nil {
		return Favorite{}, err
	}
	fav := Favorite{
		ID:        strconv.FormatInt(time.Now().UnixNano(), 36),
		Name:      name,
		Latitude:  lat,
		Longitude: lng,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	favs = append([]Favorite{fav}, favs...)
	if len(favs) > 100 {
		favs = favs[:100]
	}
	if err := s.save(favs); err != nil {
		return Favorite{}, err
	}
	return fav, nil
}

func (s *Store) Delete(id string) ([]Favorite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	favs, err := s.list()
	if err != nil {
		return nil, err
	}
	out := make([]Favorite, 0, len(favs))
	for _, f := range favs {
		if f.ID != id {
			out = append(out, f)
		}
	}
	if err := s.save(out); err != nil {
		return nil, err
	}
	return out, nil
}
