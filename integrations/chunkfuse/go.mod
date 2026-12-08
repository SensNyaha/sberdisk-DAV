module github.com/SensNyaha/sberdisk-DAV/integrations/chunkfuse

go 1.26.0

require (
	github.com/SensNyaha/sberdisk-DAV v0.0.0
	github.com/hanwen/go-fuse/v2 v2.10.1
	golang.org/x/sys v0.48.0
)

replace github.com/SensNyaha/sberdisk-DAV => ../..
