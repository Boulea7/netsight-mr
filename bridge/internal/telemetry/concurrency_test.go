package telemetry

import (
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
)

// fakeClock is a manually advanced time source for cache-TTL tests.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func blockingFakeSampler(c *Collector, calls *atomic.Int32, release <-chan struct{}, entered chan<- struct{}) func(time.Time, []adapters.DisplaySummary) HostTelemetry {
	return func(_ time.Time, _ []adapters.DisplaySummary) HostTelemetry {
		calls.Add(1)
		select {
		case entered <- struct{}{}:
		default:
		}
		// The cache lock must NOT be held across the fan-out: locking it here
		// would self-deadlock if SampleHost still held c.mu during sampling.
		c.mu.Lock()
		c.mu.Unlock()
		<-release
		p := 12.5
		return HostTelemetry{OS: "test/arm64", CPUAvailable: true, CPUPercent: &p, RAMAvailable: true, RAMPercent: &p}
	}
}

// TestCollectorConcurrentMissCoalesces verifies that N simultaneous cache
// misses trigger exactly one sampling fan-out, all callers receive its result,
// and the cache mutex is free while the (slow) fan-out runs (T16/M3).
func TestCollectorConcurrentMissCoalesces(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	c := NewCollector(nil, clock.now)
	// Seed the 30s display cache so the test exercises only the injected fan-out
	// instead of spawning the real system_profiler subprocess.
	c.mu.Lock()
	c.cachedDisplay = []adapters.DisplaySummary{}
	c.lastDisplayAt = clock.now()
	c.mu.Unlock()

	var calls atomic.Int32
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	c.sampleFn = blockingFakeSampler(c, &calls, release, entered)

	const n = 16
	var wg sync.WaitGroup
	results := make([]HostTelemetry, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i] = c.SampleHost()
		}(i)
	}
	close(start)

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("sampler fan-out never started")
	}

	// While the leader fan-out is blocked, another goroutine must be able to
	// take the cache lock immediately (lock narrowed to cache operations).
	lockFree := make(chan struct{})
	go func() {
		c.mu.Lock()
		c.mu.Unlock()
		close(lockFree)
	}()
	select {
	case <-lockFree:
	case <-time.After(time.Second):
		close(release)
		wg.Wait()
		t.Fatal("Collector cache mutex is held across the sampling fan-out")
	}

	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("sample fan-out count = %d, want exactly 1 (miss coalescing)", got)
	}
	for i, h := range results {
		if h.OS != "test/arm64" || h.CPUPercent == nil || *h.CPUPercent != 12.5 {
			t.Fatalf("caller %d got unexpected result: %+v", i, h)
		}
	}

	// A subsequent call within the TTL is served from cache without another fan-out.
	again := c.SampleHost()
	if again.OS != "test/arm64" {
		t.Fatalf("cached result mismatch: %+v", again)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("cache-hit call must not re-run the fan-out, calls=%d", got)
	}
}

// TestCollectorConcurrentMissPercentiles measures p50/p95 latency for many
// concurrent cache misses across rounds. Coalescing is asserted exactly; the
// percentile log is the regression evidence for the lock-narrowing change.
func TestCollectorConcurrentMissPercentiles(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	c := NewCollector(nil, clock.now)
	c.mu.Lock()
	c.cachedDisplay = []adapters.DisplaySummary{}
	c.lastDisplayAt = clock.now()
	c.mu.Unlock()
	var calls atomic.Int32
	c.sampleFn = func(_ time.Time, _ []adapters.DisplaySummary) HostTelemetry {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		return HostTelemetry{OS: "test/arm64"}
	}

	const rounds, n = 6, 16
	var latencies []time.Duration
	for r := 0; r < rounds; r++ {
		clock.advance(hostCacheTTL + time.Second)
		calls.Store(0)
		var wg sync.WaitGroup
		lat := make([]time.Duration, n)
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				begin := time.Now()
				c.SampleHost()
				lat[i] = time.Since(begin)
			}(i)
		}
		close(start)
		wg.Wait()
		if got := calls.Load(); got != 1 {
			t.Fatalf("round %d: fan-out count = %d, want 1", r, got)
		}
		latencies = append(latencies, lat...)
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := latencies[len(latencies)*50/100]
	p95 := latencies[len(latencies)*95/100]
	max := latencies[len(latencies)-1]
	t.Logf("concurrent cache-miss latency (%d calls, %d rounds x %d): p50=%v p95=%v max=%v",
		len(latencies), rounds, n, p50, p95, max)
	// Gross serialization guard: without coalescing the last waiter would pay
	// ~n*10ms per round; the coalesced path stays near one fan-out.
	if max > 2*time.Second {
		t.Fatalf("concurrent miss max latency %v suggests serialized fan-outs", max)
	}
}

// BenchmarkCollectorSampleHostCached measures the fast TTL-cache path that
// pollers hit most of the time (short cache lock only).
func BenchmarkCollectorSampleHostCached(b *testing.B) {
	c := NewCollector(nil, nil)
	c.sampleFn = func(_ time.Time, _ []adapters.DisplaySummary) HostTelemetry {
		return HostTelemetry{OS: "bench"}
	}
	_ = c.SampleHost() // populate cache
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.SampleHost()
	}
}

// BenchmarkCollectorSampleHostMiss measures one coalesced cache-miss cycle with
// an instant sampler (lock/cache bookkeeping overhead only).
func BenchmarkCollectorSampleHostMiss(b *testing.B) {
	c := NewCollector(nil, nil)
	c.sampleFn = func(_ time.Time, _ []adapters.DisplaySummary) HostTelemetry {
		return HostTelemetry{OS: "bench"}
	}
	c.mu.Lock()
	c.cachedDisplay = []adapters.DisplaySummary{}
	c.lastDisplayAt = time.Now()
	c.mu.Unlock()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.mu.Lock()
		c.lastSample = time.Time{}
		c.mu.Unlock()
		_ = c.SampleHost()
	}
}
