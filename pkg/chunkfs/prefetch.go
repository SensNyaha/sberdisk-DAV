package chunkfs

import (
	"context"
	"errors"
	"io"
	"sync"
)

// FinalPrefetchBytes is a fixed upper bound on the cloud GET -> multipart
// POST producer/consumer buffer. It does NOT scale with torrent/file size.
// The first window is fully fetched and checked BEFORE any final upload
// session is created, minimizing provider upload-body stalls.
const FinalPrefetchBytes int64 = 8 << 20
const prefetchPartBytes int64 = 256 << 10

type prefetchPacket struct {
	data []byte
	err  error
}

// PrefetchedReader owns its source, supports one sequential consumer, and
// reuses buffers for the queued window, one consumer packet and one in-flight
// 256-KiB read. Buffers belong to this reader for its lifetime.
// The explicit Warm step must finish before an uncertain cloud POST starts.
type PrefetchedReader struct {
	ctx        context.Context
	cancel     context.CancelFunc
	source     io.ReadCloser
	packets    chan prefetchPacket
	free       chan []byte
	warm       chan struct{}
	done       chan struct{}
	mu         sync.Mutex
	warmErr    error
	remaining  int64
	current    []byte
	currentPos int
	closeOnce  sync.Once
}

// NewPrefetchedReader limits the queue to 16 MiB, regardless of source
// size. This is NOT an io.ReadAll/full-file buffering implementation.
func NewPrefetchedReader(ctx context.Context, src io.ReadCloser, size, windowBytes int64) (*PrefetchedReader, error) {
	if ctx == nil || src == nil || size < 0 || windowBytes < prefetchPartBytes || windowBytes > 16<<20 ||
		windowBytes%prefetchPartBytes != 0 {
		return nil, ErrInvalid
	}
	pctx, cancel := context.WithCancel(ctx)
	slots := int(windowBytes / prefetchPartBytes)
	p := &PrefetchedReader{
		ctx: pctx, cancel: cancel, source: src, packets: make(chan prefetchPacket, slots),
		free: make(chan []byte, slots+2),
		warm: make(chan struct{}), done: make(chan struct{}), remaining: size,
	}
	// Each nil token grants one lazy allocation. The consumer returns
	// that buffer only after copying the entire packet to its output.
	for range cap(p.free) {
		p.free <- nil
	}
	go p.produce(size, slots)
	return p, nil
}
func (p *PrefetchedReader) publishWarm(err error) {
	p.mu.Lock()
	select {
	case <-p.warm:
	default:
		p.warmErr = err
		close(p.warm)
	}
	p.mu.Unlock()
}
func (p *PrefetchedReader) produce(size int64, slots int) {
	defer close(p.done)
	defer p.source.Close()
	defer close(p.packets)
	if size == 0 {
		p.publishWarm(nil)
		return
	}
	warmed := 0
	var produced int64
	for produced < size {
		if err := p.ctx.Err(); err != nil {
			p.publishWarm(err)
			return
		}
		take := prefetchPartBytes
		if size-produced < take {
			take = size - produced
		}
		var data []byte
		select {
		case data = <-p.free:
		case <-p.ctx.Done():
			p.publishWarm(p.ctx.Err())
			return
		}
		if int64(cap(data)) < take {
			data = make([]byte, take)
		}
		data = data[:take]
		_, err := io.ReadFull(p.source, data)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				err = io.ErrUnexpectedEOF
			}
			p.publishWarm(err)
			select {
			case p.packets <- prefetchPacket{err: err}:
			case <-p.ctx.Done():
			}
			return
		}
		select {
		case p.packets <- prefetchPacket{data: data}:
		case <-p.ctx.Done():
			p.publishWarm(p.ctx.Err())
			return
		}
		produced += take
		warmed++
		if warmed == slots || produced == size {
			p.publishWarm(nil)
		}
	}
}

// Warm must be called BEFORE a multipart POST, because errors before
// the first window are then unambiguously safe (no upload intent).
func (p *PrefetchedReader) Warm(ctx context.Context) error {
	if p == nil || ctx == nil {
		return ErrInvalid
	}
	select {
	case <-p.warm:
		p.mu.Lock()
		err := p.warmErr
		p.mu.Unlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-p.ctx.Done():
		return p.ctx.Err()
	}
}
func (p *PrefetchedReader) Read(dst []byte) (int, error) {
	if p == nil {
		return 0, io.ErrClosedPipe
	}
	if len(dst) == 0 {
		return 0, nil
	}
	if p.remaining == 0 {
		return 0, io.EOF
	}
	if len(p.current) == 0 {
		pkt, ok := <-p.packets
		if !ok {
			if err := p.ctx.Err(); err != nil {
				return 0, err
			}
			return 0, io.ErrUnexpectedEOF
		}
		if pkt.err != nil {
			return 0, pkt.err
		}
		p.current = pkt.data
		p.currentPos = 0
	}
	n := copy(dst, p.current[p.currentPos:])
	p.currentPos += n
	if p.currentPos == len(p.current) {
		p.free <- p.current
		p.current = nil
	}
	p.remaining -= int64(n)
	return n, nil
}
func (p *PrefetchedReader) Close() error {
	if p == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		p.cancel()
		// An io.Pipe.Read does not necessarily observe context
		// cancellation. Its reader must be explicitly unblocked.
		// Do NOT concurrently Close a generic source: chunkfs.Stream
		// owns mutable fields and must only be closed by the producer
		// goroutine after its context-aware Read finishes.
		if pipe, ok := p.source.(*io.PipeReader); ok {
			_ = pipe.Close()
		}
		<-p.done
	})
	return nil
}
