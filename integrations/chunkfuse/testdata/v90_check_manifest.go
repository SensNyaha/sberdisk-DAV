package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		panic("need manifest path")
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var m struct {
		Size    int64
		Blocks  map[string]json.RawMessage
		Records []json.RawMessage
		Pending *json.RawMessage
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		panic(err)
	}
	if m.Size != 8<<20 || len(m.Blocks) != 32 || len(m.Records) != 0 || m.Pending != nil {
		panic(fmt.Sprintf("bad final state: size=%d blocks=%d records=%d pending=%v", m.Size, len(m.Blocks), len(m.Records), m.Pending != nil))
	}
	fmt.Println("V90_32_IMMUTABLE_REMOTE_BLOCKS_CONFIRMED")
}
