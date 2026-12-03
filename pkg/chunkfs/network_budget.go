package chunkfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// NetworkBudget is a process-local, mount-wide admission and application
// payload pacing gate. It controls logical Store calls, not necessarily
// individual SDK HTTP requests (one upload may involve session creation).
// Rate excludes TLS, HTTP metadata, retries and provider-side transfers.
type NetworkBudget struct {
	permits       chan struct{}
	streaming     chan struct{}
	paceTurn      chan struct{}
	mu            sync.Mutex
	rate          int64
	burst         int64
	tokens        float64
	last          time.Time
	active        int64
	peak          int64
	admittedBytes uint64
}
type NetworkBudgetStats struct {
	Active             int64
	Peak               int64
	Limit              int
	ApplicationBytes   uint64
	RateBytesPerSecond int64
}

const NetworkPaceChunk = 64 << 10
const DefaultNetworkBytesPerSecond int64 = 16 << 20
const DefaultNetworkConcurrentRequests = 8

func NewNetworkBudget(maxConcurrent int, bytesPerSecond int64) (*NetworkBudget, error) {
	if maxConcurrent < 1 || maxConcurrent > 64 || bytesPerSecond < 64<<10 || bytesPerSecond > 1<<30 {
		return nil, ErrInvalid
	}
	return &NetworkBudget{permits: make(chan struct{}, maxConcurrent),
		streaming: make(chan struct{}, maxConcurrent-1), paceTurn: make(chan struct{}, 1), rate: bytesPerSecond,
		burst: NetworkPaceChunk, tokens: NetworkPaceChunk, last: time.Now()}, nil
}

