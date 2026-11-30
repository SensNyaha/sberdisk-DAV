package sberdisk

import "context"

// CheckCleanupReady is local, point-in-time admission for a cooperating
// exclusive owner. A verified final does not retire an unknown SDK session.
// It never clears a marker, contacts the provider or authorizes POST replay;
// callers must still hold their namespace/Volume locks and durable GC intent.
func (w *SandboxWriter) CheckCleanupReady(ctx context.Context) error {
	if ctx == nil {
		return ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil || w.journal == nil {
		return ErrSandboxUploadJournalRequired
	}
	w.inflightMu.Lock()
	busy := len(w.inflight) != 0 || len(w.uncertain) != 0
	w.inflightMu.Unlock()
	if busy {
		return ErrSandboxUploadOutcomeUncertain
	}
	pending, err := w.journal.hasAnyPending(ctx)
	if err != nil {
		return err
	}
	if pending {
		return ErrSandboxUploadOutcomeUncertain
	}
	return nil
}
