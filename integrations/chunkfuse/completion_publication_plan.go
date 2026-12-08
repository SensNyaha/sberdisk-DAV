//go:build linux

package main

import (
	"context"
	"io"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func publicationForGCFile(f completionGCFile) chunkfs.Publication {
	return chunkfs.Publication{VolumeID: f.VolumeID, Key: f.Final.Key, Size: f.Final.Identity.Size, SHA256: f.Final.SHA256}
}

func reviewedFinalCeiling(p completionGCPlan) int64 {
	if p.PublicationProtocol == 1 && p.PublicationPrefix == ordinaryPublicationPrefix {
		return chunkfs.MaxLivePublicationBytes
	}
	return chunkfs.DefaultLiveObjectMax
}

// Optional fields preserve the canonical encoding of every legacy plan.
// A new ordinary context is explicit and old strict plan decoders refuse it.
func validPublicationPlan(p completionGCPlan) bool {
	if p.PublicationProtocol == 0 && p.PublicationPrefix == "" {
		for _, file := range p.Files {
			if file.PublicationOwnerSHA256 != "" {
				return false
			}
		}
		return true
	}
	if p.PublicationProtocol != 1 || p.PublicationPrefix != ordinaryPublicationPrefix {
		return false
	}
	for _, file := range p.Files {
		if file.Final.Key != p.PublicationPrefix+"/"+file.File || p.Backend == "sberdisk" && len(file.Final.Key) > 220 {
			return false
		}
		owner, err := publicationForGCFile(file).OwnerSHA256()
		if err != nil || owner != file.PublicationOwnerSHA256 {
			return false
		}
	}
	return true
}

func namespaceMatchesPublicationPlan(n *namespace, p completionGCPlan) bool {
	if !validPublicationPlan(p) {
		return false
	}
	if n.publicationPrefix == "" {
		return p.PublicationProtocol == 0 && p.PublicationPrefix == ""
	}
	return p.PublicationProtocol == 1 && p.PublicationPrefix == n.publicationPrefix
}

func openGCFinal(ctx context.Context, store chunkfs.Store, p completionGCPlan, file completionGCFile) (io.ReadCloser, error) {
	if !validPublicationPlan(p) {
		return nil, errNSInvalid
	}
	if p.PublicationProtocol == 1 {
		proof := publicationForGCFile(file)
		owner, err := proof.OwnerSHA256()
		if err != nil || owner != file.PublicationOwnerSHA256 {
			return nil, errNSInvalid
		}
		backend, ok := store.(chunkfs.PublicationStore)
		if !ok {
			return nil, chunkfs.ErrInvalid
		}
		return backend.OpenPublished(ctx, proof)
	}
	backend, ok := store.(chunkfs.FinalStore)
	if !ok {
		return nil, chunkfs.ErrInvalid
	}
	return backend.OpenFinal(ctx, file.Final.Key)
}
