package sberdisk

import (
	"errors"
	"time"
)

// SandboxQuarantineHealth contains only AGGREGATE local journal metadata.
// It does not expose any cloud path, JWT, signed URL, session ID, or even
// individual path hashes. It never makes any HTTP request or mutation.
type SandboxQuarantineHealth struct {
	PendingTotal        int   `json:"pendingTotal"`
	UnknownAge          int   `json:"unknownAge"`
	LegacyV1            int   `json:"legacyV1"`
	MissingSourceSHA256 int   `json:"missingSourceSha256"`
	OverReviewAge       int   `json:"overReviewAge"`
	FutureTimestamp     int   `json:"futureTimestamp"`
	PendingBytesKnown   int64 `json:"pendingBytesKnown"`
	Alert               bool  `json:"alert"`
	ReviewAgeSeconds    int64 `json:"reviewAgeSeconds"`
	MaxPending          int   `json:"maxPending"`
}

// InspectSandboxQuarantineHealth is a local inventory/alert computation.
// Review-age != cloud session expiry. A record is NEVER cleared/retried,
// even after its age threshold is exceeded. An invalid or corrupt marker
// is a hard error, not silently ignored.
func InspectSandboxQuarantineHealth(root, journalDir string, now time.Time, reviewAge time.Duration, maxPending int) (SandboxQuarantineHealth, error) {
	if reviewAge <= 0 || maxPending < 0 || now.IsZero() {
		return SandboxQuarantineHealth{}, errors.New("invalid review age, pending threshold or current time")
	}
	list, err := ListSandboxPendingUploads(root, journalDir)
	if err != nil {
		return SandboxQuarantineHealth{}, err
	}
	h := SandboxQuarantineHealth{
		PendingTotal: len(list), ReviewAgeSeconds: int64(reviewAge / time.Second), MaxPending: maxPending,
	}
	for _, pending := range list {
		if pending.Version == 1 {
			h.LegacyV1++
		}
		if pending.SourceSHA256 == "" {
			h.MissingSourceSHA256++
		}
		if pending.ExpectedSize >= 0 {
			// Sizes are unbounded up to int64; reject aggregate overflow
			// without allocating storage proportional to uploaded bytes.
			if h.PendingBytesKnown > int64(^uint64(0)>>1)-pending.ExpectedSize {
				return SandboxQuarantineHealth{}, errors.New("quarantine size sum overflow")
			}
			h.PendingBytesKnown += pending.ExpectedSize
		}
		if pending.CreatedAt.IsZero() {
			h.UnknownAge++
			continue
		}
		if pending.CreatedAt.After(now) {
			h.FutureTimestamp++
			continue
		}
		if now.Sub(pending.CreatedAt) >= reviewAge {
			h.OverReviewAge++
		}
	}
	// Any unresolved marker warrants attention. maxPending=0 means
	// alert when any marker is present; not a retry permission.
	h.Alert = h.PendingTotal > maxPending || h.OverReviewAge > 0 ||
		h.LegacyV1 > 0 || h.FutureTimestamp > 0 || h.UnknownAge > 0
	return h, nil
}
