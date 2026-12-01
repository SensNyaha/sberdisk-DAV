//go:build linux

package main

import (
	"errors"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

// Confirmed queue state alone is not evidence that the SDK intent was
// retired. Exact-ID absence is necessary but not sufficient.
func TestCompletionPurgeRejectsInconsistentObservations(t *testing.T) {
	const key = "chunkfs/source"
	done := sdk.PurgeObservation{ExpectedAbsent: true, AttemptRecorded: true, CompletionRecorded: true}
	untouched := sdk.PurgeObservation{ExpectedInTrash: true}
	for _, tc := range []struct {
		name, state string
		obs         sdk.PurgeObservation
		change      func(*sdk.PurgeObservation)
		valid       bool
	}{
		{"complete", "confirmed", done, nil, true},
		{"exact ID gone with later path reuse", "confirmed", done, func(o *sdk.PurgeObservation) { o.PathReused = true }, true},
		{"no attempt", "confirmed", done, func(o *sdk.PurgeObservation) { o.AttemptRecorded = false }, false},
		{"pending", "confirmed", done, func(o *sdk.PurgeObservation) { o.PendingRecorded = true }, false},
		{"pending digest", "confirmed", done, func(o *sdk.PurgeObservation) { o.PendingPathDigest = "intent" }, false},
		{"in Trash", "confirmed", done, func(o *sdk.PurgeObservation) { o.ExpectedInTrash = true }, false},
		{"active", "confirmed", done, func(o *sdk.PurgeObservation) { o.ExpectedStillActive = true }, false},
		{"untouched", "", untouched, nil, true},
		{"untouched contradiction", "", untouched, func(o *sdk.PurgeObservation) { o.ExpectedAbsent = true }, false},
		{"untouched digest", "", untouched, func(o *sdk.PurgeObservation) { o.PendingPathDigest = "intent" }, false},
		{"uncertain attempt stays recoverable", "intent", sdk.PurgeObservation{ExpectedAbsent: true, AttemptRecorded: true, PendingRecorded: true, PendingPathDigest: "intent"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := tc.obs
			if tc.change != nil {
				tc.change(&obs)
			}
			tx := &completionPurgeTx{Plan: completionPurgePlan{Sources: []completionGCObject{{Key: key}}}, Attempts: map[string]string{key: tc.state}}
			err := validatePurgeStates(tx, map[string]sdk.PurgeObservation{key: obs})
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, chunkfs.ErrPending) {
				t.Fatal(err)
			}
		})
	}
}
