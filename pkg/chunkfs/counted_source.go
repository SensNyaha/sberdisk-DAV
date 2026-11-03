package chunkfs

import (
	"io"
	"sync/atomic"
)

// The producer alone invokes Read. An atomic counter lets the finalizer
// inspect completion without racing an asynchronously finishing producer.
type countedFinalSource struct {
	source io.ReadCloser
	count  atomic.Int64
}

func (s *countedFinalSource) Read(p []byte) (int, error) {
	n, err := s.source.Read(p)
	s.count.Add(int64(n))
	return n, err
}
func (s *countedFinalSource) Close() error { return s.source.Close() }
