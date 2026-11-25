package chunkfs

import (
	"context"
	"encoding/json"
	"errors"
)

// QuotaSnapshot is read-only. The browser's /quote response contains
// account capacity and used bytes, but its categories/trash accounting
// does NOT prove that trash deletion immediately returns capacity.
type QuotaSnapshot struct {
	TotalBytes     int64
	UsedBytes      int64
	AvailableBytes int64
}

func (s *SberDiskAdapter) ReadQuota(ctx context.Context) (QuotaSnapshot, error) {
	if s == nil || s.client == nil {
		return QuotaSnapshot{}, ErrInvalid
	}
	raw, err := s.client.QuoteRaw(ctx)
	if err != nil {
		return QuotaSnapshot{}, err
	}
	var item struct {
		All struct {
			Bytes int64 `json:"bytes"`
		} `json:"all"`
		Used struct {
			Bytes *int64 `json:"bytes"`
		} `json:"used"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return QuotaSnapshot{}, ErrInvalid
	}
	if item.All.Bytes <= 0 || item.Used.Bytes == nil || *item.Used.Bytes < 0 || *item.Used.Bytes > item.All.Bytes {
		return QuotaSnapshot{}, errors.New("chunkfs: invalid quota response")
	}
	return QuotaSnapshot{TotalBytes: item.All.Bytes, UsedBytes: *item.Used.Bytes,
		AvailableBytes: item.All.Bytes - *item.Used.Bytes}, nil
}
