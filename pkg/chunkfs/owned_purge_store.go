package chunkfs

import (
	"context"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// OwnedPurgeStore is deliberately separate from path-only cleanup. Recovery
// and inspection work without a writer; every operation retains admission.
type OwnedPurgeStore interface {
	InspectOwnedPurge(context.Context, string, ObjectIdentity, string) (sdk.PurgeObservation, error)
	PurgeOwned(context.Context, string, ObjectIdentity) error
	RecoverOwnedPurge(context.Context, string, ObjectIdentity, string) (sdk.PurgeObservation, error)
	ReadQuota(context.Context) (QuotaSnapshot, error)
}

// PurgeAndConfirmOwned completes an exact purge and verifies its durable
// provider absence proof. An existing uncertain intent must still use the
// separate GET-only recovery path.
func PurgeAndConfirmOwned(ctx context.Context, store OwnedPurgeStore, key string, expected ObjectIdentity, journal string) error {
	if ctx == nil || store == nil {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Only the concrete stores below can combine the calls. An embedding
	// store may override PurgeOwned or InspectOwnedPurge.
	switch s := store.(type) {
	case *SberDiskAdapter:
		return s.purgeAndConfirmOwned(ctx, key, expected, journal)
	case *TransferBudget:
		return s.purgeAndConfirmOwned(ctx, key, expected, journal)
	case *NetworkStore:
		return s.purgeAndConfirmOwned(ctx, key, expected, journal)
	}
	if err := store.PurgeOwned(ctx, key, expected); err != nil {
		return err
	}
	obs, err := store.InspectOwnedPurge(ctx, key, expected, journal)
	if err == nil && !ConfirmedOwnedPurge(obs) {
		return ErrPending
	}
	return err
}

// ConfirmedOwnedPurge requires both durable receipts, exact absence and
// no remaining intent. Path reuse alone is not a contradiction: the
// observation concerns the original ID, not a later object at that path.
func ConfirmedOwnedPurge(obs sdk.PurgeObservation) bool {
	return obs.AttemptRecorded && obs.CompletionRecorded && obs.ExpectedAbsent &&
		!obs.PendingRecorded && obs.PendingPathDigest == "" &&
		!obs.ExpectedStillActive && !obs.ExpectedInTrash
}

// UntouchedOwnedPurge requires exact Trash presence without any prior
// purge evidence or a conflicting active identity.
func UntouchedOwnedPurge(obs sdk.PurgeObservation) bool {
	return obs.ExpectedInTrash && !obs.ExpectedAbsent && !obs.ExpectedStillActive &&
		!obs.PathReused && !obs.AttemptRecorded && !obs.CompletionRecorded &&
		!obs.PendingRecorded && obs.PendingPathDigest == ""
}

// UntouchedPurgeBatchInspector verifies exact unattempted purge candidates
// through one provider Trash listing and carries no mutation authority.
type UntouchedPurgeBatchInspector interface {
	SupportsUntouchedPurgeBatch() bool
	InspectUntouchedPurgeBatch(context.Context, []GCRemovalTarget, string) ([]sdk.PurgeObservation, error)
}

// ConfirmedPurgeBatchInspector checks durable purge receipts and current
// provider absence together. It carries no recovery or mutation authority.
type ConfirmedPurgeBatchInspector interface {
	SupportsConfirmedPurgeBatch() bool
	InspectConfirmedPurgeBatch(context.Context, []GCRemovalTarget, string) ([]sdk.PurgeObservation, error)
}

func (s *SberDiskAdapter) SupportsUntouchedPurgeBatch() bool {
	return s != nil && s.client != nil
}

func (s *SberDiskAdapter) SupportsConfirmedPurgeBatch() bool {
	return s.SupportsUntouchedPurgeBatch()
}

func (s *SberDiskAdapter) InspectUntouchedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	return s.inspectPurgeBatch(ctx, targets, journal, false)
}

func (s *SberDiskAdapter) InspectConfirmedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	return s.inspectPurgeBatch(ctx, targets, journal, true)
}

