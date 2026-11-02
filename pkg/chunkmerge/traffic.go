package chunkmerge

import (
	"errors"
	"math"
)

// TrafficEstimate is a lower-bound byte count for data transferred over
// the client/provider network. It explicitly counts independent full-cloud
// readback SHA256 verification after every newly uploaded object.
// Metadata requests, retries and aborted uploads are excluded.
// InitialUploadBytes is historical already-consumed bandwidth.
type TrafficEstimate struct {
	InitialUploadBytes int64
	FirstPassBytes     int64
	FinalPassBytes     int64
	AdditionalBytes    int64
	TotalBytes         int64
	FirstPassGroups    int
}

var ErrTrafficOverflow = errors.New("traffic estimate overflows signed 64-bit integer")

func checkedAdd(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, ErrTrafficOverflow
	}
	return a + b, nil
}
func checkedTriple(x int64) (int64, error) {
	if x < 0 || x > math.MaxInt64/3 {
		return 0, ErrTrafficOverflow
	}
	return x * 3, nil
}

// EstimateNetworkCost computes the two-pass budget only for a complete
// manifest. For a first-pass aggregate, every byte is downloaded from old
// cloud parts, uploaded into one object, and downloaded again for integrity
// checking; the final pass does the same for the ENTIRE logical file.
// The final pass may be run without any first-pass groups.
func EstimateNetworkCost(parts []Part, finalSize int64, policy Policy) (TrafficEstimate, error) {
	var result TrafficEstimate
	if _, e := PlanFinal(parts, finalSize); e != nil {
		return result, e
	}
	groups, e := PlanFirstPass(parts, policy)
	if e != nil {
		return result, e
	}
	result.InitialUploadBytes = finalSize
	result.FirstPassGroups = len(groups)
	var firstBytes int64
	for _, g := range groups {
		firstBytes, e = checkedAdd(firstBytes, g.Size)
		if e != nil {
			return TrafficEstimate{}, e
		}
	}
	result.FirstPassBytes, e = checkedTriple(firstBytes)
	if e != nil {
		return TrafficEstimate{}, e
	}
	result.FinalPassBytes, e = checkedTriple(finalSize)
	if e != nil {
		return TrafficEstimate{}, e
	}
	result.AdditionalBytes, e = checkedAdd(result.FirstPassBytes, result.FinalPassBytes)
	if e != nil {
		return TrafficEstimate{}, e
	}
	result.TotalBytes, e = checkedAdd(result.InitialUploadBytes, result.AdditionalBytes)
	if e != nil {
		return TrafficEstimate{}, e
	}
	return result, nil
}
