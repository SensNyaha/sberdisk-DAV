package chunkmerge

import (
	"errors"
	"math"
	"strconv"
	"testing"
)

func TestTrafficEstimate80GiBAndSkipFirstPass(t *testing.T) {
	const chunk int64 = 20 << 20
	const count = 4096
	parts := make([]Part, 0, count)
	digest := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for i := 0; i < count; i++ {
		parts = append(parts, Part{ID: "part-" + strconv.Itoa(i), Offset: int64(i) * chunk, Size: chunk, SHA256: digest, Verified: true})
	}
	total := int64(count) * chunk
	plan, e := EstimateNetworkCost(parts, total, Policy{MinParts: 100, MaxParts: 512, MaxBytes: 512 * chunk})
	if e != nil {
		t.Fatal(e)
	}
	if plan.FirstPassGroups != 8 || plan.InitialUploadBytes != 80<<30 ||
		plan.FirstPassBytes != 240<<30 || plan.FinalPassBytes != 240<<30 || plan.TotalBytes != 560<<30 {
		t.Fatalf("invalid two-pass traffic: %+v", plan)
	}
	one, e := EstimateNetworkCost(parts, total, Policy{MinParts: 4097, MaxParts: 4097, MaxBytes: total})
	if e != nil {
		t.Fatal(e)
	}
	if one.FirstPassGroups != 0 || one.TotalBytes != 320<<30 {
		t.Fatalf("unnecessary first pass was not skipped: %+v", one)
	}
}
func TestLargePolicyDoesNotPreallocateHugePartArray(t *testing.T) {
	digest := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	p := []Part{
		{ID: "one", Offset: 0, Size: 1, SHA256: digest, Verified: true},
		{ID: "two", Offset: 1, Size: 1, SHA256: digest, Verified: true},
	}
	groups, e := PlanFirstPass(p, Policy{MinParts: 2, MaxParts: math.MaxInt32, MaxBytes: 100})
	if e != nil || len(groups) != 1 {
		t.Fatalf("large max-parts unexpectedly failed: %v groups=%d", e, len(groups))
	}
	if _, e = checkedTriple(math.MaxInt64); !errors.Is(e, ErrTrafficOverflow) {
		t.Fatal("overflow was not rejected")
	}
}
