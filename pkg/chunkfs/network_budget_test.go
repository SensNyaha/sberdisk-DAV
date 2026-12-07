package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type v110NetworkMock struct {
	mu          sync.Mutex
	chunkCalls  int
	uploadCalls int
	deleteCalls int
	getWait     chan struct{}
	started     chan struct{}
}

func (s *v110NetworkMock) PutOnce(context.Context, string, []byte) error {
	s.mu.Lock()
	s.chunkCalls++
	s.mu.Unlock()
	return nil
}
func (s *v110NetworkMock) Get(ctx context.Context, _ string) ([]byte, error) {
	s.mu.Lock()
	s.chunkCalls++
	s.mu.Unlock()
	if s.getWait != nil {
		select {
		case s.started <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		select {
		case <-s.getWait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return bytes.Repeat([]byte{7}, 4096), nil
}
func (s *v110NetworkMock) PutStreamOnce(ctx context.Context, _ string, n int64, r io.Reader) error {
	s.mu.Lock()
	s.uploadCalls++
	s.mu.Unlock()
	_, err := io.CopyN(io.Discard, r, n)
	return err
}
func (s *v110NetworkMock) OpenFinal(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(bytes.Repeat([]byte{1}, 256<<10))), nil
}
func (s *v110NetworkMock) ReadFinalAt(_ context.Context, _ string, p []byte, _ int64) (int, error) {
	for i := range p {
		p[i] = 1
	}
	return len(p), nil
}
func (s *v110NetworkMock) FinalSize(context.Context, string) (int64, error) { return 256 << 10, nil }
func (s *v110NetworkMock) DeleteChunk(context.Context, string) error {
	s.mu.Lock()
	s.deleteCalls++
	s.mu.Unlock()
	return nil
}
func (s *v110NetworkMock) ChunkExists(context.Context, string) (bool, error) { return true, nil }

func TestV110GlobalRequestPermitsAcrossMixedOperations(t *testing.T) {
	b, err := NewNetworkBudget(2, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	raw := &v110NetworkMock{getWait: make(chan struct{}), started: make(chan struct{}, 5)}
	net, err := NewNetworkStore(raw, b, 4096)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			if _, e := net.Get(ctx, "chunkfs/hold"); e != nil {
				t.Errorf("initial GET failed: %v", e)
			}
		}()
	}
	for i := 0; i < 2; i++ {
		select {
		case <-raw.started:
		case <-ctx.Done():
			t.Fatal("two admitted GETs did not begin")
		}
	}
	short, stop := context.WithTimeout(ctx, 70*time.Millisecond)
	defer stop()
	if err := net.DeleteChunk(short, "chunkfs/d"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("GC operation bypassed two busy GET permits: %v", err)
	}
	if s := b.Stats(); s.Active != 2 || s.Peak != 2 {
		t.Fatalf("global request count wrong %+v", s)
	}
	close(raw.getWait)
	wg.Wait()
	if err := net.DeleteChunk(ctx, "chunkfs/d"); err != nil {
		t.Fatal(err)
	}
	if _, err := net.ChunkExists(ctx, "chunkfs/d"); err != nil {
		t.Fatal(err)
	}
	s := b.Stats()
	if s.Active != 0 || s.Peak != 2 {
		t.Fatalf("permits leaked %+v", s)
	}
	raw.mu.Lock()
	del := raw.deleteCalls
	raw.mu.Unlock()
	if del != 1 {
		t.Fatalf("blocked delete mutated provider: %d", del)
	}
	t.Log("V110_SHARED_NETWORK_PERMITS_COVER_GET_AND_GC_PASS")
}
func TestV110FinalStreamHoldsPermitUntilClosed(t *testing.T) {
	b, err := NewNetworkBudget(1, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	raw := &v110NetworkMock{}
	net, err := NewNetworkStore(raw, b, 4096)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := net.OpenFinal(context.Background(), "final/test/f")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 55*time.Millisecond)
	defer stop()
	if _, err := net.Get(ctx, "chunkfs/other"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("open final did not hold slot during streaming: %v", err)
	}
	buf := make([]byte, 100000)
	n, err := reader.Read(buf)
	if err != nil || n != NetworkPaceChunk {
		t.Fatalf("stream read chunk cap: %d %v", n, err)
	}
	if err = reader.Close(); err != nil {
		t.Fatal(err)
	}
	_ = reader.Close() // idempotent permit release
	if _, err = net.Get(context.Background(), "chunkfs/other"); err != nil {
		t.Fatal(err)
	}
	s := b.Stats()
	if s.Active != 0 || s.Peak != 1 {
		t.Fatalf("read permit leaked %+v", s)
	}
	t.Log("V110_FINAL_DOWNLOAD_STREAM_HOLDS_SINGLE_PERMIT_UNTIL_CLOSE_PASS")
}
func TestV110AggregateRateAcrossConcurrentChunkUploads(t *testing.T) {
	b, err := NewNetworkBudget(3, 512<<10)
	if err != nil {
		t.Fatal(err)
	}
	raw := &v110NetworkMock{}
	net, err := NewNetworkStore(raw, b, 4096)
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{2}, 128<<10)
	started := time.Now()
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			defer wg.Done()
			if err := net.PutOnce(context.Background(), "chunkfs/test", payload); err != nil {
				t.Errorf("upload %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(started)
	// A shared 512KiB/s token bucket with 64KiB initial burst requires
	// at least about 375ms to admit two 128KiB payloads together.
	if elapsed < 300*time.Millisecond {
		t.Fatalf("aggregate rate gate allowed 256KiB too quickly: %v", elapsed)
	}
	st := b.Stats()
	if st.ApplicationBytes != 256<<10 || st.Active != 0 || st.RateBytesPerSecond != 512<<10 {
		t.Fatalf("unexpected accounting: %+v", st)
	}
	t.Logf("V110_SHARED_APPLICATION_BANDWIDTH_256KIB_PASS elapsed=%s", elapsed)
}
func TestV110CancelledRateWaitNeverCallsProvider(t *testing.T) {
	b, err := NewNetworkBudget(1, 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	raw := &v110NetworkMock{}
	net, err := NewNetworkStore(raw, b, 4096)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Millisecond)
	defer cancel()
	err = net.PutOnce(ctx, "chunkfs/test", bytes.Repeat([]byte{1}, 512<<10))
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, errPutNotDispatched) {
		t.Fatalf("rate wait lost cancellation or pre-dispatch proof: %v", err)
	}
	raw.mu.Lock()
	count := raw.chunkCalls
	raw.mu.Unlock()
	if count != 0 {
		t.Fatal("provider mutated despite rate cancellation")
	}
	if b.Stats().Active != 0 {
		t.Fatal("cancelled rate waiter held request permit")
	}
	t.Log("V110_RATE_ADMISSION_CANCELLED_BEFORE_REMOTE_POST_PASS")
}

type networkAdmissionContext struct {
	context.Context
	checks     atomic.Int32
	beforeLock chan struct{}
}

func (c *networkAdmissionContext) Err() error {
	err := c.Context.Err()
	if c.checks.Add(1) == 2 {
		close(c.beforeLock)
	}
	return err
}

func TestNetworkBudgetCancellationWaitingForAccounting(t *testing.T) {
	for _, name := range []string{"request", "payload"} {
		t.Run(name, func(t *testing.T) {
			b, err := NewNetworkBudget(1, 64<<20)
			if err != nil {
				t.Fatal(err)
			}
			raw := &v110NetworkMock{}
			store, err := NewNetworkStore(raw, b, 4096)
			if err != nil {
				t.Fatal(err)
			}
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx := &networkAdmissionContext{Context: parent, beforeLock: make(chan struct{})}
			done := make(chan error, 1)
			b.mu.Lock()
			go func() {
				if name == "request" {
					done <- store.PutStreamOnce(ctx, "final/test/f", 0, bytes.NewReader(nil))
				} else {
					done <- b.Pace(ctx, 4096)
				}
			}()
			select {
			case <-ctx.beforeLock:
			case <-time.After(3 * time.Second):
				b.mu.Unlock()
				t.Fatal("operation did not reach network accounting")
			}
			cancel()
			b.mu.Unlock()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) || name == "request" && !errors.Is(err, errPutNotDispatched) {
					t.Fatalf("canceled operation was admitted: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("operation did not return after accounting lock release")
			}
			if stats := b.Stats(); stats.Active != 0 || stats.Peak != 0 || stats.ApplicationBytes != 0 || len(b.permits) != 0 {
				t.Fatalf("cancellation changed accounting or leaked the permit: %+v", stats)
			}
			if raw.uploadCalls != 0 {
				t.Fatal("canceled upload reached the backend")
			}
		})
	}
}

func waitForNetworkWaiters(t *testing.T, budget *NetworkBudget, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := budget.Stats().Waiters; got == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("network waiter count did not reach %d: %+v", want, budget.Stats())
}

func TestNetworkBudgetWaitQueueIsBoundedAndFIFO(t *testing.T) {
	budget, err := NewNetworkBudget(1, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	ownerRelease, err := budget.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	const waiterCount = NetworkBudgetWaitersPerPermit
	var orderMu sync.Mutex
	var order []int
	done := make(chan error, waiterCount)
	for i := 0; i < waiterCount; i++ {
		started := make(chan struct{})
		go func(index int) {
			close(started)
			release, err := budget.acquire(t.Context())
			if err != nil {
				done <- err
				return
			}
			orderMu.Lock()
			order = append(order, index)
			orderMu.Unlock()
			release()
			done <- nil
		}(i)
		<-started
		waitForNetworkWaiters(t, budget, i+1)
	}
	if stats := budget.Stats(); stats.Waiters != stats.WaiterLimit || stats.Active != 1 {
		t.Fatalf("unexpected full queue state: %+v", stats)
	}
	if _, err := budget.acquire(t.Context()); !errors.Is(err, ErrNetworkBusy) {
		t.Fatalf("over-capacity request was not rejected explicitly: %v", err)
	}
	raw := &v110NetworkMock{}
	store, err := NewNetworkStore(raw, budget, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutOnce(t.Context(), "chunk/no-queue-capacity", []byte("x")); !errors.Is(err, ErrNetworkBusy) ||
		!errors.Is(err, errPutNotDispatched) || raw.uploadCalls != 0 {
		t.Fatalf("overloaded put was not safely refused before dispatch: calls=%d err=%v", raw.uploadCalls, err)
	}
	ownerRelease()
	for i := 0; i < waiterCount; i++ {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("queued request failed after permit release", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("queued request did not make progress")
		}
	}
	for i, got := range order {
		if got != i {
			t.Fatalf("network waiters were not served FIFO: %v", order)
		}
	}
	if stats := budget.Stats(); stats.Active != 0 || stats.Waiters != 0 || len(budget.permits) != 0 {
		t.Fatalf("network admission leaked state: %+v", stats)
	}
}

func TestNetworkBudgetCanceledWaiterReleasesQueueSlot(t *testing.T) {
	budget, err := NewNetworkBudget(1, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	ownerRelease, err := budget.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	canceled := make(chan error, 1)
	go func() {
		_, err := budget.acquire(ctx)
		canceled <- err
	}()
	waitForNetworkWaiters(t, budget, 1)
	cancel()
	select {
	case err := <-canceled:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("waiter cancellation was lost", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled waiter did not return")
	}
	if stats := budget.Stats(); stats.Waiters != 0 || stats.Active != 1 {
		t.Fatalf("canceled waiter retained admission state: %+v", stats)
	}
	completed := make(chan error, 1)
	go func() {
		release, err := budget.acquire(t.Context())
		if err == nil {
			release()
		}
		completed <- err
	}()
	waitForNetworkWaiters(t, budget, 1)
	ownerRelease()
	select {
	case err := <-completed:
		if err != nil {
			t.Fatal("remaining waiter did not progress", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("remaining waiter stalled after owner release")
	}
	if stats := budget.Stats(); stats.Active != 0 || stats.Waiters != 0 {
		t.Fatalf("network admission did not drain: %+v", stats)
	}
}

func TestNetworkBudgetZeroBytePacePreservesCancellation(t *testing.T) {
	b, err := NewNetworkBudget(1, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := b.Pace(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("zero-byte admission lost cancellation: %v", err)
	}
}

type paceTimerContext struct {
	context.Context
	checks  int
	waiting chan struct{}
	once    sync.Once
}

func (c *paceTimerContext) Err() error {
	c.checks++
	return c.Context.Err()
}

func (c *paceTimerContext) Done() <-chan struct{} {
	// Signal after the first token check, when Pace starts a rate timer.
	if c.checks >= 3 {
		c.once.Do(func() { close(c.waiting) })
	}
	return c.Context.Done()
}

func TestNetworkPacingSmallRequestWaitsBehindEarlierChunk(t *testing.T) {
	b, err := NewNetworkBudget(2, 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	// Start with enough tokens for the small request alone. Slow refill
	// keeps the first request waiting independently of test scheduling.
	b.tokens = NetworkPaceChunk / 2
	b.rate = 16
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	parent, cancelHead := context.WithCancel(ctx)
	defer cancelHead()
	head := &paceTimerContext{Context: parent, waiting: make(chan struct{})}
	first := make(chan error, 1)
	go func() { first <- b.Pace(head, NetworkPaceChunk) }()
	select {
	case <-head.waiting:
	case <-ctx.Done():
		t.Fatal("first request did not reach rate wait")
	}

	short, stop := context.WithTimeout(ctx, 40*time.Millisecond)
	err = b.Pace(short, 4096)
	stop()
	if !errors.Is(err, context.DeadlineExceeded) || b.Stats().ApplicationBytes != 0 {
		t.Fatalf("smaller request overtook the earlier request: %v", err)
	}

	cancelHead()
	select {
	case err := <-first:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("rate wait did not return cancellation: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("first request did not release its turn")
	}
	if err := b.Pace(ctx, 4096); err != nil || b.Stats().ApplicationBytes != 4096 {
		t.Fatalf("remaining tokens unavailable after cancellation: %v", err)
	}
}

func TestV110NetworkStoreFinalAndRangePacing(t *testing.T) {
	b, err := NewNetworkBudget(2, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	raw := &v110NetworkMock{}
	net, err := NewNetworkStore(raw, b, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := net.FinalSize(context.Background(), "final/test/f"); err != nil || n != 256<<10 {
		t.Fatalf("stat: %d %v", n, err)
	}
	if err := net.PutStreamOnce(context.Background(), "final/test/f", 131072, bytes.NewReader(bytes.Repeat([]byte{4}, 131072))); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 131072)
	if n, err := net.ReadFinalAt(context.Background(), "final/test/f", buf, 0); err != nil || n != len(buf) {
		t.Fatalf("range: %d %v", n, err)
	}
	st := b.Stats()
	if st.ApplicationBytes < 256<<10 || st.Active != 0 {
		t.Fatalf("unmetered upload/range: %+v", st)
	}
	raw.mu.Lock()
	calls := raw.uploadCalls
	raw.mu.Unlock()
	if calls != 1 {
		t.Fatalf("duplicate final upload: %d", calls)
	}
	t.Log("V110_FINAL_UPLOAD_AND_RANGE_NETWORK_PACING_PASS")
}
func TestV110InvalidNetworkPolicyRejects(t *testing.T) {
	for _, c := range []struct {
		limit int
		rate  int64
	}{{0, 16 << 20}, {65, 16 << 20}, {1, 1024}, {1, 2 << 30}} {
		if _, err := NewNetworkBudget(c.limit, c.rate); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid network policy accepted %+v: %v", c, err)
		}
	}
}
