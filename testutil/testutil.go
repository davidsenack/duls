package testutil

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Fixture represents a test directory structure with files of known sizes.
type Fixture struct {
	Dirs  []string         // directories to create
	Files map[string]int64 // file path -> size
}

// Fixtures contains predefined test structures.
var Fixtures = map[string]Fixture{
	"basic": {
		Dirs: []string{"subdir1", "subdir2"},
		Files: map[string]int64{
			"root.txt":          100,
			"subdir1/file1.txt": 200,
			"subdir2/file2.txt": 300,
		},
	},
	"with_hidden": {
		Dirs: []string{"visible", ".hidden"},
		Files: map[string]int64{
			"visible/file.txt":   100,
			".hidden/secret.txt": 100,
			".dotfile":           50,
		},
	},
	"nested": {
		Dirs: []string{"a", "a/b", "a/b/c", "a/b/c/d"},
		Files: map[string]int64{
			"a/file.txt":       100,
			"a/b/file.txt":     100,
			"a/b/c/file.txt":   100,
			"a/b/c/d/file.txt": 100,
		},
	},
	"empty": {
		Dirs:  []string{"empty_dir"},
		Files: map[string]int64{},
	},
}

// Setup creates a test fixture in the given directory.
func Setup(t *testing.T, dir string, fixtureName string) {
	t.Helper()

	fixture, ok := Fixtures[fixtureName]
	if !ok {
		t.Fatalf("unknown fixture: %s", fixtureName)
	}

	// Create directories
	for _, d := range fixture.Dirs {
		path := filepath.Join(dir, d)
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatalf("failed to create dir %s: %v", path, err)
		}
	}

	// Create files with specified sizes
	for file, size := range fixture.Files {
		path := filepath.Join(dir, file)
		parent := filepath.Dir(path)
		if err := os.MkdirAll(parent, 0755); err != nil {
			t.Fatalf("failed to create parent dir for %s: %v", path, err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0644); err != nil {
			t.Fatalf("failed to create file %s: %v", path, err)
		}
	}
}

// ExpectedMinSize returns the minimum expected logical size of a fixture.
func ExpectedMinSize(fixtureName string) int64 {
	fixture, ok := Fixtures[fixtureName]
	if !ok {
		return 0
	}
	var total int64
	for _, size := range fixture.Files {
		total += size
	}
	return total
}

// CreateFile creates a file with the specified size.
func CreateFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("failed to create parent dir: %v", err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0644); err != nil {
		t.Fatalf("failed to create file %s: %v", path, err)
	}
}

// CreateDir creates a directory.
func CreateDir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatalf("failed to create dir %s: %v", path, err)
	}
}

// CreateSymlink creates a symbolic link.
func CreateSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("failed to create symlink %s -> %s: %v", link, target, err)
	}
}

// MakeUnreadable makes a file or directory unreadable.
func MakeUnreadable(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0000); err != nil {
		t.Fatalf("failed to chmod %s: %v", path, err)
	}
	t.Cleanup(func() {
		os.Chmod(path, 0755) // restore for cleanup
	})
}

// CreateManyFiles creates n files in the given directory.
func CreateManyFiles(t *testing.T, dir string, n int, sizeEach int64) {
	t.Helper()
	for i := 0; i < n; i++ {
		path := filepath.Join(dir, fmt.Sprintf("file%05d.txt", i))
		CreateFile(t, path, sizeEach)
	}
}

// CreateDeepNesting creates directories nested to the specified depth.
func CreateDeepNesting(t *testing.T, base string, depth int) string {
	t.Helper()
	current := base
	for i := 0; i < depth; i++ {
		current = filepath.Join(current, fmt.Sprintf("level%d", i))
	}
	if err := os.MkdirAll(current, 0755); err != nil {
		t.Fatalf("failed to create deep nesting: %v", err)
	}
	return current
}
