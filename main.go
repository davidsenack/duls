package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	_ "unsafe" // for go:linkname
)

// Item represents a file or directory with its computed size.
type Item struct {
	Name  string
	Path  string
	IsDir bool
	Size  int64
}

// ShardedCounter reduces atomic contention by distributing updates across shards.
// Each shard is padded to a cache line to prevent false sharing.
type ShardedCounter struct {
	shards [16]struct {
		value int64
		_     [56]byte // padding to 64 bytes (cache line size)
	}
}

func (sc *ShardedCounter) Add(delta int64) {
	// Use goroutine-local hint for shard selection
	shard := runtime_procPin() % 16
	runtime_procUnpin()
	atomic.AddInt64(&sc.shards[shard].value, delta)
}

func (sc *ShardedCounter) Load() int64 {
	var total int64
	for i := range sc.shards {
		total += atomic.LoadInt64(&sc.shards[i].value)
	}
	return total
}

//go:linkname runtime_procPin runtime.procPin
func runtime_procPin() int

//go:linkname runtime_procUnpin runtime.procUnpin
func runtime_procUnpin()

// InodeTracker tracks seen inodes to avoid double-counting hardlinks.
// Uses sharding to reduce lock contention.
type InodeTracker struct {
	shards [64]sync.Map
}

func (it *InodeTracker) Seen(dev, ino uint64) bool {
	key := (dev << 32) | (ino & 0xFFFFFFFF)
	shard := &it.shards[key%64]
	_, loaded := shard.LoadOrStore(key, struct{}{})
	return loaded
}

// pathPool reduces allocations for path building
var pathPool = sync.Pool{
	New: func() interface{} {
		b := make([]byte, 0, 4096)
		return &b
	},
}

func getPathBuf() *[]byte {
	return pathPool.Get().(*[]byte)
}

func putPathBuf(b *[]byte) {
	*b = (*b)[:0]
	pathPool.Put(b)
}

func joinPath(dir, name string) string {
	buf := getPathBuf()
	defer putPathBuf(buf)
	*buf = append(*buf, dir...)
	*buf = append(*buf, '/')
	*buf = append(*buf, name...)
	return string(*buf)
}

func humanBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%dB", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func isHidden(name string) bool {
	return len(name) > 0 && name[0] == '.'
}

// devID returns the device ID for a path using syscall.Stat.
func devID(path string) (uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Dev), nil
}

// walkConfig holds configuration for directory walking.
type walkConfig struct {
	xdev       bool
	rootDev    uint64
	inodes     *InodeTracker
	showHidden bool
	sem        chan struct{} // semaphore for bounded parallelism
	bytes      *ShardedCounter
	files      *ShardedCounter
}

// walkSizeParallel recursively calculates directory size with parallelism.
// It spawns goroutines for subdirectories at shallow depths and processes
// sequentially at deeper levels to avoid goroutine explosion.
func walkSizeParallel(root string, cfg *walkConfig, depth int) int64 {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}

	var total atomic.Int64
	var wg sync.WaitGroup

	for _, entry := range entries {
		name := entry.Name()

		// Skip hidden files if not showing all
		if !cfg.showHidden && isHidden(name) {
			continue
		}

		fullPath := joinPath(root, name)

		// Get file info - this is the only stat call we need
		info, err := entry.Info()
		if err != nil {
			continue
		}

		// Extract syscall.Stat_t from info.Sys() to avoid double-stat
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			continue
		}

		// Check filesystem boundary
		if cfg.xdev && uint64(stat.Dev) != cfg.rootDev {
			continue
		}

		mode := info.Mode()

		// Skip special files (devices, sockets, pipes)
		if mode&(os.ModeDevice|os.ModeSocket|os.ModeNamedPipe|os.ModeCharDevice) != 0 {
			continue
		}

		// Skip symlinks to avoid cycles and double-counting
		if mode&os.ModeSymlink != 0 {
			continue
		}

		if entry.IsDir() {
			// Only parallelize at top level to avoid semaphore deadlock
			if depth == 0 {
				wg.Add(1)
				go func(p string) {
					defer wg.Done()
					// Acquire semaphore slot
					cfg.sem <- struct{}{}
					size := walkSizeParallel(p, cfg, depth+1)
					<-cfg.sem

					total.Add(size)
				}(fullPath)
			} else {
				total.Add(walkSizeParallel(fullPath, cfg, depth+1))
			}
		} else if mode.IsRegular() {
			// Track inodes to avoid double-counting hardlinks
			if cfg.inodes.Seen(uint64(stat.Dev), stat.Ino) {
				continue
			}

			// Use actual disk blocks for accurate size (handles sparse files)
			sz := stat.Blocks * 512
			total.Add(sz)
			cfg.bytes.Add(sz)
			cfg.files.Add(1)
		}
	}

	wg.Wait()
	return total.Load()
}

