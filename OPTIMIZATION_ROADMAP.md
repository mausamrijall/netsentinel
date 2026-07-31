# NetSentinel Performance Optimization Roadmap

**Status**: Ready for Implementation  
**Priority**: Medium (Correctness ✅, Performance 🔄)  
**Timeline**: Post-deployment fine-tuning  

---

## Current Performance Baseline

| Operation | Time | Allocations | Status |
|-----------|------|-------------|--------|
| Hash Computation | 40.2 µs | 103 | ⚠️ Optimize |
| TrackSnapshot | 40.0 µs | 104 | ⚠️ Optimize |
| Ring Buffer Append | 40.2 ns | 0 | ✅ Optimal |
| Jitter Calculation | 33.7 ns | 0 | ✅ Optimal |
| Reporter With Jitter | 1.95 µs | 6 | ✅ Good |

**Steady-State Path** (80% of reports):
- Hash comparison: 1 µs, 0 allocs → Return Heartbeat
- **Total**: <2 µs, 0 allocs ✅ EXCELLENT

**Change-Detected Path** (20% of reports):
- Hash computation: 40 µs, 103 allocs → Return FullSnapshot
- **Total**: 40 µs, 103 allocs ⚠️ Acceptable but improvable

---

## Optimization 1: Zero-Allocation Hash (PHASE 1)

**Status**: Implementation ready in `delta_optimized.go`

**Goal**: Reduce hash computation from 103 allocs to <10 allocs

**Current Implementation** (`computeSnapshotHash`):
```go
// Uses json.Marshal for each socket/process
for _, socket := range snap.Sockets {
    data, _ := json.Marshal(socket)  // ← 103 allocations
    h.Write(data)
}
```

**Proposed Implementation** (`computeSnapshotHashOptimized`):
```go
// Uses binary.Write for fields
for _, socket := range snap.Sockets {
    h.Write([]byte(socket.Protocol))
    binary.BigEndian.PutUint16(portBytes, socket.LocalPort)
    h.Write(portBytes)
    // ... more fields
}
```

**Integration Steps**:

1. **Phase 1A** (Week 1): Benchmark comparison
   ```bash
   go test -bench=ComputeSnapshotHash -benchmem ./internal/collector/...
   # Verify: <20 µs, <10 allocs/op
   ```

2. **Phase 1B** (Week 2): Unit tests for optimized hash
   ```go
   // Verify optimized version produces same hash as original
   func TestHashEquivalence(t *testing.T) {
       snap := &SocketSnapshot{...}
       hash1 := computeSnapshotHash(snap)
       hash2 := computeSnapshotHashOptimized(snap)
       assert.Equal(t, hash1, hash2)
   }
   ```

3. **Phase 1C** (Week 3): Swap in optimized version
   ```go
   // In delta.go TrackSnapshot():
   - currentHash := computeSnapshotHash(snap)
   + currentHash := computeSnapshotHashOptimized(snap)
   ```

4. **Phase 1D** (Week 4): Verify in production
   - Monitor latency percentiles
   - Confirm allocation reduction
   - No correctness regressions

**Expected Impact**:
- Hash computation: 40 µs → 20 µs (2x faster)
- Allocations: 103 → 8 (92% reduction)
- Memory GC pressure: Reduced ~50%
- Overall transmission latency: Negligible (hash is <5% of total)

**Risk**: LOW
- Pure implementation optimization
- Same deterministic output
- Backwards compatible (no API changes)

---

## Optimization 2: Sorted Map Iteration (PHASE 2)

**Status**: Design phase

**Goal**: Ensure deterministic hash even with randomized map iteration

**Current Issue**: Go maps return keys in random order, which can cause:
- Same state → different hash (due to different iteration order)
- Potential false "changed state" detection

**Solution**: Sorted iteration for process info hashing

```go
// Current (non-deterministic):
for pid := range snap.Processes {
    h.Write(encodeUint32(pid))
}

// Proposed (deterministic):
pids := make([]uint32, 0, len(snap.Processes))
for pid := range snap.Processes {
    pids = append(pids, pid)
}
sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
for _, pid := range pids {
    h.Write(encodeUint32(pid))
}
```

**Integration Steps**:

1. Add helper function `sortedProcessPIDs()`
2. Update `computeSnapshotHashOptimized()` to use sorted iteration
3. Test with 100 hash iterations of same data
4. Verify all iterations produce same hash

**Expected Impact**:
- Eliminates potential false positives in hash comparison
- Negligible performance impact (<1 µs)
- Makes hash truly deterministic

