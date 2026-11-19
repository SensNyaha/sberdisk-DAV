module example.com/go-sberdisk-chunkfuse

go 1.26.0

require (
	example.com/go-sberdisk v0.0.0
	github.com/hanwen/go-fuse/v2 v2.10.1
	golang.org/x/sys v0.48.0
)

replace example.com/go-sberdisk => ../..
