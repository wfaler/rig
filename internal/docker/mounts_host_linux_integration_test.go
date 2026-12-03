//go:build integration && linux

package docker

import (
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/require"
)

// requireNativeLinuxEngine skips the test unless the engine runs containers
// on this machine's kernel, which is what host file locks and change
// notifications reaching a bind mount rely on. An engine in a VM (Docker
// Desktop, a remote host, podman machine) reports a different kernel.
func requireNativeLinuxEngine(ctx context.Context, t *testing.T, client *Client) {
	t.Helper()
	info, err := client.cli.Info(ctx)
	require.NoError(t, err, "reading engine info")
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	require.NoError(t, err, "reading this machine's kernel release")
	local := strings.TrimSpace(string(release))
	if info.KernelVersion != local {
		t.Skipf("engine kernel %q is not this machine's %q: locks and change notifications across a VM file share aren't guaranteed",
			info.KernelVersion, local)
	}
}

// hostFlock takes an exclusive flock on path without waiting, returning the
// open file (close it to release) or the error, EWOULDBLOCK when another
// holder has it.
func hostFlock(t *testing.T, path string) (*os.File, error) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	require.NoError(t, err)
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		require.NoError(t, f.Close())
		return nil, err
	}
	return f, nil
}

// isWouldBlock reports whether a flock error means another holder has it.
func isWouldBlock(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK)
}

// watchForWrite starts an inotify watch on dir and returns a function that
// waits up to timeout for a close-after-write or create event on name.
func watchForWrite(t *testing.T, dir, name string) func(timeout time.Duration) bool {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	require.NoError(t, err, "inotify_init")
	t.Cleanup(func() { _ = syscall.Close(fd) })
	_, err = syscall.InotifyAddWatch(fd, dir, syscall.IN_CLOSE_WRITE|syscall.IN_CREATE|syscall.IN_MODIFY)
	require.NoError(t, err, "inotify_add_watch %s", dir)

	return func(timeout time.Duration) bool {
		buf := make([]byte, 64*1024)
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			n, err := syscall.Read(fd, buf)
			if err != nil || n <= 0 {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			if inotifyNames(buf[:n])[name] {
				return true
			}
		}
		return false
	}
}

// inotifyNames returns the file names in a buffer of inotify events.
func inotifyNames(buf []byte) map[string]bool {
	names := map[string]bool{}
	for off := 0; off+syscall.SizeofInotifyEvent <= len(buf); {
		event := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[off]))
		nameLen := int(event.Len)
		start := off + syscall.SizeofInotifyEvent
		end := start + nameLen
		if end > len(buf) {
			break
		}
		names[strings.TrimRight(string(buf[start:end]), "\x00")] = true
		off = end
	}
	return names
}
