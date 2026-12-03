//go:build integration && !linux

package docker

import (
	"context"
	"os"
	"testing"
	"time"
)

// requireNativeLinuxEngine skips the test: off Linux the engine runs in a VM,
// and file locks and change notifications across its file share aren't
// guaranteed.
func requireNativeLinuxEngine(_ context.Context, t *testing.T, _ *Client) {
	t.Helper()
	t.Skip("needs a native Linux engine: locks and change notifications across a VM file share aren't guaranteed")
}

// hostFlock is never reached off Linux (requireNativeLinuxEngine skips first).
func hostFlock(t *testing.T, _ string) (*os.File, error) {
	t.Helper()
	t.Skip("needs a native Linux engine")
	return nil, nil
}

// isWouldBlock is never reached off Linux.
func isWouldBlock(error) bool { return false }

// watchForWrite is never reached off Linux.
func watchForWrite(t *testing.T, _, _ string) func(time.Duration) bool {
	t.Helper()
	t.Skip("needs a native Linux engine")
	return nil
}
