package cache

import (
	"strings"
	"testing"
)

// TestTwoLevel checks L1 + L2 against hand-worked cases. The patterns give
// HIT (H) or MISS (M) for every access; in the L2 pattern "-" means L1 hit,
// so the access never reached L2.
func TestTwoLevel(t *testing.T) {
	tests := []struct {
		name       string
		l1, l2     Config
		addresses  []uint32
		l1Pattern  string // "" = don't check
		l2Pattern  string // "" = don't check
		l1Hits     uint64
		l2Hits     uint64
		l2Misses   uint64
		globalMiss float64
	}{
		{
			// 0x00 and 0x20 both use L1 set 0, but L2 sets 0 and 2.
			name:      "L2 rescues L1 conflict misses",
			l1:        Config{32, 16, 1, PolicyLRU},
			l2:        Config{64, 16, 1, PolicyLRU},
			addresses: []uint32{0x00, 0x20, 0x00, 0x20, 0x10, 0x14},
			l1Pattern: "MMMMMH",
			l2Pattern: "MMHHM-",
			l1Hits:    1, l2Hits: 2, l2Misses: 3,
			globalMiss: 50,
		},
		{
			// A second pass over the same blocks: L1 is too small, L2 holds all.
			name:      "L1 too small, L2 holds everything",
			l1:        Config{32, 16, 1, PolicyLRU},
			l2:        Config{128, 16, 1, PolicyLRU},
			addresses: []uint32{0x00, 0x10, 0x20, 0x30, 0x00, 0x10, 0x20, 0x30},
			l1Pattern: "MMMMMMMM",
			l2Pattern: "MMMMHHHH",
			l1Hits:    0, l2Hits: 4, l2Misses: 4,
			globalMiss: 50,
		},
		{
			// 4 KB array read 4 times (same as traces/loop.txt).
			// L1 (1 KB) misses once per block on every pass; L2 (4 KB) only on the first.
			name:      "loop: 1 KB L1, 4 KB L2",
			l1:        Config{1024, 16, 1, PolicyLRU},
			l2:        Config{4096, 16, 1, PolicyLRU},
			addresses: repeat(sequentialWords(1024), 4),
			l1Hits:    3072, l2Hits: 768, l2Misses: 256,
			globalMiss: 6.25,
		},
		{
			// L2 with bigger blocks than L1: one L2 block covers two L1 blocks.
			name:      "L2 with bigger blocks",
			l1:        Config{32, 16, 1, PolicyLRU},
			l2:        Config{128, 32, 1, PolicyLRU},
			addresses: []uint32{0x00, 0x10},
			l1Pattern: "MM",
			l2Pattern: "MH",
			l1Hits:    0, l2Hits: 1, l2Misses: 1,
			globalMiss: 50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			levels, err := NewTwoLevel(tt.l1, tt.l2)
			if err != nil {
				t.Fatalf("NewTwoLevel: %v", err)
			}

			l1Pattern, l2Pattern := "", ""
			for _, addr := range tt.addresses {
				r := levels.Access(addr)
				l1Pattern = l1Pattern + letter(r.L1.Hit)
				if r.L2Used {
					l2Pattern = l2Pattern + letter(r.L2.Hit)
				} else {
					l2Pattern = l2Pattern + "-"
				}
			}

			if tt.l1Pattern != "" && l1Pattern != tt.l1Pattern {
				t.Errorf("L1 pattern = %s, want %s", l1Pattern, tt.l1Pattern)
			}
			if tt.l2Pattern != "" && l2Pattern != tt.l2Pattern {
				t.Errorf("L2 pattern = %s, want %s", l2Pattern, tt.l2Pattern)
			}

			l1, l2 := levels.L1.Stats, levels.L2.Stats
			if l1.Hits != tt.l1Hits {
				t.Errorf("L1 hits = %d, want %d", l1.Hits, tt.l1Hits)
			}
			// Every L1 miss, and only those, must reach L2.
			if l2.Accesses != l1.Misses {
				t.Errorf("L2 accesses = %d, want L1 misses = %d", l2.Accesses, l1.Misses)
			}
			if l2.Hits != tt.l2Hits || l2.Misses != tt.l2Misses {
				t.Errorf("L2 hits/misses = %d/%d, want %d/%d", l2.Hits, l2.Misses, tt.l2Hits, tt.l2Misses)
			}
			if got := levels.GlobalMissRate(); got != tt.globalMiss {
				t.Errorf("global miss rate = %.2f, want %.2f", got, tt.globalMiss)
			}
		})
	}
}

// TestTwoLevelEmpty checks that the global miss rate does not divide by zero.
func TestTwoLevelEmpty(t *testing.T) {
	levels, err := NewTwoLevel(Config{32, 16, 1, PolicyLRU}, Config{64, 16, 1, PolicyLRU})
	if err != nil {
		t.Fatalf("NewTwoLevel: %v", err)
	}
	if got := levels.GlobalMissRate(); got != 0 {
		t.Errorf("global miss rate = %.2f, want 0", got)
	}
}

// TestNewTwoLevelErrors checks that bad L1 / L2 settings are refused.
func TestNewTwoLevelErrors(t *testing.T) {
	tests := []struct {
		name   string
		l1, l2 Config
		want   string // the error must contain this text
	}{
		{"L2 smaller than L1", Config{1024, 16, 1, PolicyLRU}, Config{512, 16, 1, PolicyLRU}, "at least as big"},
		{"bad L1", Config{1000, 16, 1, PolicyLRU}, Config{4096, 16, 1, PolicyLRU}, "L1:"},
		{"bad L2", Config{1024, 16, 1, PolicyLRU}, Config{4096, 24, 1, PolicyLRU}, "L2:"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewTwoLevel(tt.l1, tt.l2)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

// letter turns a hit into "H" and a miss into "M".
func letter(hit bool) string {
	if hit {
		return "H"
	}
	return "M"
}

// repeat returns the addresses `times` times in a row.
func repeat(addresses []uint32, times int) []uint32 {
	var all []uint32
	for i := 0; i < times; i++ {
		all = append(all, addresses...)
	}
	return all
}