// walkSize is the entry point for size calculation, setting up the parallel walker.
func walkSize(root string, xdev bool, rootDev uint64, showHidden bool, bytes, files *ShardedCounter, workers int) int64 {
	cfg := &walkConfig{
		xdev:       xdev,
		rootDev:    rootDev,
		inodes:     &InodeTracker{},
		showHidden: showHidden,
		sem:        make(chan struct{}, workers),
		bytes:      bytes,
		files:      files,
	}
	return walkSizeParallel(root, cfg, 0)
}

func main() {
	var (
		n        = flag.Int("n", 0, "show top N entries (0 = all)")
		all      = flag.Bool("a", false, "include hidden entries")
		xdev     = flag.Bool("xdev", true, "don't cross filesystem boundaries")
		workers  = flag.Int("j", runtime.NumCPU(), "number of worker goroutines")
		progress = flag.Bool("p", true, "show progress to stderr")
	)
	flag.Parse()

	dir := "."
	if flag.NArg() >= 1 {
		dir = flag.Arg(0)
	}

	// Validate directory exists
	info, err := os.Stat(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "error: %s is not a directory\n", dir)
		os.Exit(1)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read dir: %v\n", err)
		os.Exit(1)
	}

	rootDev := uint64(0)
	if *xdev {
		d, err := devID(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not get device ID, disabling -xdev: %v\n", err)
			*xdev = false
		} else {
			rootDev = d
		}
	}

	// Filter entries and build initial items list
	items := make([]Item, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if !*all && isHidden(name) {
			continue
		}
		items = append(items, Item{
			Name:  name,
			Path:  filepath.Join(dir, name),
			IsDir: e.IsDir(),
		})
	}

	var bytesScanned ShardedCounter
	var filesScanned ShardedCounter

	// Progress ticker
	doneProg := make(chan struct{})
	if *progress {
		go func() {
			t := time.NewTicker(200 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-t.C:
					fmt.Fprintf(os.Stderr, "\r\033[Kscanned %s in %d files...",
						humanBytes(bytesScanned.Load()),
						filesScanned.Load(),
					)
				case <-doneProg:
					fmt.Fprintf(os.Stderr, "\r\033[K") // clear line
					return
				}
			}
		}()
	}

	// Worker pool: compute sizes concurrently
	type job struct{ idx int }
	jobs := make(chan job, len(items))
	var wg sync.WaitGroup

	numWorkers := *workers
	if numWorkers < 1 {
		numWorkers = 1
	}
	if numWorkers > len(items) && len(items) > 0 {
		numWorkers = len(items)
	}

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				it := &items[j.idx]
				if it.IsDir {
					sz := walkSize(it.Path, *xdev, rootDev, *all, &bytesScanned, &filesScanned, *workers)
					it.Size = sz
				} else {
					fi, err := os.Lstat(it.Path)
					if err == nil && fi.Mode().IsRegular() {
						if stat, ok := fi.Sys().(*syscall.Stat_t); ok {
							it.Size = stat.Blocks * 512
							bytesScanned.Add(it.Size)
							filesScanned.Add(1)
						}
					}
				}
			}
		}()
	}

	for i := range items {
		jobs <- job{idx: i}
	}
	close(jobs)
	wg.Wait()

	if *progress {
		close(doneProg)
		// Small delay to ensure progress goroutine clears line
		time.Sleep(10 * time.Millisecond)
	}

	// Sort by size descending
	sort.Slice(items, func(i, j int) bool {
		return items[i].Size > items[j].Size
	})

	if *n > 0 && *n < len(items) {
		items = items[:*n]
	}

	// Calculate max width for alignment
	maxWidth := 0
	for _, it := range items {
		w := len(humanBytes(it.Size))
		if w > maxWidth {
			maxWidth = w
		}
	}

	var total int64
	for _, it := range items {
		kind := "F"
		if it.IsDir {
			kind = "D"
		}
		fmt.Printf("%*s  %s  %s\n", maxWidth, humanBytes(it.Size), kind, it.Name)
		total += it.Size
	}
	fmt.Printf("%*s     %s\n", maxWidth, humanBytes(total), "TOTAL")
}
