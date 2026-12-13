package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type sequentialPublicationFixture struct {
	OfflineStore
	mu           sync.Mutex
	revision     publicationRevision
	owner        string
	missing      bool
	observations int
	ranges       [][2]int64
}

func (s *sequentialPublicationFixture) check(ctx context.Context, p Publication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	owner, err := p.OwnerSHA256()
	if err != nil || owner != s.owner || s.missing {
		return ErrPending
	}
	return nil
}

func (s *sequentialPublicationFixture) observePublicationRevision(ctx context.Context, p Publication) (publicationRevision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observations++
	if err := s.check(ctx, p); err != nil {
		return publicationRevision{}, err
	}
	return s.revision, nil
}

func sequentialFixtureBytes(out []byte, off int64) {
	for i := range out {
		pos := uint64(off + int64(i))
		out[i] = byte((pos * 17) ^ (pos >> 7) ^ (pos >> 19))
	}
}

func (s *sequentialPublicationFixture) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	s.mu.Lock()
	err := s.check(ctx, p)
	if err == nil {
		s.ranges = append(s.ranges, [2]int64{off, int64(len(out))})
	}
	s.mu.Unlock()
	if err != nil {
		return 0, err
	}
	sequentialFixtureBytes(out, off)
	return len(out), nil
}

