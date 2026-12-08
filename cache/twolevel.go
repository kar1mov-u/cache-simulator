package cache

import "errors"

// TwoLevel is an L1 cache backed by a bigger L2 cache.
//
// Every address goes to L1 first. Only the addresses that MISS in L1 are sent
// on to L2. If L2 also misses, the block comes from main memory.
//
// Both levels are ordinary Cache values, so they each split the address with
// their own tag / index / offset bits and choose victims with their own
// policy. The two levels are independent (non-inclusive): when L1 evicts a
// block, L2 is not told, and when L2 evicts a block, L1 may still hold it.
type TwoLevel struct {
	L1 *Cache
	L2 *Cache
}

// TwoLevelResult describes what happened at both levels during one access.
type TwoLevelResult struct {
	L1     Result // what happened in L1
	L2     Result // what happened in L2 (only filled in if L2Used)
	L2Used bool   // true if L1 missed, so the access went on to L2
}

// NewTwoLevel builds an empty L1 and L2.
// L2 must be at least as big as L1, otherwise it could not help.
func NewTwoLevel(l1Config Config, l2Config Config) (*TwoLevel, error) {
	if l2Config.CacheSize < l1Config.CacheSize {
		return nil, errors.New("L2 cache must be at least as big as L1")
	}

	l1, err := New(l1Config)
	if err != nil {
		return nil, errors.New("L1: " + err.Error())
	}
	l2, err := New(l2Config)
	if err != nil {
		return nil, errors.New("L2: " + err.Error())
	}
	return &TwoLevel{L1: l1, L2: l2}, nil
}

// Access simulates the CPU reading one address through both levels.
func (t *TwoLevel) Access(addr uint32) TwoLevelResult {
	// 1. Try L1. On a miss, L1.Access already loads the block into L1.
	result := TwoLevelResult{L1: t.L1.Access(addr)}
	if result.L1.Hit {
		return result
	}

	// 2. L1 missed, so ask L2. On a miss, L2 loads the block from memory.
	result.L2 = t.L2.Access(addr)
	result.L2Used = true
	return result
}

// GlobalMissRate returns the share of ALL accesses that missed in both L1
// and L2 and had to go to main memory, as a percentage (0 to 100).
//
// L2's own MissRate is the "local" miss rate: misses ÷ the accesses that
// reached L2, which are only L1's misses.
func (t *TwoLevel) GlobalMissRate() float64 {
	if t.L1.Stats.Accesses == 0 {
		return 0
	}
	return float64(t.L2.Stats.Misses) / float64(t.L1.Stats.Accesses) * 100
}
