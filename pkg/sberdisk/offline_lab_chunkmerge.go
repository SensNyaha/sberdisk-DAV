//go:build sberdisk_offline_lab

package sberdisk

// NewOfflineLabClientAndWriter exists ONLY under the explicit offline-lab
// build tag. It exposes the same loopback-restricted SDK client used by the
// test writer, enabling true HTTP multipart+download integration tests.
func NewOfflineLabClientAndWriter(root, journalDir, endpoint string) (*Client, *SandboxWriter, error) {
	w, err := NewOfflineLabWriter(root, journalDir, endpoint)
	if err != nil {
		return nil, nil, err
	}
	return w.c, w, nil
}
