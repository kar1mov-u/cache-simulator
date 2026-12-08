// Command cachesim simulates a CPU cache on a trace of memory addresses and
// prints how many accesses were hits and misses.
//
// Usage (flags must come before the trace file):
//
//	go run . [flags] tracefile
//	go run . -size 32 -block 4 -assoc 1 -v traces/t1.txt
//	go run . -sweep size -csv results/size.csv traces/loop.txt
//	go run . -size 1024 -l2size 4096 traces/loop.txt
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"cachesim/cache"
	"cachesim/trace"
)

func main() {
	// 1. Read the settings from the command line.
	var cacheSize int
	var blockSize int
	var assocText string
	var policy string
	var verbose bool
	var sweepKind string
	var csvPath string
	var l2Size int
	var l2Block int
	var l2AssocText string

	flag.IntVar(&cacheSize, "size", 1024, "cache size in bytes (power of 2)")
	flag.IntVar(&blockSize, "block", 16, "block size in bytes (power of 2)")
	flag.StringVar(&assocText, "assoc", "1", `lines per set: 1 (direct-mapped), 2, 4, ... or "full"`)
	flag.StringVar(&policy, "policy", "lru", `replacement policy: "lru" or "fifo"`)
	flag.BoolVar(&verbose, "v", false, "verbose: print the details of every access")
	flag.StringVar(&sweepKind, "sweep", "", `run many settings, changing one: "size", "block" or "assoc"`)
	flag.StringVar(&csvPath, "csv", "", "with -sweep: also save the results to this CSV file")
	flag.IntVar(&l2Size, "l2size", 0, "L2 cache size in bytes (power of 2); 0 = no L2")
	flag.IntVar(&l2Block, "l2block", 0, "L2 block size in bytes (power of 2); 0 = same as -block")
	flag.StringVar(&l2AssocText, "l2assoc", "1", `L2 lines per set: 1, 2, 4, ... or "full"`)
	flag.Usage = printUsage
	flag.Parse()

	if flag.NArg() != 1 {
		printUsage()
		os.Exit(1)
	}
	tracePath := flag.Arg(0)

	if csvPath != "" && sweepKind == "" {
		exitWithError(errors.New("-csv only works together with -sweep"))
	}
	if l2Size != 0 && sweepKind != "" {
		exitWithError(errors.New("-sweep does not support an L2 cache, leave out -l2size"))
	}
	if l2Size < 0 {
		exitWithError(errors.New("L2 cache size must be positive"))
	}

	// 2. Build the cache. cache.New checks that the settings make sense.
	ways, err := parseAssoc(assocText)
	if err != nil {
		exitWithError(err)
	}

	config := cache.Config{
		CacheSize: cacheSize,
		BlockSize: blockSize,
		Ways:      ways,
		Policy:    strings.ToLower(policy),
	}
	c, err := cache.New(config)
	if err != nil {
		exitWithError(err)
	}

	// 3. Read all addresses from the trace file.
	addresses, err := trace.ReadFile(tracePath)
	if err != nil {
		exitWithError(err)
	}

	// 4a. Sweep mode: run the trace with many settings and print a table.
	if sweepKind != "" {
		err = runSweep(strings.ToLower(sweepKind), config, addresses, csvPath)
		if err != nil {
			exitWithError(err)
		}
		return
	}

	// 4b. Two-level mode: L1 + L2.
	if l2Size != 0 {
		l2Ways, err := parseAssoc(l2AssocText)
		if err != nil {
			exitWithError(errors.New("L2: " + err.Error()))
		}
		if l2Block == 0 {
			l2Block = blockSize
		}
		l2Config := cache.Config{
			CacheSize: l2Size,
			BlockSize: l2Block,
			Ways:      l2Ways,
			Policy:    config.Policy,
		}
		levels, err := cache.NewTwoLevel(config, l2Config)
		if err != nil {
			exitWithError(err)
		}
		runTwoLevel(levels, config, l2Config, addresses, verbose)
		return
	}

	// 4c. Normal mode: send every address to the cache, in order, and print the results.
	printConfig("Cache configuration", c, cacheSize, blockSize)

	if verbose {
		printAccessHeader(false)
	}
	for i, addr := range addresses {
		result := c.Access(addr)
		if verbose {
			printAccess(c, i+1, result, "")
		}
	}

	if len(addresses) == 0 {
		fmt.Println()
		fmt.Println("no addresses in trace file, nothing to simulate")
	}
	printStats("Results", c.Stats)
}

// runTwoLevel sends every address through L1 and L2 and prints the results.
// The verbose table shows the address split of L1, plus one extra column
// with what happened in L2 ("-" when L1 hit, so L2 was not asked).
func runTwoLevel(levels *cache.TwoLevel, l1Config cache.Config, l2Config cache.Config,
	addresses []uint32, verbose bool) {

	printConfig("L1 cache configuration", levels.L1, l1Config.CacheSize, l1Config.BlockSize)
	fmt.Println()
	printConfig("L2 cache configuration", levels.L2, l2Config.CacheSize, l2Config.BlockSize)

	if verbose {
		printAccessHeader(true)
	}
	for i, addr := range addresses {
		result := levels.Access(addr)
		if verbose {
			l2Text := "-"
			if result.L2Used {
				l2Text = outcomeText(result.L2)
			}
			printAccess(levels.L1, i+1, result.L1, l2Text)
		}
	}

	if len(addresses) == 0 {
		fmt.Println()
		fmt.Println("no addresses in trace file, nothing to simulate")
	}
	printStats("L1 results", levels.L1.Stats)
	printStats("L2 results (local: only L1 misses reach L2)", levels.L2.Stats)

	fmt.Println()
	fmt.Println("Whole hierarchy")
	fmt.Printf("  Accesses:             %d\n", levels.L1.Stats.Accesses)
	fmt.Printf("  Went to main memory:  %d (missed in L1 and L2)\n", levels.L2.Stats.Misses)
	fmt.Printf("  Global miss rate:     %.2f%%\n", levels.GlobalMissRate())
}

