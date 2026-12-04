package chunkfs

import (
	"context"
	"time"
)

type publishedReadTimingKey struct{}

// PublishedReadTiming records cumulative phase time for one ordinary read,
// including any repeated range attempt. It contains no object information.
type PublishedReadTiming struct {
	Lookup, RangeOpen, RangeBody, RangeClose time.Duration
}

// WithPublishedReadTiming attaches a new timing record to one synchronous read.
// Read the record only after the operation returns.
func WithPublishedReadTiming(ctx context.Context) (context.Context, *PublishedReadTiming) {
	timing := new(PublishedReadTiming)
	return context.WithValue(ctx, publishedReadTimingKey{}, timing), timing
}

func publishedReadTiming(ctx context.Context) *PublishedReadTiming {
	timing, _ := ctx.Value(publishedReadTimingKey{}).(*PublishedReadTiming)
	return timing
}
