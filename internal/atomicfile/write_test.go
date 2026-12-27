package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceIsPrivateAndCleansUpOnRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected permissions %o", info.Mode().Perm())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new" {
		t.Fatalf("replacement missing: %q, %v", data, err)
	}
	// Directories cannot be replaced by files, even under privileged users.
	blocked := filepath.Join(dir, "blocked")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Write(blocked, []byte("discard")); err == nil {
		t.Fatal("rename failure suppressed")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 || !files[0].IsDir() || files[0].Name() != "blocked" || files[1].Name() != "data.json" {
		t.Fatalf("failed rename left debris: %v %v", files, err)
	}
}
