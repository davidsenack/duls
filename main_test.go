package main

import (
	"math"
	"os"
	"testing"
)

func TestHumanBytes_Zero(t *testing.T) {
	result := humanBytes(0)
	if result != "0B" {
		t.Errorf("humanBytes(0) = %q; want %q", result, "0B")
	}
}

func TestHumanBytes_Bytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{1, "1B"},
		{512, "512B"},
		{1023, "1023B"},
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := humanBytes(tt.input)
			if result != tt.expected {
				t.Errorf("humanBytes(%d) = %q; want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHumanBytes_Kilobytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{1024, "1.0KiB"},
		{1536, "1.5KiB"},
		{10240, "10.0KiB"},
		{1048575, "1024.0KiB"}, // just under 1 MiB
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := humanBytes(tt.input)
			if result != tt.expected {
				t.Errorf("humanBytes(%d) = %q; want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHumanBytes_Megabytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{1048576, "1.0MiB"},
		{1572864, "1.5MiB"},
		{10485760, "10.0MiB"},
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := humanBytes(tt.input)
			if result != tt.expected {
				t.Errorf("humanBytes(%d) = %q; want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHumanBytes_Gigabytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{1073741824, "1.0GiB"},
		{1610612736, "1.5GiB"},
		{10737418240, "10.0GiB"},
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := humanBytes(tt.input)
			if result != tt.expected {
				t.Errorf("humanBytes(%d) = %q; want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHumanBytes_Terabytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{1099511627776, "1.0TiB"},
		{2199023255552, "2.0TiB"},
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := humanBytes(tt.input)
			if result != tt.expected {
				t.Errorf("humanBytes(%d) = %q; want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHumanBytes_MaxInt64(t *testing.T) {
	// Should not panic
	result := humanBytes(math.MaxInt64)
	if result == "" {
		t.Error("expected non-empty result for MaxInt64")
	}
}

func TestIsHidden_HiddenFiles(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{".hidden", true},
		{".config", true},
		{".gitignore", true},
		{"..secret", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isHidden(tt.name)
			if result != tt.expected {
				t.Errorf("isHidden(%q) = %v; want %v", tt.name, result, tt.expected)
			}
		})
	}
}

func TestIsHidden_VisibleFiles(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{"file.txt", false},
		{"README.md", false},
		{"main.go", false},
		{"a.hidden.file", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isHidden(tt.name)
			if result != tt.expected {
				t.Errorf("isHidden(%q) = %v; want %v", tt.name, result, tt.expected)
			}
		})
	}
}

func TestIsHidden_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"empty string", "", false},
		{"single dot", ".", true},
		{"double dot", "..", true},
		{"space prefix", " .hidden", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isHidden(tt.input)
			if result != tt.expected {
				t.Errorf("isHidden(%q) = %v; want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDevID_ValidPath(t *testing.T) {
	dir := t.TempDir()

	dev, err := devID(dir)
	if err != nil {
		t.Fatalf("devID(%q) failed: %v", dir, err)
	}
	if dev == 0 {
		t.Error("expected non-zero device ID for valid path")
	}
}

func TestDevID_SameFilesystem(t *testing.T) {
	dir := t.TempDir()

	dev1, err := devID(dir)
	if err != nil {
		t.Fatal(err)
	}

	subdir := dir + "/subdir"
	if err := os.MkdirAll(subdir, 0755); err != nil {
		t.Fatal(err)
	}

	dev2, err := devID(subdir)
	if err != nil {
		t.Fatal(err)
	}

	if dev1 != dev2 {
		t.Errorf("expected same device ID for paths on same filesystem: %d vs %d", dev1, dev2)
	}
}

func TestDevID_NonExistentPath(t *testing.T) {
	_, err := devID("/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Error("expected error for non-existent path")
	}
}

func TestJoinPath(t *testing.T) {
	tests := []struct {
		dir      string
		name     string
		expected string
	}{
		{"/home/user", "file.txt", "/home/user/file.txt"},
		{"/tmp", "dir", "/tmp/dir"},
		{".", "file", "./file"},
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := joinPath(tt.dir, tt.name)
			if result != tt.expected {
				t.Errorf("joinPath(%q, %q) = %q; want %q", tt.dir, tt.name, result, tt.expected)
			}
		})
	}
}

func TestInodeTracker_Seen(t *testing.T) {
	tracker := &InodeTracker{}

	// First time seeing an inode should return false
	if tracker.Seen(1, 100) {
		t.Error("first call to Seen should return false")
	}

	// Second time should return true
	if !tracker.Seen(1, 100) {
		t.Error("second call to Seen with same inode should return true")
	}

	// Different inode should return false
	if tracker.Seen(1, 200) {
		t.Error("different inode should return false")
	}

	// Different device but same inode should return false
	if tracker.Seen(2, 100) {
		t.Error("same inode on different device should return false")
	}
}

func TestShardedCounter(t *testing.T) {
	var counter ShardedCounter

	if counter.Load() != 0 {
		t.Error("initial value should be 0")
	}

	counter.Add(100)
	if counter.Load() != 100 {
		t.Errorf("after Add(100), Load() = %d; want 100", counter.Load())
	}

	counter.Add(50)
	if counter.Load() != 150 {
		t.Errorf("after Add(50), Load() = %d; want 150", counter.Load())
	}
}

func TestShardedCounter_Concurrent(t *testing.T) {
	var counter ShardedCounter
	const numGoroutines = 100
	const numIncrements = 1000

	done := make(chan struct{})
	for i := 0; i < numGoroutines; i++ {
		go func() {
			for j := 0; j < numIncrements; j++ {
				counter.Add(1)
			}
			done <- struct{}{}
		}()
	}

	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	expected := int64(numGoroutines * numIncrements)
	if counter.Load() != expected {
		t.Errorf("concurrent counter = %d; want %d", counter.Load(), expected)
	}
}
