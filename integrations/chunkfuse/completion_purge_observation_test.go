//go:build linux

package main

import (
	"errors"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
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
		allowRetain bool
		valid       bool
	}{
		{"complete", "confirmed", done, nil, false, true},
		{"exact ID gone with later path reuse", "confirmed", done, func(o *sdk.PurgeObservation) { o.PathReused = true }, false, true},
		{"no attempt", "confirmed", done, func(o *sdk.PurgeObservation) { o.AttemptRecorded = false }, false, false},
		{"pending", "confirmed", done, func(o *sdk.PurgeObservation) { o.PendingRecorded = true }, false, false},
		{"pending digest", "confirmed", done, func(o *sdk.PurgeObservation) { o.PendingPathDigest = "intent" }, false, false},
		{"in Trash", "confirmed", done, func(o *sdk.PurgeObservation) { o.ExpectedInTrash = true }, false, false},
		{"active", "confirmed", done, func(o *sdk.PurgeObservation) { o.ExpectedStillActive = true }, false, false},
		{"untouched", "", untouched, nil, false, true},
		{"untouched contradiction", "", untouched, func(o *sdk.PurgeObservation) { o.ExpectedAbsent = true }, false, false},
		{"untouched digest", "", untouched, func(o *sdk.PurgeObservation) { o.PendingPathDigest = "intent" }, false, false},
		{"intent retained only in explicit GET recovery", "intent", untouched, nil, true, true},
		{"intent without recovery remains blocked", "intent", untouched, nil, false, false},
		{"retained still in trash", "retained", untouched, nil, false, true},
		{"retained with attempt is unresolved", "retained", untouched, func(o *sdk.PurgeObservation) { o.AttemptRecorded = true }, false, false},
		{"retained with pending is unresolved", "retained", untouched, func(o *sdk.PurgeObservation) { o.PendingRecorded = true }, false, false},
		{"retained active is inconsistent", "retained", untouched, func(o *sdk.PurgeObservation) { o.ExpectedStillActive = true }, false, false},
		{"retained absent is inconsistent", "retained", untouched, func(o *sdk.PurgeObservation) { o.ExpectedInTrash = false; o.ExpectedAbsent = true }, false, false},
		{"uncertain attempt stays recoverable", "intent", sdk.PurgeObservation{ExpectedAbsent: true, AttemptRecorded: true, PendingRecorded: true, PendingPathDigest: "intent"}, nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := tc.obs
			if tc.change != nil {
				tc.change(&obs)
			}
			tx := &completionPurgeTx{Plan: completionPurgePlan{Sources: []completionGCObject{{Key: key}}}, Attempts: map[string]string{key: tc.state}}
			err := validatePurgeStates(tx, map[string]sdk.PurgeObservation{key: obs}, tc.allowRetain)
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, chunkfs.ErrPending) {
				t.Fatal(err)
			}
		})
	}
}
