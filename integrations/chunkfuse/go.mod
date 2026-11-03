module example.com/go-sberdisk-chunkfuse

go 1.26.0

require (
	example.com/go-sberdisk v0.0.0
	github.com/hanwen/go-fuse/v2 v2.10.1
)

require golang.org/x/sys v0.48.0 // indirect

replace example.com/go-sberdisk => ../..