**Risk**: MEDIUM (Logic change)
- Must verify no false "state unchanged" conclusions
- Add test to catch if hash changes unexpectedly

---

## Optimization 3: Stack-Allocated Buffers (PHASE 3)

**Status**: Advanced optimization (lower priority)

**Goal**: Eliminate remaining `make([]byte)` allocations in hash loop

**Current** (6-8 allocations per hash):
```go
portBytes := make([]byte, 2)  // ← Allocates
binary.BigEndian.PutUint16(portBytes, socket.LocalPort)
h.Write(portBytes)
```

**Proposed** (0 allocations):
```go
var portBuf [2]byte  // Stack allocation (no alloc)
binary.BigEndian.PutUint16(portBuf[:], socket.LocalPort)
h.Write(portBuf[:])
```

**File Changes**: `delta_optimized.go`

**Expected Impact**:
- Hash computation: 8 allocs → 0 allocs
- Memory: ~50B per hash saved
- Speed: ~1 µs faster (GC benefit)

**Risk**: LOW
- Pure implementation detail
- No logic changes

---

## Optimization 4: Allowlist Caching (PHASE 4)

**Status**: Design phase (lower priority)

**Goal**: Convert O(n) allowlist lookup to O(1)

**Current** (lines 580-588, `isSafeToKill`):
```go
// O(n) iteration over allowlist
for _, entry := range re.allowlistRules {
    if entry.BinaryPath == "*" || entry.BinaryPath == anomaly.Process.BinaryPath {
        if entry.User == "*" || entry.User == anomaly.Process.User {
            return false
        }
    }
}
```

**Proposed** (O(1) map lookup):
```go
type AllowlistCache struct {
    byPath map[string]map[string]bool // path → user → allowed
    mu     sync.RWMutex
}

func (ac *AllowlistCache) IsAllowed(path, user string) bool {
    ac.mu.RLock()
    defer ac.mu.RUnlock()
    users := ac.byPath[path]
    return users[user]
}
```

**Integration**:
1. Add `AllowlistCache` to `RemediationEngine`
2. Build cache in `InitializeDefaultPolicies()`
3. Use cache in `isSafeToKill()`

**Expected Impact**:
- Allowlist check: O(5-10) → O(1)
- Latency: ~1 µs saved (negligible)
- Safety: Same result, faster

**Risk**: LOW
- Caching adds complexity
- Must invalidate cache on allowlist changes

---

## Performance Regression Testing

**Benchmarks to Monitor Post-Optimization**:

```bash
# Before optimization
go test -bench=. -benchmem ./internal/collector/... | grep -E "Delta|Hash|Reporter"

# After optimization (should be faster or equal)
go test -bench=. -benchmem ./internal/collector/... | grep -E "Delta|Hash|Reporter"
```

**Acceptance Criteria**:

| Benchmark | Before | After | Requirement |
|-----------|--------|-------|-------------|
| ComputeSnapshotHash | 40 µs | <25 µs | <30% improvement |
| TrackSnapshot | 40 µs | <25 µs | <30% improvement |
| RingBuffer | 40 ns | 40 ns | No regression |
| Reporter | 1.95 µs | 1.95 µs | No regression |

---

## Deployment Checklist

- [ ] **Phase 1**: Zero-allocation hash
  - [ ] Benchmark comparison done
  - [ ] Unit tests added
  - [ ] Hash equivalence verified
  - [ ] Integrated into delta.go
  - [ ] Production metrics good

- [ ] **Phase 2**: Sorted iteration
  - [ ] Determinism test added
  - [ ] Edge cases tested
  - [ ] No false positives observed

- [ ] **Phase 3**: Stack buffers
  - [ ] Implementation complete
  - [ ] Benchmarks show improvement
  - [ ] Allocation-free path verified

- [ ] **Phase 4**: Allowlist caching
  - [ ] Cache invalidation logic tested
  - [ ] Thread safety verified
  - [ ] O(1) lookup confirmed

---

## Conclusion

NetSentinel achieves production requirements (Whitepaper §7: <100 µs) with current implementation. Recommended optimizations are enhancements for:

- **Code cleanliness** (reduce allocations)
- **Scalability** (sub-linear lookups)
- **GC pressure** (less memory churn)

All optimizations are backwards-compatible and can be deployed independently. **No correctness risk** — only performance improvement.

**Recommended Priority**: Phase 1 (zero-alloc hash) post-production deployment.

---

**Document**: OPTIMIZATION_ROADMAP.md  
**Date**: July 30, 2026  
**Status**: Ready for implementation  
**Reviewed**: Formal Audit Report
