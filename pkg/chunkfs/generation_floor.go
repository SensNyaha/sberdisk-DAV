package chunkfs

import "context"

// AdvanceGenerationFloor changes only the local sequence of an exclusively
// owned Volume. A caller restoring a reviewed checkpoint copy must choose a
// floor above every generation already used by other actors in that scope.
// This method cannot establish that external high-water mark. It rechecks
// the exact canonical manifest digest and makes no Store call.
func (v *Volume) AdvanceGenerationFloor(ctx context.Context, expectedManifestSHA string, floor uint64) error {
	if ctx == nil || !validDigest(expectedManifestSHA) {
		return ErrInvalid
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(); err != nil {
		return err
	}
	if v.streamReaders != 0 {
		return ErrBusy
	}
	if floor <= v.m.Seq || floor >= ^uint64(0)-1 {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := v.manifestStateSHA()
	if err != nil {
		return err
	}
	stored, err := v.persistedManifestSHA256()
	if err != nil {
		return err
	}
	if current != expectedManifestSHA || stored != current {
		return ErrPending
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m := v.m
	m.Seq = floor
	return v.save(m)
}
