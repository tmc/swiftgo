package census

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWalkFollowVisitsSymlinkedDirectoryOnce(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "Package.swift"), []byte("// package"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "overlay")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(target, "loop")); err != nil {
		t.Fatal(err)
	}

	var files []string
	if err := walkFollow(root, func(path, name string, isDir bool) error {
		if !isDir {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "Package.swift" {
		t.Fatalf("visited files = %v, want one Package.swift", files)
	}
}