func (s *SberDiskAdapter) inspectPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string, confirmed bool) ([]sdk.PurgeObservation, error) {
	if !s.SupportsUntouchedPurgeBatch() || ctx == nil || len(targets) == 0 || len(targets) > 64 {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cloud := make([]sdk.OwnedSoftDeleteTarget, 0, len(targets))
	for _, target := range targets {
		full, err := s.purgeTarget(target.Key, target.Identity)
		if err != nil {
			return nil, err
		}
		cloud = append(cloud, sdk.OwnedSoftDeleteTarget{FullPath: full, ID: target.Identity.ID, Size: target.Identity.Size})
	}
	if confirmed {
		return s.client.InspectConfirmedTrashPurgeBatch(ctx, s.sandbox, journal, cloud)
	}
	return s.client.InspectUntouchedTrashPurgeBatch(ctx, s.sandbox, journal, cloud)
}

func (b *TransferBudget) SupportsUntouchedPurgeBatch() bool {
	if b == nil {
		return false
	}
	s, ok := b.underlying.(UntouchedPurgeBatchInspector)
	return ok && s.SupportsUntouchedPurgeBatch()
}

func (b *TransferBudget) InspectUntouchedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	if ctx == nil || !b.SupportsUntouchedPurgeBatch() || len(targets) == 0 || len(targets) > 64 {
		return nil, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return nil, err
	}
	return b.underlying.(UntouchedPurgeBatchInspector).InspectUntouchedPurgeBatch(ctx, targets, journal)
}

func (b *TransferBudget) SupportsConfirmedPurgeBatch() bool {
	if b == nil {
		return false
	}
	s, ok := b.underlying.(ConfirmedPurgeBatchInspector)
	return ok && s.SupportsConfirmedPurgeBatch()
}

func (b *TransferBudget) InspectConfirmedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	if ctx == nil || !b.SupportsConfirmedPurgeBatch() || len(targets) == 0 || len(targets) > 64 {
		return nil, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return nil, err
	}
	return b.underlying.(ConfirmedPurgeBatchInspector).InspectConfirmedPurgeBatch(ctx, targets, journal)
}

func (s *NetworkStore) SupportsUntouchedPurgeBatch() bool {
	if s == nil {
		return false
	}
	batch, ok := s.underlying.(UntouchedPurgeBatchInspector)
	return ok && batch.SupportsUntouchedPurgeBatch()
}

func (s *NetworkStore) InspectUntouchedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	if ctx == nil || !s.SupportsUntouchedPurgeBatch() || len(targets) == 0 || len(targets) > 64 {
		return nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.underlying.(UntouchedPurgeBatchInspector).InspectUntouchedPurgeBatch(ctx, targets, journal)
}

func (s *NetworkStore) SupportsConfirmedPurgeBatch() bool {
	if s == nil {
		return false
	}
	batch, ok := s.underlying.(ConfirmedPurgeBatchInspector)
	return ok && batch.SupportsConfirmedPurgeBatch()
}

func (s *NetworkStore) InspectConfirmedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	if ctx == nil || !s.SupportsConfirmedPurgeBatch() || len(targets) == 0 || len(targets) > 64 {
		return nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.underlying.(ConfirmedPurgeBatchInspector).InspectConfirmedPurgeBatch(ctx, targets, journal)
}

func (s *SberDiskAdapter) purgeTarget(key string, expected ObjectIdentity) (string, error) {
	if s == nil || s.client == nil {
		return "", ErrInvalid
	}
	if !validReviewedChunkKey(key) || expected.ID <= 0 || expected.Size <= 0 || expected.Size > s.maxChunk {
		return "", ErrInvalid
	}
	return s.target(key)
}
func (s *SberDiskAdapter) InspectOwnedPurge(ctx context.Context, key string, expected ObjectIdentity, journal string) (sdk.PurgeObservation, error) {
	full, err := s.purgeTarget(key, expected)
	if err != nil {
		return sdk.PurgeObservation{}, err
	}
	return s.client.InspectOwnedTrashPurge(ctx, s.sandbox, journal, full, expected.ID, expected.Size)
}
func (s *SberDiskAdapter) RecoverOwnedPurge(ctx context.Context, key string, expected ObjectIdentity, journal string) (sdk.PurgeObservation, error) {
	full, err := s.purgeTarget(key, expected)
	if err != nil {
		return sdk.PurgeObservation{}, err
	}
	return s.client.RecoverOwnedTrashPurge(ctx, s.sandbox, journal, full, expected.ID, expected.Size)
}
func (s *SberDiskAdapter) PurgeOwned(ctx context.Context, key string, expected ObjectIdentity) error {
	full, err := s.purgeTarget(key, expected)
	if err != nil {
		return err
	}
	if s.writer == nil {
		return ErrInvalid
	}
	return s.writer.PurgeTrashedOwned(ctx, full, expected.ID, expected.Size, true)
}

