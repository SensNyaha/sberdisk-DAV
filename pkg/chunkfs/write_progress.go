package chunkfs

import (
	"context"
	"sync/atomic"
)

// WritePhase reports progress without disclosing paths, offsets, keys,
// request contents or provider errors. It is observational, not admission.
type WritePhase uint32

const (
	WriteLookup WritePhase = iota
	WriteNamespaceLock
	WriteNamespaceGuard
	WriteStageAdmission
	WriteVolumeLock
	WriteRecordCommit
	WritePressureAssemble
	WritePressureIntent
	WritePressureUpload
	WritePressureVerify
	WritePressureCommit
	WritePressurePrune
	WriteReturning
)

func (p WritePhase) String() string {
	switch p {
	case WriteLookup:
		return "namespace_lookup"
	case WriteNamespaceLock:
		return "namespace_io_lock"
	case WriteNamespaceGuard:
		return "namespace_guard"
	case WriteStageAdmission:
		return "stage_admission"
	case WriteVolumeLock:
		return "volume_lock"
	case WriteRecordCommit:
		return "record_commit"
	case WritePressureAssemble:
		return "pressure_assemble"
	case WritePressureIntent:
		return "pressure_intent"
	case WritePressureUpload:
		return "pressure_upload"
	case WritePressureVerify:
		return "pressure_verify"
	case WritePressureCommit:
		return "pressure_commit"
	case WritePressurePrune:
		return "pressure_prune"
	case WriteReturning:
		return "returning"
	default:
		return "unknown"
	}
}

type writeProgressKey struct{}

// WriteProgress is a request-local atomic snapshot, safe for a watchdog
// reading while the request holds a namespace or volume mutex.
type WriteProgress struct {
	phase atomic.Uint32
}

func WithWriteProgress(ctx context.Context) (context.Context, *WriteProgress) {
	p := new(WriteProgress)
	return context.WithValue(ctx, writeProgressKey{}, p), p
}

func (p *WriteProgress) Phase() WritePhase {
	return WritePhase(p.phase.Load())
}

// MarkWritePhase has no effect on uninstrumented calls. Context.WithoutCancel
// retains the tracker through the bounded, single-attempt commit context.
func MarkWritePhase(ctx context.Context, phase WritePhase) {
	if p, ok := ctx.Value(writeProgressKey{}).(*WriteProgress); ok {
		p.phase.Store(uint32(phase))
	}
}
