package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestEdge_DeepNesting(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping deep nesting test in short mode")
	}

	dir := t.TempDir()

	// Create 100-level deep nesting with a file at the bottom
	current := dir
	for i := 0; i < 100; i++ {
		current = filepath.Join(current, fmt.Sprintf("level%d", i))
	}
	if err := os.MkdirAll(current, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current, "deep.txt"), make([]byte, 100), 0644); err != nil {
		t.Fatal(err)
	}

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Should complete without stack overflow and find the file
	if size < 100 {
		t.Errorf("walkSize in deep nesting = %d; expected at least 100", size)
	}
}

func TestEdge_ManyFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping many files test in short mode")
	}

	dir := t.TempDir()

	// Create 1000 files
	for i := 0; i < 1000; i++ {
		path := filepath.Join(dir, fmt.Sprintf("file%04d.txt", i))
		if err := os.WriteFile(path, make([]byte, 100), 0644); err != nil {
			t.Fatal(err)
		}
	}

	start := time.Now()
	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)
	duration := time.Since(start)

	// Should find all files
	if files.Load() != 1000 {
		t.Errorf("files scanned = %d; expected 1000", files.Load())
	}

	// Should complete reasonably fast (< 10s)
	if duration > 10*time.Second {
		t.Errorf("scan took too long: %v", duration)
	}

	_ = size
}

func TestEdge_WideDirectory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping wide directory test in short mode")
	}

	dir := t.TempDir()

	// Create 100 subdirectories each with a file
	for i := 0; i < 100; i++ {
		subdir := filepath.Join(dir, fmt.Sprintf("subdir%03d", i))
		if err := os.Mkdir(subdir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(subdir, "file.txt"), make([]byte, 100), 0644); err != nil {
			t.Fatal(err)
		}
	}

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	if files.Load() != 100 {
		t.Errorf("files scanned = %d; expected 100", files.Load())
	}
	_ = size
}

func TestEdge_LargeFile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping large file test in short mode")
	}

	dir := t.TempDir()

	// Create 10MB file using truncate (sparse file)
	largePath := filepath.Join(dir, "large.bin")
	f, err := os.Create(largePath)
	if err != nil {
		t.Fatal(err)
	}
	largeSize := int64(10 * 1024 * 1024) // 10MB
	if err := f.Truncate(largeSize); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Note: sparse files may report 0 blocks
	_ = size
	if files.Load() != 1 {
		t.Errorf("files scanned = %d; expected 1", files.Load())
	}
}

func TestEdge_BrokenSymlink(t *testing.T) {
	dir := t.TempDir()

	// Create symlink to non-existent target
	link := filepath.Join(dir, "broken_link")
	if err := os.Symlink("/nonexistent/path/that/does/not/exist", link); err != nil {
		t.Fatal(err)
	}

	// Create valid file too
	if err := os.WriteFile(filepath.Join(dir, "valid.txt"), make([]byte, 100), 0644); err != nil {
		t.Fatal(err)
	}

	// Should not panic
	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Should at least count the valid file
	if size < 100 {
		t.Errorf("walkSize = %d; expected at least 100", size)
	}
}

