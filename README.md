# Cache Simulator (COA Fall 2026, project B1)

A cache simulator written in Go, using only the standard library. It reads a trace of
memory addresses and reports hits, misses and the hit rate. It supports direct-mapped,
set-associative and fully associative caches, with LRU or FIFO replacement, and an
optional second level (L1 + L2).

## Run

```
go run . [flags] tracefile        # flags must come before the file
```

| Flag | Meaning | Default |
| --- | --- | --- |
| `-size` | cache size in bytes (power of 2) | 1024 |
| `-block` | block size in bytes (power of 2) | 16 |
| `-assoc` | lines per set: `1` (direct-mapped), `2`, `4`, ... or `full` | 1 |
| `-policy` | `lru` or `fifo` | lru |
| `-v` | verbose: print tag, index, offset and HIT/MISS for every access | off |
| `-sweep` | run many settings, changing one: `size`, `block` or `assoc` | off |
| `-csv` | with `-sweep`: also save the results to this CSV file | none |
| `-l2size` | L2 cache size in bytes (power of 2, at least `-size`); `0` = no L2 | 0 |
| `-l2block` | L2 block size in bytes; `0` = same as `-block` | 0 |
| `-l2assoc` | L2 lines per set: `1`, `2`, `4`, ... or `full` | 1 |

Examples:

```
go run . -size 32 -block 4 -v traces/t1.txt                              # T1, textbook example
go run . -size 64 -block 16 -assoc 2 -v traces/t2.txt                    # T2 with 2-way
go run . -size 32 -block 16 -assoc full -policy fifo -v traces/lru_fifo.txt
```

## Two-level cache (L1 + L2)

With `-l2size`, the normal flags describe L1 and a second, bigger cache sits behind it.
Every address goes to L1 first; only L1 misses are sent to L2, and only L2 misses go to
main memory. Each level splits the address with its own tag / index / offset bits. The
levels are independent (non-inclusive) and both use `-policy`.

The results show L1's stats, L2's **local** stats (out of the accesses that reached L2,
which are only L1's misses) and the **global** miss rate (L2 misses out of all accesses).

```
go run . -size 32 -block 16 -l2size 64 -v traces/l2_conflict.txt  # L2 rescues L1 conflict misses
go run . -size 1024 -l2size 4096 traces/loop.txt                   # L1 75%, global miss rate 6.25%
```

Sweep mode does not support L2.

## Sweeps and graphs

A sweep runs the same trace with many settings and changes only one of them. The other
settings come from the normal flags.

| Sweep | Values tried |
| --- | --- |
| `-sweep size` | cache size 64 B, 128 B, ... 64 KB |
| `-sweep block` | block size 4 B, 8 B, ... 256 B (sizes bigger than the cache are skipped) |
| `-sweep assoc` | 1, 2, 4, ... ways, up to fully associative |

```
go run . -sweep size  -csv results/size.csv  traces/loop.txt        # jumps from 75% to 93.75% at 4 KB
go run . -sweep block -csv results/block.csv traces/loop.txt        # bigger blocks, more spatial locality
go run . -sweep assoc -csv results/assoc.csv traces/two_arrays.txt  # 0% direct-mapped, 75% with 2 ways
```

To draw a graph, open the CSV in Excel or Google Sheets and make a line chart, with the
changed setting (for example `cache_size`) on the x-axis and `hit_rate` on the y-axis.

## Test

```
go test ./...
```

## Trace file format

One hex address per line (`0x58`, `58` and `0X58` all work). Blank lines are skipped
and everything after `#` is a comment.

## Files

| Path | What it does |
| --- | --- |
| `main.go` | reads the flags, runs the trace through the cache, prints the results |
| `sweep.go` | sweep mode: many settings, results table, CSV output |
| `cache/cache.go` | the cache: address split, hit/miss check, LRU/FIFO replacement |
| `cache/twolevel.go` | L1 + L2: two caches, L1 misses go to L2 |
| `trace/trace.go` | reads and checks trace files |
| `traces/` | trace files for the test cases (T1, T2, T3, LRU vs FIFO, empty file, L1 + L2) and the sweeps (`loop.txt`, `two_arrays.txt`) |
| `mars/t3.asm` | MIPS program to check T3 in the MARS Data Cache Simulator |
| `results/` | CSV output of the sweeps, for graphs |
