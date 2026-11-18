//go:build linux

package main

import (
	"crypto/sha256"
	"encoding/hex"
)

// A revision closes a prefix of the SAME cumulative admission list. Original
// policy hashes remain the authority for their old txs; rotation never starts
// a second zero-spend ledger or reassigns an old receipt to a new policy.
type cleanupPolicyRevision struct {
	PolicySHA256, PrefixSHA256 string
	Policy                     completionCleanupPolicy
	Admissions                 int
}
type purgePolicyRevision struct {
	PolicySHA256, PrefixSHA256 string
	Policy                     completionOwnerPurgePolicy
	Admissions                 int
}

func admissionPrefixes[T any](kind string, records []T) ([]string, error) {
	h := sha256.Sum256([]byte("sberdisk-policy-admission-prefix-v1\x00" + kind))
	out := []string{hex.EncodeToString(h[:])}
	for _, r := range records {
		d, e := reviewDigest(r)
		if e != nil {
			return nil, e
		}
		h = sha256.Sum256([]byte(out[len(out)-1] + "\x00" + d))
		out = append(out, hex.EncodeToString(h[:]))
	}
	return out, nil
}
func samePolicyBinding(a, b completionCleanupOwnedPolicy) bool {
	return a.State == b.State && a.Queue == b.Queue && a.Scope == b.Scope && a.QueueID == b.QueueID
}
func nondecreasingPolicyLimits(a, b completionCleanupOwnedPolicy) bool {
	return samePolicyBinding(a, b) && b.MaxJobs >= a.MaxJobs && b.MaxSourceObjects >= a.MaxSourceObjects && b.MaxSourceBytes >= a.MaxSourceBytes
}
func largerPolicyLimits(a, b completionCleanupOwnedPolicy) bool {
	return nondecreasingPolicyLimits(a, b) && (b.MaxJobs > a.MaxJobs || b.MaxSourceObjects > a.MaxSourceObjects || b.MaxSourceBytes > a.MaxSourceBytes)
}

func (l ownedCleanupLedger) historyValid() bool {
	if l.Version == 1 {
		return len(l.History) == 0
	}
	if l.Version != 2 || len(l.History) == 0 || len(l.History) > 64 {
		return false
	}
	prefix, e := admissionPrefixes("gc", l.Admissions)
	if e != nil {
		return false
	}
	seen := map[string]bool{l.PolicySHA256: true}
	last := 0
	for i, r := range l.History {
		b, e := cleanupPolicyBytes(r.Policy)
		h := sha256.Sum256(b)
		if e != nil || !r.Policy.owned() || !r.Policy.valid() || hex.EncodeToString(h[:]) != r.PolicySHA256 || seen[r.PolicySHA256] || r.Admissions < last || r.Admissions > len(l.Admissions) || r.PrefixSHA256 != prefix[r.Admissions] {
			return false
		}
		next := l.Policy
		if i+1 < len(l.History) {
			next = l.History[i+1].Policy
		}
		if next.Owned == nil || !largerPolicyLimits(*r.Policy.Owned, *next.Owned) {
			return false
		}
		objects, bytes := 0, int64(0)
		for _, a := range l.Admissions[:r.Admissions] {
			objects += a.Plan.SourceObjects
			bytes += a.Plan.SourceBytes
		}
		if r.Admissions > r.Policy.Owned.MaxJobs || objects > r.Policy.Owned.MaxSourceObjects || bytes > r.Policy.Owned.MaxSourceBytes {
			return false
		}
		seen[r.PolicySHA256] = true
		last = r.Admissions
	}
	return true
}
func (l ownedCleanupLedger) policyForAdmission(i int) string {
	for _, r := range l.History {
		if i < r.Admissions {
			return r.PolicySHA256
		}
	}
	return l.PolicySHA256
}
func (l ownedCleanupLedger) hasPolicy(sha string) bool {
	if l.PolicySHA256 == sha {
		return true
	}
	for _, r := range l.History {
		if r.PolicySHA256 == sha {
			return true
		}
	}
	return false
}

func (l ownerPurgeLedger) historyValid() bool {
	if l.Version == 1 {
		return len(l.History) == 0
	}
	if l.Version != 2 || len(l.History) == 0 || len(l.History) > 64 {
		return false
	}
	prefix, e := admissionPrefixes("purge", l.Admissions)
	if e != nil {
		return false
	}
	seen := map[string]bool{l.PolicySHA256: true}
	last := 0
	for i, r := range l.History {
		b, e := ownerPurgePolicyBytes(r.Policy)
		h := sha256.Sum256(b)
		if e != nil || !r.Policy.valid() || hex.EncodeToString(h[:]) != r.PolicySHA256 || seen[r.PolicySHA256] || r.Admissions < last || r.Admissions > len(l.Admissions) || r.PrefixSHA256 != prefix[r.Admissions] {
			return false
		}
		next := l.Policy
		if i+1 < len(l.History) {
			next = l.History[i+1].Policy
		}
		if !nondecreasingPolicyLimits(r.Policy.Owned, next.Owned) {
			return false
		}
		objects, bytes := 0, int64(0)
		for _, a := range l.Admissions[:r.Admissions] {
			objects += a.Plan.SourceObjects
			bytes += a.Plan.SourceBytes
		}
		if r.Admissions > r.Policy.Owned.MaxJobs || objects > r.Policy.Owned.MaxSourceObjects || bytes > r.Policy.Owned.MaxSourceBytes {
			return false
		}
		seen[r.PolicySHA256] = true
		last = r.Admissions
	}
	return true
}
func (l ownerPurgeLedger) policyForAdmission(i int) string {
	for _, r := range l.History {
		if i < r.Admissions {
			return r.PolicySHA256
		}
	}
	return l.PolicySHA256
}
func (l ownerPurgeLedger) policy(sha string) (completionOwnerPurgePolicy, bool) {
	if l.PolicySHA256 == sha {
		return l.Policy, true
	}
	for _, r := range l.History {
		if r.PolicySHA256 == sha {
			return r.Policy, true
		}
	}
	return completionOwnerPurgePolicy{}, false
}
