package favorites

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestFavoritesCRUD(t *testing.T) {
	svc := New(t.TempDir())

	fav, err := svc.Add("东京塔", 35.65858, 139.74543)
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	list, err := svc.List()
	if err != nil || len(list) != 1 || list[0].Name != "东京塔" {
		t.Fatalf("unexpected list: %+v, err=%v", list, err)
	}
	after, err := svc.Delete(fav.ID)
	if err != nil || len(after) != 0 {
		t.Fatalf("expected empty after delete, got %+v err=%v", after, err)
	}
}

func TestCorruptFavoritesAreNotOverwritten(t *testing.T) {
	for _, input := range []string{`[{"id":"old",`, "null"} {
		dir := t.TempDir()
		path := filepath.Join(dir, "favorites.json")
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		store := New(dir)
		if _, err := store.List(); err == nil {
			t.Fatal("unreadable data was treated as an empty list")
		}
		if _, err := store.Add("New", 12, 34); err == nil {
			t.Fatal("Add should preserve unreadable data")
		}
		if _, err := store.Delete("old"); err == nil {
			t.Fatal("Delete should preserve unreadable data")
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != input {
			t.Fatalf("original data changed: %q, %v", data, err)
		}
	}
}

func TestConcurrentAddPreservesExistingFavorites(t *testing.T) {
	dir := t.TempDir()
	legacy := `[{"id":"city","name":"Seattle","latitude":47.6,"longitude":-122.3,"createdAt":"2026-01-01T00:00:00Z"}]`
	path := filepath.Join(dir, "favorites.json")
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store := New(dir)
	const count = 12
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			<-start
			if _, err := store.Add("", float64(i), -100); err != nil {
				t.Errorf("add %d: %v", i, err)
			}
		})
	}
	close(start)
	wg.Wait()
	all, err := New(dir).List()
	if err != nil || len(all) != count+1 {
		t.Fatalf("lost updates: %d places, err=%v", len(all), err)
	}
	if last := all[count]; last.ID != "city" || last.Name != "Seattle" || last.Latitude != 47.6 || last.Longitude != -122.3 || last.CreatedAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("legacy entry changed: %+v", last)
	}
	seen := make(map[string]bool)
	for _, f := range all {
		if seen[f.ID] || f.ID == "" {
			t.Fatalf("duplicate or missing ID %q", f.ID)
		}
		seen[f.ID] = true
	}
}