func sequentialPublicationCache(t *testing.T, limit int64, concurrent ...int) (*ReadCache, *TransferBudget, *sequentialPublicationFixture, Publication) {
	t.Helper()
	p := Publication{strings.Repeat("a", 32), "files/large.bin", (33 << 20) + 37, digest([]byte("fixture"))}
	owner, err := p.OwnerSHA256()
	if err != nil {
		t.Fatal(err)
	}
	store := &sequentialPublicationFixture{OfflineStore: OfflineStore{Root: t.TempDir()}, owner: owner, revision: publicationRevision{77, "created", "modified"}}
	b, err := NewTransferBudget(store, t.TempDir(), "sequential-offline", limit, 4096, p.Size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	requests := 2
	if len(concurrent) > 0 {
		requests = concurrent[0]
	}
	gate, err := NewNetworkBudget(requests, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	netStore, err := NewNetworkStore(b, gate, 4096)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := NewReadCache(netStore, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	return cache, b, store, p
}

func readSequentialFixture(t *testing.T, c *ReadCache, p Publication, offset int64, size int) {
	t.Helper()
	out, want := make([]byte, size), make([]byte, size)
	sequentialFixtureBytes(want, offset)
	if n, err := c.ReadPublishedAt(t.Context(), p, out, offset); err != nil || n != size || !bytes.Equal(out, want) {
		t.Errorf("published range offset=%d size=%d: n=%d err=%v", offset, size, n, err)
	}
}

func TestPublishedSequentialKernelReadsShareBoundedPayloadWindows(t *testing.T) {
	const total = 4 << 20
	for _, readSize := range []int{128 << 10, 256 << 10, 512 << 10} {
		t.Run(strconv.Itoa(readSize>>10)+"KiB", func(t *testing.T) {
			c, budget, store, p := sequentialPublicationCache(t, 20<<20)
			for at := int64(0); at < total; at += int64(readSize) {
				readSequentialFixture(t, c, p, at, readSize)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			if len(store.ranges) == 0 || len(store.ranges) > 5 || store.ranges[0] != [2]int64{0, int64(readSize)} {
				t.Fatal("sequential kernel reads still require one payload per request", store.ranges)
			}
			requests := total / readSize
			if store.observations < requests-1 {
				t.Fatal("cached kernel reads skipped fresh identity/receipt observations", store.observations)
			}
			if spent := budget.Stats().ReservedBytes; spent > int64(total+readSize) || spent < total {
				t.Fatal("prefetch escaped the admitted payload bound", spent)
			}
			if stats := c.Stats(); stats.Bytes > 2<<20 || stats.Entries > 2 || stats.Hits < uint64(requests-5) {
				t.Fatal("sequential payload exceeded shared cache or failed to reuse windows", stats)
			}
		})
	}
}

func TestPublishedSequentialUnalignedKernelReadsSharePayloadWindows(t *testing.T) {
	c, budget, store, p := sequentialPublicationCache(t, 20<<20)
	const request = 128 << 10
	const tail = 37
	const total = 4 << 20
	for at := int64(0); at < total; at += request {
		readSequentialFixture(t, c, p, at, request-tail)
		readSequentialFixture(t, c, p, at+request-tail, tail)
	}
	if len(store.ranges) > 6 || store.observations < 62 {
		t.Fatal("split requests did not reuse payload with fresh proofs", len(store.ranges), store.observations)
	}
	if got := budget.Stats().ReservedBytes; got < total || got > total+request {
		t.Fatal("split requests exceeded the bounded payload", got)
	}
}

func TestPublishedTinyReadsAloneDoNotFillLargeWindows(t *testing.T) {
	c, _, store, p := sequentialPublicationCache(t, 20<<20)
	for at := int64(0); at < 64<<10; at += 4096 {
		readSequentialFixture(t, c, p, at, 4096)
	}
	if len(store.ranges) != 2 || store.ranges[0][1] != publicationReadWindow || store.ranges[1][1] != publicationReadWindow {
		t.Fatal("tiny reads changed their existing bounded windows", store.ranges)
	}
}

func TestPublishedSequentialTailRechecksCachedRevision(t *testing.T) {
	c, _, store, p := sequentialPublicationCache(t, 20<<20)
	const request = 128 << 10
	const tail = 37
	readSequentialFixture(t, c, p, 0, request)
	readSequentialFixture(t, c, p, request, request-tail)
	reads := len(store.ranges)
	store.revision.modified = "replaced"
	n, err := c.ReadPublishedAt(t.Context(), p, make([]byte, tail), 2*request-tail)
	if n != 0 || !errors.Is(err, ErrCorrupt) || len(store.ranges) != reads {
		t.Fatal("short fragment accepted stale cached payload or fetched after the failed proof", n, err)
	}
}

func TestPublishedRandomKernelReadsDoNotAmplifyPayload(t *testing.T) {
	c, budget, store, p := sequentialPublicationCache(t, 20<<20)
	const size = 128 << 10
	for _, at := range []int64{0, 8 << 20, 4 << 20, 24 << 20} {
		readSequentialFixture(t, c, p, at, size)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.ranges) != 4 || budget.Stats().ReservedBytes != 4*size || c.Stats().Bytes != 0 {
		t.Fatal("random reads triggered speculative payload", store.ranges, budget.Stats(), c.Stats())
	}
	for _, r := range store.ranges {
		if r[1] != size {
			t.Fatal("random range was expanded", r)
		}
	}
}

func TestPublishedSequentialCacheKeepsFreshProofs(t *testing.T) {
	for _, change := range []string{"id", "revision", "missing-receipt", "foreign-owner"} {
		t.Run(change, func(t *testing.T) {
			c, _, store, p := sequentialPublicationCache(t, 20<<20)
			readSequentialFixture(t, c, p, 0, 128<<10)
			readSequentialFixture(t, c, p, 128<<10, 128<<10)
			store.mu.Lock()
			reads := len(store.ranges)
			switch change {
			case "id":
				store.revision.id++
			case "revision":
				store.revision.modified = "changed"
			case "missing-receipt":
				store.missing = true
			case "foreign-owner":
				p.VolumeID = strings.Repeat("b", 32)
			}
			store.mu.Unlock()
			if n, err := c.ReadPublishedAt(t.Context(), p, make([]byte, 128<<10), 256<<10); n != 0 || err == nil {
				t.Fatal("cached payload survived changed/missing provenance", n, err)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			if len(store.ranges) != reads {
				t.Fatal("failed fresh proof reached payload transport")
			}
		})
	}
}

func TestPublishedSequentialBudgetFallbackAndHintInvalidation(t *testing.T) {
	t.Run("fallback", func(t *testing.T) {
		const size = 128 << 10
		c, b, store, p := sequentialPublicationCache(t, 2*size)
		readSequentialFixture(t, c, p, 0, size)
		readSequentialFixture(t, c, p, size, size)
		if n, err := c.ReadPublishedAt(t.Context(), p, make([]byte, size), 2*size); n != 0 || !errors.Is(err, ErrBudget) {
			t.Fatal("exhausted cumulative limit accepted another read", n, err)
		}
		if b.Stats().ReservedBytes != 2*size || c.Stats().Bytes != 0 || len(store.ranges) != 2 {
			t.Fatal("unadmitted prefetch was cached or refunded", b.Stats(), c.Stats())
		}
	})
	t.Run("epoch", func(t *testing.T) {
		c, _, store, p := sequentialPublicationCache(t, 20<<20)
		readSequentialFixture(t, c, p, 0, 128<<10)
		c.invalidate("another-object")
		readSequentialFixture(t, c, p, 128<<10, 128<<10)
		if len(store.ranges) != 2 || store.ranges[1][1] != 128<<10 {
			t.Fatal("namespace mutation preserved speculative read eligibility", store.ranges)
		}
	})
	t.Run("no-revision", func(t *testing.T) {
		c, _, store, p := sequentialPublicationCache(t, 20<<20)
		store.revision = publicationRevision{77, "", ""}
		for at := int64(0); at < 3*(128<<10); at += 128 << 10 {
			readSequentialFixture(t, c, p, at, 128<<10)
		}
		if c.Stats().Bytes != 0 || len(store.ranges) != 3 {
			t.Fatal("missing revision entered the cache")
		}
		for _, r := range store.ranges {
			if r[1] != 128<<10 {
				t.Fatal("unversioned range expanded", r)
			}
		}
	})
}

func TestPublishedSequentialCacheConcurrentMixedWindows(t *testing.T) {
	// This test launches 32 simultaneous readers. Give this cache fixture enough
	// request slots for that load; the production queue remains deliberately
	// bounded and is covered by the dedicated NetworkBudget tests.
	c, _, _, p := sequentialPublicationCache(t, 20<<20, 8)
	readSequentialFixture(t, c, p, 0, 128<<10)
	readSequentialFixture(t, c, p, 128<<10, 128<<10)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			readSequentialFixture(t, c, p, int64(i%7)*(128<<10), 128<<10)
			readSequentialFixture(t, c, p, int64(i)*512, 512)
		}()
	}
	wg.Wait()
	if stats := c.Stats(); stats.Bytes > 2<<20 {
		t.Fatal("concurrent published cache exceeded RAM cap", stats)
	}
}
