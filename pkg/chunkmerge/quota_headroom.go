package chunkmerge

// quotaHasPhysicalHeadroom checks a conservative, overflow-safe free-space
// lower bound. Existing stages' entire logical reservations are subtracted,
// even if their bytes are already physically committed: this intentionally
// double-counts allocated bytes to protect from unknown future writes.
// This is still a snapshot, not an OS-enforced filesystem reservation.
func quotaHasPhysicalHeadroom(available, reserved, next, minFree, overhead int64) bool {
	if available < 0 || reserved < 0 || next <= 0 || minFree < 0 || overhead < 0 {
		return false
	}
	if minFree > available {
		return false
	}
	remaining := available - minFree
	if reserved > remaining {
		return false
	}
	remaining -= reserved
	if next > remaining {
		return false
	}
	remaining -= next
	return overhead <= remaining
}
