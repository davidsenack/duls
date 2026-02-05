# duls

A fast, parallel disk usage analyzer for Unix-like systems.

## Features

- **Parallel scanning** - Uses multiple goroutines with work-stealing for efficient traversal
- **Accurate disk usage** - Reports actual disk blocks used, not logical file sizes
- **Hardlink deduplication** - Tracks inodes to avoid double-counting hardlinked files
- **Filesystem boundaries** - Optionally stays within a single filesystem (`-xdev`)
- **Progress reporting** - Live progress updates during scanning
- **Human-readable output** - Sizes displayed in KiB, MiB, GiB, etc.

## Installation

```bash
go install github.com/davidsenack/duls@latest
```

Or build from source:

```bash
git clone https://github.com/davidsenack/duls
cd duls
go build -o duls .
```

## Usage

```bash
duls [flags] [directory]
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-n` | 0 | Show top N entries (0 = all) |
| `-a` | false | Include hidden files and directories |
| `-xdev` | true | Don't cross filesystem boundaries |
| `-j` | NumCPU | Number of worker goroutines |
| `-p` | true | Show progress to stderr |

### Examples

Show top 10 largest items in current directory:
```bash
duls -n 10
```

Show all items including hidden files:
```bash
duls -a
```

Scan a specific directory:
```bash
duls /var/log
```

Scan across filesystem boundaries:
```bash
duls -xdev=false /
```

Use more parallelism:
```bash
duls -j 16 /home
```

Quiet mode (no progress):
```bash
duls -p=false /usr
```

## Output Format

```
   SIZE  TYPE  NAME
```

- **SIZE**: Human-readable size (e.g., `1.5GiB`)
- **TYPE**: `D` for directory, `F` for file
- **NAME**: Entry name

Example output:
```
  2.4GiB  D  node_modules
512.0MiB  D  .git
 45.2MiB  F  database.db
  4.0KiB  F  README.md
```

## Performance

duls achieves high performance through several optimizations:

1. **Single stat call per file** - Extracts device ID, inode, and size from a single `Info()` call
2. **Parallel directory traversal** - Spawns goroutines for subdirectories at shallow depths
3. **Work-stealing parallelism** - Bounded concurrency with semaphore prevents goroutine explosion
4. **Sharded atomic counters** - Reduces lock contention on progress counters
5. **Inode tracking** - Uses sharded sync.Map for efficient hardlink deduplication
6. **Path buffer pooling** - Reduces allocations via sync.Pool

## Comparison with du

| Feature | duls | du |
|---------|------|-----|
| Parallel scanning | Yes | No |
| Hardlink deduplication | Yes | With `-l` |
| Progress reporting | Yes | No |
| Sorted output | Yes | No |
| Top N filtering | Yes | With `sort \| head` |

## Platform Support

Currently optimized for macOS and Linux. Uses `syscall.Stat_t` for:
- Device ID (for `-xdev`)
- Inode number (for hardlink tracking)
- Block count (for actual disk usage)

## License

MIT
