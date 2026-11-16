//go:build linux

package main

import (
	"encoding/json"
	"math"
	"testing"
)

func stagedManifest() manifest {
	return manifest{Size: fixtureBytes, BlockBytes: blockBytes, Blocks: map[string]json.RawMessage{"0": json.RawMessage(`{}`)}, Records: []record{{Block: 1, Length: blockBytes}, {Block: 2, Length: blockBytes}}}
}

func TestV113CrashPointRefusesUnsafeOrIncompleteStates(t *testing.T) {
	if err := validateManifest(stagedManifest(), true); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*manifest){
		func(m *manifest) { p := json.RawMessage(`{}`); m.Pending = &p },
		func(m *manifest) { m.Records[1].Length-- },
		func(m *manifest) { m.Records[1].Offset = 1 },
		func(m *manifest) { m.Records[1].Offset = math.MaxInt64 },
		func(m *manifest) {
			m.Records = []record{{Block: 1, Length: blockBytes}, {Block: 2, Length: blockBytes / 2}, {Block: 2, Length: blockBytes / 2}}
		},
		func(m *manifest) { m.Records[0].Block = 0 },
		func(m *manifest) { m.Blocks["1"] = json.RawMessage(`{}`) },
		func(m *manifest) { m.Size-- },
	} {
		m := stagedManifest()
		change(&m)
		if validateManifest(m, true) == nil {
			t.Fatal("unsafe state admitted for process kill")
		}
	}
}

func TestV113CleanStateRequiresEveryRemoteBlockAndNoDirtyRecords(t *testing.T) {
	m := stagedManifest()
	m.Records = nil
	m.Blocks["1"] = json.RawMessage(`{}`)
	m.Blocks["2"] = json.RawMessage(`{}`)
	if err := validateManifest(m, false); err != nil {
		t.Fatal(err)
	}
	delete(m.Blocks, "2")
	m.Blocks["3"] = json.RawMessage(`{}`)
	if validateManifest(m, false) == nil {
		t.Fatal("wrong block indices admitted as recovered")
	}
}