func TestEdge_SpecialFiles(t *testing.T) {
	dir := t.TempDir()

	// Create a named pipe (FIFO)
	fifo := filepath.Join(dir, "test_pipe")
	if err := syscall.Mkfifo(fifo, 0644); err != nil {
		t.Skip("cannot create FIFO:", err)
	}

	// Create regular file
	if err := os.WriteFile(filepath.Join(dir, "regular.txt"), make([]byte, 100), 0644); err != nil {
		t.Fatal(err)
	}

	// Should handle special files without blocking
	done := make(chan int64)
	go func() {
		var bytes, files ShardedCounter
		done <- walkSize(dir, false, 0, true, &bytes, &files, 4)
	}()

	select {
	case size := <-done:
		// Should count regular files but skip special files
		if size < 100 {
			t.Errorf("walkSize = %d; expected at least 100", size)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("walkSize blocked on special file")
	}
}

func TestEdge_EmptyFilename(t *testing.T) {
	// Test isHidden with edge cases
	if isHidden("") {
		t.Error("empty string should not be considered hidden")
	}
}

func TestEdge_HardLinks(t *testing.T) {
	dir := t.TempDir()

	// Create original file
	original := filepath.Join(dir, "original.txt")
	if err := os.WriteFile(original, make([]byte, 10000), 0644); err != nil {
		t.Fatal(err)
	}

	// Create hard link
	link := filepath.Join(dir, "hardlink.txt")
	if err := os.Link(original, link); err != nil {
		t.Skip("cannot create hard link:", err)
	}

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// With inode tracking, hardlinks should only be counted once
	// So size should be around 10KB, not 20KB
	if size >= 18000 {
		t.Errorf("walkSize with hardlink = %d; expected < 18000 (hardlinks should be deduped)", size)
	}
}

func TestEdge_ZeroByteFile(t *testing.T) {
	dir := t.TempDir()

	// Create zero-byte file
	if err := os.WriteFile(filepath.Join(dir, "empty.txt"), []byte{}, 0644); err != nil {
		t.Fatal(err)
	}

	var bytes, files ShardedCounter
	size := walkSize(dir, false, 0, true, &bytes, &files, 4)

	// Should count the file even though it's zero bytes
	if files.Load() != 1 {
		t.Errorf("files scanned = %d; expected 1", files.Load())
	}
	_ = size
}

func TestEdge_HiddenDirectory(t *testing.T) {
	dir := t.TempDir()

	// Create hidden directory with files
	hidden := filepath.Join(dir, ".hidden_dir")
	if err := os.Mkdir(hidden, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "file.txt"), make([]byte, 1000), 0644); err != nil {
		t.Fatal(err)
	}

	// Create visible directory with files
	visible := filepath.Join(dir, "visible_dir")
	if err := os.Mkdir(visible, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(visible, "file.txt"), make([]byte, 1000), 0644); err != nil {
		t.Fatal(err)
	}

	// Without hidden files
	var bytesNoHidden, filesNoHidden ShardedCounter
	sizeNoHidden := walkSize(dir, false, 0, false, &bytesNoHidden, &filesNoHidden, 4)

	// With hidden files
	var bytesHidden, filesHidden ShardedCounter
	sizeHidden := walkSize(dir, false, 0, true, &bytesHidden, &filesHidden, 4)

	// Hidden should include more files
	if sizeHidden <= sizeNoHidden {
		t.Errorf("sizeHidden (%d) <= sizeNoHidden (%d); expected hidden to be larger", sizeHidden, sizeNoHidden)
	}
}

func BenchmarkWalkSize_Small(b *testing.B) {
	dir := b.TempDir()
	for i := 0; i < 10; i++ {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("file%d.txt", i)), make([]byte, 1000), 0644)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var bytes, files ShardedCounter
		walkSize(dir, false, 0, true, &bytes, &files, 4)
	}
}

func BenchmarkWalkSize_Medium(b *testing.B) {
	dir := b.TempDir()
	for i := 0; i < 100; i++ {
		subdir := filepath.Join(dir, fmt.Sprintf("dir%d", i))
		os.Mkdir(subdir, 0755)
		for j := 0; j < 10; j++ {
			os.WriteFile(filepath.Join(subdir, fmt.Sprintf("file%d.txt", j)), make([]byte, 1000), 0644)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var bytes, files ShardedCounter
		walkSize(dir, false, 0, true, &bytes, &files, 4)
	}
}

func BenchmarkHumanBytes(b *testing.B) {
	sizes := []int64{0, 1023, 1024, 1048576, 1073741824}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, s := range sizes {
			humanBytes(s)
		}
	}
}
