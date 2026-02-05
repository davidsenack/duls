package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestWalkSize_SingleFile(t *testing.T) {
	dir := t.TempDir()
	content := []byte("Hello, World!") // 13 bytes
	filePath := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatal(err)
	}

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Size should be at least 13 bytes (may be more due to block alignment)
	if size < 13 {
		t.Errorf("walkSize returned %d; expected at least 13", size)
	}
}

func TestWalkSize_EmptyDirectory(t *testing.T) {
	dir := t.TempDir()

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	if size != 0 {
		t.Errorf("walkSize on empty dir = %d; expected 0", size)
	}
}

func TestWalkSize_NestedDirectories(t *testing.T) {
	dir := t.TempDir()

	// Create nested structure
	nested := filepath.Join(dir, "a", "b", "c")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}

	// Add files at different levels
	files := map[string]int{
		filepath.Join(dir, "root.txt"):            100,
		filepath.Join(dir, "a", "level1.txt"):     200,
		filepath.Join(dir, "a", "b", "level2.txt"): 300,
		filepath.Join(nested, "deep.txt"):          400,
	}

	for path, size := range files {
		if err := os.WriteFile(path, make([]byte, size), 0644); err != nil {
			t.Fatal(err)
		}
	}

	var bytesCounter, filesCounter ShardedCounter
	size := walkSize(dir, false, 0, true, &bytesCounter, &filesCounter, 4)

	// Total should be at least 1000 bytes
	if size < 1000 {
		t.Errorf("walkSize = %d; expected at least 1000", size)
	}
}

func TestWalkSize_HiddenFiles_Excluded(t *testing.T) {
	dir := t.TempDir()

	// Create visible and hidden files with larger sizes to distinguish from block overhead
	if err := os.WriteFile(filepath.Join(dir, "visible.txt"), make([]byte, 10000), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), make([]byte, 10000), 0644); err != nil {
		t.Fatal(err)
	}

	var bytesHidden, filesHidden ShardedCounter
	sizeWithHidden := walkSize(dir, false, 0, true, &bytesHidden, &filesHidden, 4)

	var bytesNoHidden, filesNoHidden ShardedCounter
	sizeWithoutHidden := walkSize(dir, false, 0, false, &bytesNoHidden, &filesNoHidden, 4)

	// Size with hidden should be roughly double
	if sizeWithoutHidden >= sizeWithHidden {
		t.Errorf("sizeWithoutHidden (%d) >= sizeWithHidden (%d); hidden files should be excluded",
			sizeWithoutHidden, sizeWithHidden)
	}
}

func TestWalkSize_HiddenFiles_Included(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "visible.txt"), make([]byte, 1000), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), make([]byte, 1000), 0644); err != nil {
		t.Fatal(err)
	}

	var bytes, files ShardedCounter
	// showHidden = true
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Should count both files (at least 2000 logical bytes)
	if size < 2000 {
		t.Errorf("walkSize with showHidden=true = %d; expected >= 2000", size)
	}
}

func TestWalkSize_Concurrency(t *testing.T) {
	dir := t.TempDir()

	// Create many directories to exercise parallelism
	for i := 0; i < 50; i++ {
		subdir := filepath.Join(dir, "dir"+string(rune('A'+i%26))+string(rune('0'+i/26)))
		if err := os.Mkdir(subdir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(subdir, "file.txt"), make([]byte, 100), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Test with different worker counts - results should be identical
	workers := []int{1, 2, 4, 8}
	var sizes []int64

	for _, w := range workers {
		var bytes, files ShardedCounter
		size := walkSize(dir, false, 0, true, &bytes, &files, w)
		sizes = append(sizes, size)
	}

	// All worker counts should produce same result
	for i := 1; i < len(sizes); i++ {
		if sizes[i] != sizes[0] {
			t.Errorf("worker count %d produced size %d; worker count %d produced %d",
				workers[i], sizes[i], workers[0], sizes[0])
		}
	}
}

func TestWalkSize_RaceCondition(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping race condition test in short mode")
	}

	dir := t.TempDir()

	// Create structure with many files
	for i := 0; i < 20; i++ {
		subdir := filepath.Join(dir, "dir"+string(rune('0'+i)))
		if err := os.Mkdir(subdir, 0755); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 10; j++ {
			path := filepath.Join(subdir, "file"+string(rune('0'+j))+".txt")
			if err := os.WriteFile(path, make([]byte, 100), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Run multiple concurrent scans - should not race
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var bytes, files ShardedCounter
			walkSize(dir, false, 0, true, &bytes, &files, 4)
		}()
	}
	wg.Wait()
}

func TestWalkSize_Symlinks(t *testing.T) {
	dir := t.TempDir()

	// Create target file with larger size
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, make([]byte, 50000), 0644); err != nil {
		t.Fatal(err)
	}

	// Create symlink
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Size should only count target once (symlinks are skipped)
	// Size should be around 50KB (one file), not 100KB (if symlinks were followed)
	if size >= 90000 {
		t.Errorf("walkSize with symlink = %d; expected < 90000 (symlinks should be skipped)", size)
	}
}

func TestWalkSize_CircularSymlinks(t *testing.T) {
	dir := t.TempDir()

	// Create circular symlinks
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")

	if err := os.Symlink(b, a); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, b); err != nil {
		t.Fatal(err)
	}

	// Create a regular file too
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), make([]byte, 100), 0644); err != nil {
		t.Fatal(err)
	}

	// Should complete without infinite loop
	done := make(chan struct{})
	go func() {
		var bytes, files ShardedCounter
		walkSize(dir, false, 0, true, &bytes, &files, 4)
		close(done)
	}()

	select {
	case <-done:
		// Success
	case <-time.After(5 * time.Second):
		t.Fatal("walkSize appears to be stuck in infinite loop")
	}
}

func TestWalkSize_PermissionDenied(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("test requires non-root user")
	}

	dir := t.TempDir()

	// Create accessible file
	if err := os.WriteFile(filepath.Join(dir, "accessible.txt"), make([]byte, 100), 0644); err != nil {
		t.Fatal(err)
	}

	// Create inaccessible directory
	noAccess := filepath.Join(dir, "no_access")
	if err := os.Mkdir(noAccess, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noAccess, "secret.txt"), make([]byte, 100), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(noAccess, 0000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(noAccess, 0755) // cleanup

	// Should complete without panic
	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Should at least count the accessible file
	if size < 100 {
		t.Errorf("walkSize = %d; expected at least 100", size)
	}
}