func (s *SberDiskAdapter) purgeAndConfirmOwned(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	if s == nil || s.writer == nil {
		return ErrInvalid
	}
	if err := s.writer.CheckUploadJournalBinding(s.sandbox, journal); err != nil {
		return err
	}
	// The SDK already confirms Trash absence, rechecks the original parent
	// after that scan, and commits the absent receipt before returning nil.
	return s.PurgeOwned(ctx, key, expected)
}

func (b *TransferBudget) ownedPurge(ctx context.Context) (OwnedPurgeStore, error) {
	if b == nil || ctx == nil {
		return nil, ErrInvalid
	}
	s, ok := b.underlying.(OwnedPurgeStore)
	if !ok {
		return nil, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return nil, err
	}
	return s, nil
}
func (b *TransferBudget) InspectOwnedPurge(ctx context.Context, key string, expected ObjectIdentity, journal string) (sdk.PurgeObservation, error) {
	s, err := b.ownedPurge(ctx)
	if err != nil {
		return sdk.PurgeObservation{}, err
	}
	return s.InspectOwnedPurge(ctx, key, expected, journal)
}
func (b *TransferBudget) RecoverOwnedPurge(ctx context.Context, key string, expected ObjectIdentity, journal string) (sdk.PurgeObservation, error) {
	s, err := b.ownedPurge(ctx)
	if err != nil {
		return sdk.PurgeObservation{}, err
	}
	return s.RecoverOwnedPurge(ctx, key, expected, journal)
}
func (b *TransferBudget) PurgeOwned(ctx context.Context, key string, expected ObjectIdentity) error {
	s, err := b.ownedPurge(ctx)
	if err != nil {
		return err
	}
	return s.PurgeOwned(ctx, key, expected)
}
func (b *TransferBudget) purgeAndConfirmOwned(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	if b == nil || ctx == nil {
		return ErrInvalid
	}
	s, ok := b.underlying.(OwnedPurgeStore)
	if !ok {
		return ErrInvalid
	}
	// Charge the effect and proof before the single possible POST.
	if err := b.reserveOperations(ctx, 0, 2); err != nil {
		return err
	}
	return PurgeAndConfirmOwned(ctx, s, key, expected, journal)
}
func (b *TransferBudget) ReadQuota(ctx context.Context) (QuotaSnapshot, error) {
	s, err := b.ownedPurge(ctx)
	if err != nil {
		return QuotaSnapshot{}, err
	}
	return s.ReadQuota(ctx)
}
func (s *NetworkStore) ownedPurge(ctx context.Context) (OwnedPurgeStore, func(), error) {
	if s == nil || ctx == nil {
		return nil, nil, ErrInvalid
	}
	underlying, ok := s.underlying.(OwnedPurgeStore)
	if !ok {
		return nil, nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	return underlying, release, err
}
func (s *NetworkStore) InspectOwnedPurge(ctx context.Context, key string, expected ObjectIdentity, journal string) (sdk.PurgeObservation, error) {
	underlying, release, err := s.ownedPurge(ctx)
	if err != nil {
		return sdk.PurgeObservation{}, err
	}
	defer release()
	return underlying.InspectOwnedPurge(ctx, key, expected, journal)
}
func (s *NetworkStore) RecoverOwnedPurge(ctx context.Context, key string, expected ObjectIdentity, journal string) (sdk.PurgeObservation, error) {
	underlying, release, err := s.ownedPurge(ctx)
	if err != nil {
		return sdk.PurgeObservation{}, err
	}
	defer release()
	return underlying.RecoverOwnedPurge(ctx, key, expected, journal)
}
func (s *NetworkStore) PurgeOwned(ctx context.Context, key string, expected ObjectIdentity) error {
	underlying, release, err := s.ownedPurge(ctx)
	if err != nil {
		return err
	}
	defer release()
	return underlying.PurgeOwned(ctx, key, expected)
}
func (s *NetworkStore) purgeAndConfirmOwned(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	underlying, release, err := s.ownedPurge(ctx)
	if err != nil {
		return err
	}
	defer release()
	return PurgeAndConfirmOwned(ctx, underlying, key, expected, journal)
}
func (s *NetworkStore) ReadQuota(ctx context.Context) (QuotaSnapshot, error) {
	underlying, release, err := s.ownedPurge(ctx)
	if err != nil {
		return QuotaSnapshot{}, err
	}
	defer release()
	return underlying.ReadQuota(ctx)
}
