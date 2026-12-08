package main

import (
	"testing"

	"cachesim/cache"
	"cachesim/trace"
)

// TestTraceFiles runs the real files in traces/ through the cache, the same
// way main does, so we know the trace files themselves are correct.
func TestTraceFiles(t *testing.T) {
	tests := []struct {
		file   string
		cfg    cache.Config
		hits   uint64
		misses uint64
	}{
		{"traces/t1.txt", cache.Config{CacheSize: 32, BlockSize: 4, Ways: 1, Policy: cache.PolicyLRU}, 3, 5},
		{"traces/t2.txt", cache.Config{CacheSize: 64, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU}, 0, 4},
		{"traces/t3.txt", cache.Config{CacheSize: 1024, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU}, 192, 64},
		{"traces/lru_fifo.txt", cache.Config{CacheSize: 32, BlockSize: 16, Ways: 0, Policy: cache.PolicyLRU}, 2, 3},
		{"traces/lru_fifo.txt", cache.Config{CacheSize: 32, BlockSize: 16, Ways: 0, Policy: cache.PolicyFIFO}, 1, 4},
		{"traces/full_eviction.txt", cache.Config{CacheSize: 64, BlockSize: 16, Ways: 0, Policy: cache.PolicyLRU}, 0, 6},
		{"traces/empty.txt", cache.Config{CacheSize: 1024, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.file+" "+tt.cfg.Policy, func(t *testing.T) {
			addresses, err := trace.ReadFile(tt.file)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			c, err := cache.New(tt.cfg)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			for _, addr := range addresses {
				c.Access(addr)
			}
			if c.Stats.Hits != tt.hits || c.Stats.Misses != tt.misses {
				t.Errorf("hits/misses = %d/%d, want %d/%d", c.Stats.Hits, c.Stats.Misses, tt.hits, tt.misses)
			}
		})
	}
}

// TestL2TraceFile runs traces/l2_conflict.txt through L1 + L2.
func TestL2TraceFile(t *testing.T) {
	addresses, err := trace.ReadFile("traces/l2_conflict.txt")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	levels, err := cache.NewTwoLevel(
		cache.Config{CacheSize: 32, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU},
		cache.Config{CacheSize: 64, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU},
	)
	if err != nil {
		t.Fatalf("NewTwoLevel: %v", err)
	}
	for _, addr := range addresses {
		levels.Access(addr)
	}
	l1, l2 := levels.L1.Stats, levels.L2.Stats
	if l1.Hits != 1 || l1.Misses != 5 || l2.Hits != 2 || l2.Misses != 3 {
		t.Errorf("L1 %d/%d, L2 %d/%d hits/misses; want L1 1/5, L2 2/3", l1.Hits, l1.Misses, l2.Hits, l2.Misses)
	}
}

// TestParseAssoc checks the -assoc flag values.
func TestParseAssoc(t *testing.T) {
	tests := []struct {
		text    string
		ways    int
		wantErr bool
	}{
		{"1", 1, false},
		{"4", 4, false},
		{"full", 0, false},
		{"FULL", 0, false},
		{"0", 0, true},
		{"-2", 0, true},
		{"two", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			ways, err := parseAssoc(tt.text)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseAssoc(%q) gave no error", tt.text)
				}
				return
			}
			if err != nil || ways != tt.ways {
				t.Errorf("parseAssoc(%q) = %d, %v; want %d, nil", tt.text, ways, err, tt.ways)
			}
		})
	}
}

// TestToBinary checks the binary text used in verbose mode.
func TestToBinary(t *testing.T) {
	tests := []struct {
		value uint32
		width uint
		want  string
	}{
		{6, 3, "110"},
		{2, 5, "00010"},
		{0, 2, "00"},
		{5, 0, "-"},
	}

	for _, tt := range tests {
		got := toBinary(tt.value, tt.width)
		if got != tt.want {
			t.Errorf("toBinary(%d, %d) = %q, want %q", tt.value, tt.width, got, tt.want)
		}
	}
}