// A streaming final holds a request permit while its body may need another
// permit for a source GET. Keep one slot available to those GETs across volumes.
func (b *NetworkBudget) reserveStreamingFinal(ctx context.Context) (func(), error) {
	if ctx == nil {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cap(b.streaming) == 0 {
		return nil, fmt.Errorf("%w: streaming publication from remote chunks needs at least two network requests", ErrBudget)
	}
	select {
	case b.streaming <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	release := func() { <-b.streaming }
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
func (b *NetworkBudget) Stats() NetworkBudgetStats {
	if b == nil {
		return NetworkBudgetStats{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return NetworkBudgetStats{Active: b.active, Peak: b.peak, Limit: cap(b.permits),
		ApplicationBytes: b.admittedBytes, RateBytesPerSecond: b.rate}
}
func (b *NetworkBudget) acquire(ctx context.Context) (func(), error) {
	if b == nil || ctx == nil {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case b.permits <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		<-b.permits
		return nil, err
	}
	b.mu.Lock()
	if err := ctx.Err(); err != nil {
		b.mu.Unlock()
		<-b.permits
		return nil, err
	}
	b.active++
	if b.active > b.peak {
		b.peak = b.active
	}
	b.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			b.active--
			b.mu.Unlock()
			<-b.permits
		})
	}, nil
}

// Pace reserves at most 64 KiB each iteration. Token refills are shared
// across all simultaneous GET, upload and final-file reads. Waits are
// context-aware; cancellation conservatively retains any consumed tokens.
func (b *NetworkBudget) Pace(ctx context.Context, n int64) error {
	if b == nil || ctx == nil || n < 0 {
		return ErrInvalid
	}
	for remaining := n; remaining > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		take := remaining
		if take > NetworkPaceChunk {
			take = NetworkPaceChunk
		}
		if err := b.paceChunk(ctx, take); err != nil {
			return err
		}
		remaining -= take
	}
	return ctx.Err()
}

func (b *NetworkBudget) paceChunk(ctx context.Context, take int64) error {
	// Hold the turn for a single quantum so smaller arrivals cannot spend
	// the tokens already accumulating for the head of the queue. Store calls
	// hold their own request permits and never hold this turn across IO.
	select {
	case b.paceTurn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-b.paceTurn }()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		b.mu.Lock()
		if err := ctx.Err(); err != nil {
			b.mu.Unlock()
			return err
		}
		now := time.Now()
		elapsed := now.Sub(b.last).Seconds()
		if elapsed > 0 {
			b.tokens = min(float64(b.burst), b.tokens+elapsed*float64(b.rate))
		}
		b.last = now
		if b.tokens >= float64(take) {
			b.tokens -= float64(take)
			b.admittedBytes += uint64(take)
			b.mu.Unlock()
			return nil
		}
		missing := float64(take) - b.tokens
		wait := max(time.Millisecond, time.Duration(missing/float64(b.rate)*float64(time.Second)))
		b.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

type networkReadCloser struct {
	reader  io.ReadCloser
	budget  *NetworkBudget
	ctx     context.Context
	release func()
	once    sync.Once
}

func (r *networkReadCloser) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(p) > NetworkPaceChunk {
		p = p[:NetworkPaceChunk]
	}
	if err := r.budget.Pace(r.ctx, int64(len(p))); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
func (r *networkReadCloser) Close() error {
	var err error
	r.once.Do(func() { err = r.reader.Close(); r.release() })
	return err
}

type networkUploadReader struct {
	source io.Reader
	budget *NetworkBudget
	ctx    context.Context
}

func (r *networkUploadReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(p) > NetworkPaceChunk {
		p = p[:NetworkPaceChunk]
	}
	if err := r.budget.Pace(r.ctx, int64(len(p))); err != nil {
		return 0, err
	}
	return r.source.Read(p)
}

// NetworkStore is the SINGLE network-admission wrapper under the shared
// LRU cache. Every real FUSE namespace file volume uses the same instance.
// No retries, eventual-consistency assumptions or mutations are added.
type NetworkStore struct {
	underlying Store
	budget     *NetworkBudget
	blockBytes int64
}

// Both source and destination may have the namespace cache or durable
// transfer ledger wrapped around their network gate.
func storeNetworkBudget(store any) *NetworkBudget {
	switch s := store.(type) {
	case *ReadCache:
		return storeNetworkBudget(s.underlying)
	case *TransferBudget:
		return storeNetworkBudget(s.underlying)
	case *NetworkStore:
		return s.budget
	default:
		return nil
	}
}

func NewNetworkStore(store Store, b *NetworkBudget, blockBytes int64) (*NetworkStore, error) {
	if store == nil || b == nil || blockBytes < 4096 || blockBytes > 16<<20 {
		return nil, ErrInvalid
	}
	return &NetworkStore{underlying: store, budget: b, blockBytes: blockBytes}, nil
}
func (s *NetworkStore) PutOnce(ctx context.Context, key string, p []byte) error {
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	defer release()
	if err = s.budget.Pace(ctx, int64(len(p))); err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	return s.underlying.PutOnce(ctx, key, p)
}
func (s *NetworkStore) Get(ctx context.Context, key string) ([]byte, error) {
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	// Get is atomic: the backend must allocate and return the whole block.
	// Precharge maximum expected bytes BEFORE dispatch, which bounds average
	// wire admission but not instantaneous socket receive bursts.
	if err = s.budget.Pace(ctx, s.blockBytes); err != nil {
		return nil, err
	}
	return s.underlying.Get(ctx, key)
}
func (s *NetworkStore) PutStreamOnce(ctx context.Context, key string, n int64, src io.Reader) error {
	f, ok := s.underlying.(FinalStore)
	if !ok || src == nil || n < 0 {
		return ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	defer release()
	return f.PutStreamOnce(ctx, key, n, &networkUploadReader{source: src, budget: s.budget, ctx: ctx})
}
func (s *NetworkStore) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	f, ok := s.underlying.(FinalStore)
	if !ok {
		return nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	r, err := f.OpenFinal(ctx, key)
	if err != nil {
		release()
		return nil, err
	}
	if r == nil {
		release()
		return nil, ErrCorrupt
	}
	return &networkReadCloser{reader: r, budget: s.budget, ctx: ctx, release: release}, nil
}
func (s *NetworkStore) ReadFinalAt(ctx context.Context, key string, p []byte, off int64) (int, error) {
	f, ok := s.underlying.(FinalStore)
	if !ok {
		return 0, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	if err = s.budget.Pace(ctx, int64(len(p))); err != nil {
		return 0, err
	}
	return f.ReadFinalAt(ctx, key, p, off)
}
func (s *NetworkStore) FinalSize(ctx context.Context, key string) (int64, error) {
	f, ok := s.underlying.(finalSizeReader)
	if !ok {
		return 0, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	return f.FinalSize(ctx, key)
}
func (s *NetworkStore) DeleteChunk(ctx context.Context, key string) error {
	f, ok := s.underlying.(GCStore)
	if !ok {
		return ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return f.DeleteChunk(ctx, key)
}

func (s *NetworkStore) CheckGCReady(ctx context.Context) error {
	return checkGCReady(ctx, s.underlying)
}
func (s *NetworkStore) ChunkExists(ctx context.Context, key string) (bool, error) {
	f, ok := s.underlying.(GCStore)
	if !ok {
		return false, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return f.ChunkExists(ctx, key)
}

var _ Store = (*NetworkStore)(nil)
var _ FinalStore = (*NetworkStore)(nil)
var _ GCStore = (*NetworkStore)(nil)
var _ finalSizeReader = (*NetworkStore)(nil)