// parseAssoc turns the -assoc text into a number of ways (lines per set).
// "full" means fully associative, which the cache package writes as 0.
func parseAssoc(text string) (int, error) {
	if strings.ToLower(text) == "full" {
		return 0, nil
	}

	ways, err := strconv.Atoi(text)
	if err != nil || ways < 1 {
		return 0, errors.New(`associativity must be a positive number or "full"`)
	}
	return ways, nil
}

// printUsage explains how to run the program.
func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: cachesim [flags] tracefile")
	fmt.Fprintln(os.Stderr, "Flags must come before the trace file.")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "Flags:")
	flag.PrintDefaults()
}

// exitWithError prints the error and stops the program with exit code 1.
func exitWithError(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// printConfig prints the cache settings and how an address is split.
func printConfig(title string, c *cache.Cache, cacheSize int, blockSize int) {
	fmt.Println(title)
	fmt.Printf("  Cache size:     %d bytes\n", cacheSize)
	fmt.Printf("  Block size:     %d bytes\n", blockSize)
	fmt.Printf("  Mapping:        %s\n", mappingName(c))
	fmt.Printf("  Sets:           %d\n", c.NumSets)
	fmt.Printf("  Lines per set:  %d\n", c.Ways)
	fmt.Printf("  Address split:  %d tag bits | %d index bits | %d offset bits\n",
		c.TagBits, c.IndexBits, c.OffsetBits)
	fmt.Printf("  Policy:         %s\n", strings.ToUpper(c.Policy))
}

// mappingName returns a readable name for the mapping type of the cache.
func mappingName(c *cache.Cache) string {
	if c.Ways == 1 {
		return "direct-mapped"
	}
	if c.NumSets == 1 {
		return fmt.Sprintf("fully associative (%d ways)", c.Ways)
	}
	return fmt.Sprintf("%d-way set-associative", c.Ways)
}

// printAccessHeader prints the column titles for the verbose table.
// With twoLevel, the Result column is L1's and an extra L2 column is added.
func printAccessHeader(twoLevel bool) {
	fmt.Println()
	if twoLevel {
		fmt.Printf("%5s  %-10s  %-10s  %5s  %6s  %-26s  %-26s  %s\n",
			"#", "Address", "L1 Tag", "Index", "Offset", "L1 result", "L2 result", "L1 binary (tag | index | offset)")
		return
	}
	fmt.Printf("%5s  %-10s  %-10s  %5s  %6s  %-26s  %s\n",
		"#", "Address", "Tag", "Index", "Offset", "Result", "Binary (tag | index | offset)")
}

// printAccess prints one row of the verbose table: the address, its fields,
// and whether it was a HIT or a MISS. l2Text is the L2 column; it is ""
// when there is no L2, and then the column is left out.
func printAccess(c *cache.Cache, number int, r cache.Result, l2Text string) {
	outcome := outcomeText(r)

	binary := toBinary(r.Tag, c.TagBits) + " | " +
		toBinary(r.Index, c.IndexBits) + " | " +
		toBinary(r.Offset, c.OffsetBits)

	tagText := fmt.Sprintf("0x%X", r.Tag)

	if l2Text != "" {
		fmt.Printf("%5d  0x%08X  %-10s  %5d  %6d  %-26s  %-26s  %s\n",
			number, r.Address, tagText, r.Index, r.Offset, outcome, l2Text, binary)
		return
	}
	fmt.Printf("%5d  0x%08X  %-10s  %5d  %6d  %-26s  %s\n",
		number, r.Address, tagText, r.Index, r.Offset, outcome, binary)
}

// outcomeText returns "HIT", "MISS" or "MISS (evict tag 0x..)" for one access.
func outcomeText(r cache.Result) string {
	if r.Hit {
		return "HIT"
	}
	if r.Evicted {
		return fmt.Sprintf("MISS (evict tag 0x%X)", r.EvictedTag)
	}
	return "MISS"
}

// toBinary writes the lowest `width` bits of value as 0s and 1s,
// for example toBinary(6, 3) = "110". A field with 0 bits is shown as "-".
func toBinary(value uint32, width uint) string {
	if width == 0 {
		return "-"
	}

	text := ""
	// Go from the highest bit down to bit 0.
	for i := int(width) - 1; i >= 0; i-- {
		bit := (value >> i) & 1
		if bit == 1 {
			text = text + "1"
		} else {
			text = text + "0"
		}
	}
	return text
}

// printStats prints the final totals of the simulation.
func printStats(title string, s cache.Stats) {
	fmt.Println()
	fmt.Println(title)
	fmt.Printf("  Accesses:   %d\n", s.Accesses)
	fmt.Printf("  Hits:       %d\n", s.Hits)
	fmt.Printf("  Misses:     %d\n", s.Misses)
	fmt.Printf("  Evictions:  %d\n", s.Evictions)
	fmt.Printf("  Hit rate:   %.2f%%\n", s.HitRate())
	fmt.Printf("  Miss rate:  %.2f%%\n", s.MissRate())
}
