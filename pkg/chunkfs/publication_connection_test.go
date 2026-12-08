package chunkfs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"syscall"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestPublishedRangeFreshPreferenceBounded(t *testing.T) {
	now := time.Unix(100, 0)
	ctx := t.Context()
	a := new(SberDiskAdapter)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for _, err := range []error{nil, io.EOF, ErrCorrupt, context.Canceled, &sdk.APIError{Operation: "signed download", StatusCode: http.StatusUnprocessableEntity}} {
		a.notePublishedRangeTransportFailure(ctx, err, now)
	}
	a.notePublishedRangeTransportFailure(cancelled, context.DeadlineExceeded, now)
	if a.preferFreshPublishedRange(now) {
		t.Fatal("non-transport failure or caller cancellation activated preference")
	}
	a.notePublishedRangeTransportFailure(ctx, context.DeadlineExceeded, now)
	if !a.preferFreshPublishedRange(now) || !a.preferFreshPublishedRange(now.Add(publishedRangeFreshWindow-time.Nanosecond)) {
		t.Fatal("transport failure did not activate preference")
	}
	// Multiple simultaneous failed reads must neither race nor extend the window.
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.notePublishedRangeTransportFailure(ctx, errors.Join(syscall.ECONNRESET), now.Add(time.Second))
			if !a.preferFreshPublishedRange(now.Add(time.Second)) {
				t.Error("fresh preference lost")
			}
		}()
	}
	wg.Wait()
	if a.preferFreshPublishedRange(now.Add(publishedRangeFreshWindow)) {
		t.Fatal("active window was extended")
	}
	later := now.Add(publishedRangeFreshWindow + time.Second)
	a.notePublishedRangeTransportFailure(ctx, syscall.ECONNRESET, later)
	if !a.preferFreshPublishedRange(later) || a.preferFreshPublishedRange(later.Add(publishedRangeFreshWindow)) {
		t.Fatal("later independent failure did not activate one bounded window")
	}
	if new(SberDiskAdapter).preferFreshPublishedRange(later) {
		t.Fatal("preference escaped adapter instance")
	}
}
