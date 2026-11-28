package chunkfs

import (
	"context"
	"errors"
	"strconv"
)

type publicationRevision struct {
	id                int64
	created, modified string
}

type publicationRevisionObserver interface {
	observePublicationRevision(context.Context, Publication) (publicationRevision, error)
}

const (
	publicationReadWindow           = 32 << 10
	publicationSequentialReadWindow = 1 << 20
)

// Tiny reads share a short window. Consecutive kernel-sized reads of a large
// publication can share a 1 MiB window, inside the same shared RAM cap. Every
// hit rechecks the current provider ID, revision and original owned receipt.
func (c *ReadCache) readPublishedCached(ctx context.Context, store PublicationStore, p Publication, out []byte, off int64) (int, error) {
	observer, ok := store.(publicationRevisionObserver)
	if !ok || p.Size < publicationReadWindow || off < 0 || off >= p.Size || len(out) == 0 || int64(len(out)) > p.Size-off {
		return store.ReadPublishedAt(ctx, p, out, off)
	}
	sequential := p.Size > FinalDiskSpoolMaxBytes && len(out) >= 16<<10 && len(out) <= 128<<10
	window := int64(publicationReadWindow)
	if sequential {
		window = publicationSequentialReadWindow
	} else if len(out) > 4096 {
		return store.ReadPublishedAt(ctx, p, out, off)
	}
	start := off / window * window
	length := min(window, p.Size-start)
	if off-start+int64(len(out)) > length || length > c.maxBytes {
		return store.ReadPublishedAt(ctx, p, out, off)
	}
	owner, err := p.OwnerSHA256()
	if err != nil {
		return 0, err
	}
	key := "\x00published/" + owner + "/" + strconv.FormatInt(window, 10) + "/" + strconv.FormatInt(start, 10)
	allowFetch := true
	c.mu.Lock()
	epoch := c.epoch
	if sequential {
		allowFetch = c.publishedReadOwner == owner && c.publishedReadEnd == off && c.publishedReadEpoch == epoch
	}
	c.mu.Unlock()
	n, err := c.readPublishedWindow(ctx, store, observer, p, out, off, key, start, length, allowFetch)
	if sequential && err == nil && n == len(out) {
		c.mu.Lock()
		if c.epoch == epoch {
			c.publishedReadOwner, c.publishedReadEnd, c.publishedReadEpoch = owner, off+int64(n), epoch
		}
		c.mu.Unlock()
	}
	return n, err
}

func (c *ReadCache) readPublishedWindow(ctx context.Context, store PublicationStore, observer publicationRevisionObserver, p Publication, out []byte, off int64, key string, start, length int64, allowFetch bool) (int, error) {
	if !allowFetch {
		c.mu.Lock()
		cached := c.objects[key] != nil
		c.mu.Unlock()
		if !cached {
			return store.ReadPublishedAt(ctx, p, out, off)
		}
	}
	revision, err := observer.observePublicationRevision(ctx, p)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	if e := c.objects[key]; e != nil {
		item := e.Value.(cacheItem)
		if item.revision != revision {
			c.dropLocked(key)
			c.mu.Unlock()
			return 0, ErrCorrupt
		}
		c.hits++
		c.lru.MoveToFront(e)
		n := copy(out, item.data[off-start:])
		c.mu.Unlock()
		return n, nil
	}
	if !allowFetch || revision.id <= 0 || (revision.created == "" && revision.modified == "") || c.reserved+length > c.maxBytes {
		c.mu.Unlock()
		return store.ReadPublishedAt(ctx, p, out, off)
	}
	c.makeRoomLocked(length)
	c.reserved += length
	c.misses++
	epoch := c.epoch
	c.mu.Unlock()

	window := make([]byte, length)
	n, err := store.ReadPublishedAt(ctx, p, window, start)
	if err == nil && int64(n) != length {
		err = ErrCorrupt
	}
	if err == nil {
		var fresh publicationRevision
		fresh, err = observer.observePublicationRevision(ctx, p)
		if err == nil && fresh != revision {
			err = ErrCorrupt
		}
	}
	c.mu.Lock()
	c.reserved -= length
	if err == nil && c.epoch == epoch {
		c.insertLocked(cacheItem{key: key, data: window, revision: revision})
	}
	c.mu.Unlock()
	if errors.Is(err, ErrBudget) {
		return store.ReadPublishedAt(ctx, p, out, off)
	}
	if err != nil {
		return 0, err
	}
	return copy(out, window[off-start:]), nil
}
