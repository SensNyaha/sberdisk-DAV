package chunkfs

import (
	"context"
	"io"
	"strconv"
	"sync"
)

// The large-file source has its OWN hard-bounded read-ahead, in addition
// to FinalPrefetchBytes in the downstream multipart producer. It never
// fetches all cloud chunks at once, even for a multi-terabyte file.
const (
	parallelFinalReadWindowBytes int64 = 8 << 20
	parallelFinalReadMaxWorkers        = 4
	parallelFinalMaxBlockBytes   int64 = 2 << 20
)

type parallelBlockResult struct {
	index int64
	data  []byte
	err   error
}

// parallelFinalSource reads immutable cloud chunks concurrently but delivers
// exactly the same ordered byte stream as Stream. A token stays reserved until
// a block has been consumed. This bounds out-of-order results and all
// in-flight GET payloads to 4 blocks (<=8 MiB with selected block sizes).
// Each remote block is SHA-256 verified BEFORE any bytes become visible.
type parallelFinalSource struct {
	ctx        context.Context
	cancel     context.CancelFunc
	store      Store
	refs       map[string]BlockRef
	size       int64
	blockBytes int64
	jobs       chan int64
	results    chan parallelBlockResult
	tokens     chan struct{}
	done       chan struct{}
	once       sync.Once

	next     int64
	position int64
	current  []byte
	waiting  map[int64]parallelBlockResult
	failed   error // terminal failure; never skip a corrupt block on subsequent reads
	closed   bool  // only the sequential owner calls Read and Close
}

func newParallelFinalSource(ctx context.Context, store Store, refs map[string]BlockRef, size, blockBytes int64) (*parallelFinalSource, error) {
	if ctx == nil || store == nil || size < 0 || blockBytes < 4096 || blockBytes > parallelFinalMaxBlockBytes ||
		blockBytes&(blockBytes-1) != 0 {
		return nil, ErrInvalid
	}
	cctx, cancel := context.WithCancel(ctx)
	slots := int(parallelFinalReadWindowBytes / blockBytes)
	if slots > parallelFinalReadMaxWorkers {
		slots = parallelFinalReadMaxWorkers
	}
	if slots < 1 {
		cancel()
		return nil, ErrInvalid
	}
	copyRefs := make(map[string]BlockRef, len(refs))
	for key, ref := range refs {
		copyRefs[key] = ref
	}
	p := &parallelFinalSource{
		ctx: cctx, cancel: cancel, store: store, refs: copyRefs,
		size: size, blockBytes: blockBytes,
		jobs:    make(chan int64),
		results: make(chan parallelBlockResult, slots),
		tokens:  make(chan struct{}, slots),
		done:    make(chan struct{}),
		waiting: make(map[int64]parallelBlockResult, slots),
	}
	var workers sync.WaitGroup
	workers.Add(slots + 1)
	go func() {
		defer workers.Done()
		defer close(p.jobs)
		count := size / blockBytes
		if size%blockBytes != 0 {
			count++
		}
		for i := int64(0); i < count; i++ {
			select {
			case p.tokens <- struct{}{}:
			case <-p.ctx.Done():
				return
			}
			select {
			case p.jobs <- i:
			case <-p.ctx.Done():
				return
			}
		}
	}()
	for i := 0; i < slots; i++ {
		go func() {
			defer workers.Done()
			for {
				select {
				case <-p.ctx.Done():
					return
				case index, ok := <-p.jobs:
					if !ok {
						return
					}
					result := p.fetch(index)
					select {
					case p.results <- result:
					case <-p.ctx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		workers.Wait()
		close(p.results)
		close(p.done)
	}()
	return p, nil
}
func (p *parallelFinalSource) fetch(index int64) parallelBlockResult {
	result := parallelBlockResult{index: index}
	ref, ok := p.refs[strconv.FormatInt(index, 10)]
	if !ok {
		// Sparse file holes retain exactly the POSIX zero-fill semantics.
		result.data = make([]byte, int(p.blockBytes))
		return result
	}
	raw, err := readImmutableBlock(p.ctx, p.store, ref.Key)
	if err != nil {
		result.err = err
		return result
	}
	if int64(len(raw)) != p.blockBytes || digest(raw) != ref.SHA256 {
		result.err = ErrCorrupt
		return result
	}
	result.data = raw
	return result
}
func (p *parallelFinalSource) nextBlock() (parallelBlockResult, error) {
	if found, ok := p.waiting[p.next]; ok {
		delete(p.waiting, p.next)
		return found, nil
	}
	for {
		select {
		case <-p.ctx.Done():
			return parallelBlockResult{}, p.ctx.Err()
		case item, ok := <-p.results:
			if !ok {
				if err := p.ctx.Err(); err != nil {
					return parallelBlockResult{}, err
				}
				return parallelBlockResult{}, io.ErrUnexpectedEOF
			}
			if item.index == p.next {
				return item, nil
			}
			// At most 'slots' tokens can be outstanding at once, hence
			// reordering memory never grows with the number of file chunks.
			p.waiting[item.index] = item
		}
	}
}
func (p *parallelFinalSource) Read(out []byte) (int, error) {
	if p == nil || p.closed {
		return 0, io.ErrClosedPipe
	}
	if p.failed != nil {
		return 0, p.failed
	}
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	if len(out) == 0 {
		return 0, nil
	}
	if p.position >= p.size {
		return 0, io.EOF
	}
	var written int
	for written < len(out) && p.position < p.size {
		if len(p.current) == 0 {
			item, err := p.nextBlock()
			if err != nil {
				p.failed = err
				return written, err
			}
			if item.err != nil {
				p.failed = item.err
				return written, item.err
			}
			if int64(len(item.data)) != p.blockBytes {
				p.failed = ErrCorrupt
				return written, ErrCorrupt
			}
			p.current = item.data
		}
		take := len(p.current)
		if take > len(out)-written {
			take = len(out) - written
		}
		if int64(take) > p.size-p.position {
			take = int(p.size - p.position)
		}
		copy(out[written:written+take], p.current[:take])
		p.current = p.current[take:]
		p.position += int64(take)
		written += take
		if len(p.current) == 0 || p.position == p.size {
			// The last remote block may contain padding beyond EOF.
			p.current = nil
			p.next++
			select {
			case <-p.tokens:
			default:
			}
		}
	}
	return written, nil
}
func (p *parallelFinalSource) Close() error {
	if p == nil {
		return nil
	}
	p.once.Do(func() {
		p.cancel()
		<-p.done
		p.closed = true
		p.current = nil
		p.waiting = nil
	})
	return nil
}
