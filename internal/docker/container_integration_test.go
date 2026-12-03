//go:build integration

package docker

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// engineImage is a small image the local engine is expected to have or be able
// to pull; it only needs a shell.
const engineImage = "debian:bookworm-slim"

// hostBindSources returns the engine socket and a work directory to use as
// bind sources. The engine resolves bind sources on its own host, so inside a
// rig container (RIG_HOST_WORKDIR set) neither the container-side socket path
// nor a container-side temp dir names anything on the host: there the socket
// is the one this container itself was created with (found by inspecting it;
// its hostname is its ID) and the work directory is the project's host path.
// Elsewhere they are what rig resolves on the host, and a fresh temp dir.
func hostBindSources(ctx context.Context, t *testing.T, client *Client) (socket, workDir string) {
	t.Helper()
	hostWorkdir := os.Getenv(EnvHostWorkdir)
	if hostWorkdir == "" {
		return HostDockerSocket(), t.TempDir()
	}
	self, err := os.Hostname()
	require.NoError(t, err, "reading this container's hostname")
	socket, err = client.GetDockerSocketHostPath(ctx, self)
	require.NoError(t, err, "inspecting this rig container (%s) for its engine socket mount", self)
	return socket, hostWorkdir
}

// TestCreateContainerMountsResolvedSocket verifies against the real engine
// (Docker or Podman, rootful or rootless) that the socket path resolved by
// HostDockerSocket can actually be bind-mounted and the container started.
// Mounting a socket the engine cannot statfs — the rootless Podman case, where
// /var/run/docker.sock symlinks to the root-owned /run/podman/podman.sock —
// fails container creation with "permission denied". Inside a rig container
// it checks the socket that container was created with instead (see
// hostBindSources).
func TestCreateContainerMountsResolvedSocket(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := New()
	require.NoError(t, err, "creating engine client")
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	require.NoError(t, client.Ping(ctx), "engine must be reachable")

	exists, err := client.ImageExists(ctx, engineImage)
	require.NoError(t, err)
	if !exists {
		t.Skipf("image %s not present locally; pull it to run this test", engineImage)
	}

	hostSocket, workDir := hostBindSources(ctx, t, client)
	require.NotEmpty(t, hostSocket, "no reachable engine socket resolved despite a live engine")

	const name = "rig-integration-socket-test"
	if existing, findErr := client.FindContainer(ctx, name); findErr == nil && existing != "" {
		require.NoError(t, client.RemoveContainer(ctx, existing, true))
	}

	containerID, err := client.CreateContainer(ctx, ContainerConfig{
		ImageRef:             engineImage,
		ContainerName:        name,
		WorkDir:              workDir,
		Command:              []string{"sleep", "60"},
		DockerSocketHostPath: hostSocket,
	})
	require.NoError(t, err, "creating container with socket mount %s", hostSocket)
	t.Cleanup(func() {
		_ = client.RemoveContainer(context.Background(), containerID, true)
	})

	require.NoError(t, client.StartContainer(ctx, containerID), "starting container")

	running, err := client.IsContainerRunning(ctx, containerID)
	require.NoError(t, err)
	assert.True(t, running, "container should be running")

	mounted, err := client.GetDockerSocketHostPath(ctx, containerID)
	require.NoError(t, err)
	assert.Equal(t, hostSocket, mounted, "inspected mount should match the resolved socket")
}

// TestCreateContainerWithoutSocketMount verifies a container still comes up
// when no engine socket is available (DinD simply unavailable inside).
func TestCreateContainerWithoutSocketMount(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := New()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	require.NoError(t, client.Ping(ctx))

	exists, err := client.ImageExists(ctx, engineImage)
	require.NoError(t, err)
	if !exists {
		t.Skipf("image %s not present locally; pull it to run this test", engineImage)
	}

	_, workDir := hostBindSources(ctx, t, client)

	const name = "rig-integration-nosocket-test"
	if existing, findErr := client.FindContainer(ctx, name); findErr == nil && existing != "" {
		require.NoError(t, client.RemoveContainer(ctx, existing, true))
	}

	containerID, err := client.CreateContainer(ctx, ContainerConfig{
		ImageRef:      engineImage,
		ContainerName: name,
		WorkDir:       workDir,
		Command:       []string{"sleep", "60"},
		// DockerSocketHostPath deliberately empty.
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = client.RemoveContainer(context.Background(), containerID, true)
	})

	require.NoError(t, client.StartContainer(ctx, containerID))

	mounted, err := client.GetDockerSocketHostPath(ctx, containerID)
	require.NoError(t, err)
	assert.Empty(t, mounted, "no socket mount should be present")
}

// hostTempDir returns a fresh directory to use as a bind source, as the
// engine's host sees it and as this process sees it. Outside a rig container
// both are a temp dir. Inside one (RIG_HOST_WORKDIR set) the engine resolves
// sources on its own host, so the directory is made under /workspace, whose
// host path is RIG_HOST_WORKDIR.
func hostTempDir(t *testing.T) (hostPath, localPath string) {
	t.Helper()
	hostWorkdir := os.Getenv(EnvHostWorkdir)
	if hostWorkdir == "" {
		dir := t.TempDir()
		return dir, dir
	}
	local, err := os.MkdirTemp(ContainerWorkspace, ".rig-mounts-test-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(local)) })
	return filepath.Join(hostWorkdir, filepath.Base(local)), local
}

// mountsTestEnv is a container with a project directory and an rw and an ro
// mount, all fresh directories.
type mountsTestEnv struct {
	client      *Client
	containerID string
	execUser    string // user to run commands as, matching the rig image's developer user
	rwLocal     string // the rw mount's source, as this process sees it
	roLocal     string // the ro mount's source, as this process sees it
	workLocal   string // the project directory, as this process sees it
}

const (
	rwTarget = "/mnt/rig-rw"
	roTarget = "/mnt/rig-ro"
)

// startMountsContainer creates and starts a container with an rw and an ro
// mount, the user mapping rig uses, and returns it.
func startMountsContainer(ctx context.Context, t *testing.T, name string) *mountsTestEnv {
	t.Helper()
	client, err := New()
	require.NoError(t, err, "creating engine client")
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	require.NoError(t, client.Ping(ctx), "engine must be reachable")

	exists, err := client.ImageExists(ctx, engineImage)
	require.NoError(t, err)
	if !exists {
		t.Skipf("image %s not present locally; pull it to run this test", engineImage)
	}

	workHost, workLocal := hostTempDir(t)
	rwHost, rwLocal := hostTempDir(t)
	roHost, roLocal := hostTempDir(t)
	mounts := []Mount{
		{Source: rwHost, Target: rwTarget, Mode: MountModeRW},
		{Source: roHost, Target: roTarget, Mode: MountModeRO},
	}

	if existing, findErr := client.FindContainer(ctx, name); findErr == nil && existing != "" {
		require.NoError(t, client.RemoveContainer(ctx, existing, true))
	}
	usernsMode := client.DesiredUsernsMode(ctx)
	containerID, err := client.CreateContainer(ctx, ContainerConfig{
		ImageRef:      engineImage,
		ContainerName: name,
		WorkDir:       workHost,
		Command:       []string{"sleep", "300"},
		UsernsMode:    usernsMode,
		Mounts:        mounts,
	})
	require.NoError(t, err, "creating container with mounts")
	t.Cleanup(func() {
		_ = client.RemoveContainer(context.Background(), containerID, true)
	})
	require.NoError(t, client.StartContainer(ctx, containerID), "starting container")

	// The rig image runs as its developer user. Under keep-id the engine maps
	// the host user to it; elsewhere the image's user has the host user's
	// uid by convention, so the test runs as that uid.
	execUser := ""
	if usernsMode != UsernsKeepID {
		execUser = fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
	}

	recorded, err := client.GetContainerEnvValue(ctx, containerID, EnvMounts)
	require.NoError(t, err)
	want, err := MountsEnvValue(workHost, mounts)
	require.NoError(t, err)
	require.Equal(t, want, recorded, "RIG_MOUNTS should list /workspace, then the mounts")

	return &mountsTestEnv{
		client: client, containerID: containerID, execUser: execUser,
		rwLocal: rwLocal, roLocal: roLocal, workLocal: workLocal,
	}
}

// run runs a shell command in the container and returns its exit code and
// combined output.
func (e *mountsTestEnv) run(ctx context.Context, t *testing.T, script string) (int, string) {
	t.Helper()
	execResp, err := e.client.cli.ContainerExecCreate(ctx, e.containerID, container.ExecOptions{
		Cmd:          []string{"sh", "-c", script},
		User:         e.execUser,
		AttachStdout: true,
		AttachStderr: true,
	})
	require.NoError(t, err)
	attach, err := e.client.cli.ContainerExecAttach(ctx, execResp.ID, container.ExecAttachOptions{})
	require.NoError(t, err)
	defer attach.Close()
	var out bytes.Buffer
	_, err = stdcopy.StdCopy(&out, &out, attach.Reader)
	require.NoError(t, err)
	inspect, err := e.client.cli.ContainerExecInspect(ctx, execResp.ID)
	require.NoError(t, err)
	return inspect.ExitCode, out.String()
}

// start runs a shell command in the container without waiting for it.
func (e *mountsTestEnv) start(ctx context.Context, t *testing.T, script string) {
	t.Helper()
	execResp, err := e.client.cli.ContainerExecCreate(ctx, e.containerID, container.ExecOptions{
		Cmd:  []string{"sh", "-c", script},
		User: e.execUser,
	})
	require.NoError(t, err)
	require.NoError(t, e.client.cli.ContainerExecStart(ctx, execResp.ID, container.ExecStartOptions{Detach: true}))
}

// fileOwner returns the uid owning path, as this process sees it.
func fileOwner(t *testing.T, path string) uint32 {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	stat, ok := info.Sys().(*syscall.Stat_t)
	require.True(t, ok, "no owner information for %s", path)
	return stat.Uid
}

// TestMountRWFileOwnedByHostUser checks a file the container creates in an
// rw mount belongs to the host user, as one created in /workspace does.
func TestMountRWFileOwnedByHostUser(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	env := startMountsContainer(ctx, t, "rig-integration-mounts-rw-test")

	code, out := env.run(ctx, t, "echo hi > "+rwTarget+"/made-inside && echo hi > /workspace/made-inside")
	require.Equal(t, 0, code, "writing in the rw mount: %s", out)

	content, err := os.ReadFile(filepath.Join(env.rwLocal, "made-inside"))
	require.NoError(t, err)
	assert.Equal(t, "hi\n", string(content))
	assert.Equal(t, uint32(os.Getuid()), fileOwner(t, filepath.Join(env.rwLocal, "made-inside")),
		"file made in the rw mount should be owned by the host user")
	assert.Equal(t, fileOwner(t, filepath.Join(env.workLocal, "made-inside")),
		fileOwner(t, filepath.Join(env.rwLocal, "made-inside")),
		"the rw mount should map users as /workspace does")
}

// TestMountROWriteFails checks the container can read an ro mount but not
// write to it.
func TestMountROWriteFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	env := startMountsContainer(ctx, t, "rig-integration-mounts-ro-test")
	require.NoError(t, os.WriteFile(filepath.Join(env.roLocal, "existing"), []byte("host\n"), 0o644))

	code, out := env.run(ctx, t, "cat "+roTarget+"/existing")
	require.Equal(t, 0, code, "reading the ro mount: %s", out)
	assert.Equal(t, "host\n", out)

	code, out = env.run(ctx, t, "echo x > "+roTarget+"/new")
	assert.NotEqual(t, 0, code, "creating a file in the ro mount should fail")
	assert.Contains(t, out, "Read-only file system")
	code, _ = env.run(ctx, t, "echo x > "+roTarget+"/existing")
	assert.NotEqual(t, 0, code, "overwriting a file in the ro mount should fail")

	_, err := os.Stat(filepath.Join(env.roLocal, "new"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	content, err := os.ReadFile(filepath.Join(env.roLocal, "existing"))
	require.NoError(t, err)
	assert.Equal(t, "host\n", string(content))
}

// TestMountFlockAcrossHostAndContainer checks a flock held on the host blocks
// the same flock in the container, and the reverse.
func TestMountFlockAcrossHostAndContainer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	env := startMountsContainer(ctx, t, "rig-integration-mounts-flock-test")
	requireNativeLinuxEngine(ctx, t, env.client)
	lockLocal := filepath.Join(env.rwLocal, "lock")
	lockInside := rwTarget + "/lock"

	t.Run("host lock blocks the container", func(t *testing.T) {
		held, err := hostFlock(t, lockLocal)
		require.NoError(t, err)
		code, out := env.run(ctx, t, "flock -n -x "+lockInside+" true")
		assert.Equal(t, 1, code, "flock in the container should fail while the host holds it: %s", out)

		require.NoError(t, held.Close())
		code, out = env.run(ctx, t, "flock -n -x "+lockInside+" true")
		assert.Equal(t, 0, code, "flock in the container should succeed once the host released it: %s", out)
	})

	t.Run("container lock blocks the host", func(t *testing.T) {
		heldMarker := filepath.Join(env.rwLocal, "held")
		env.start(ctx, t, "flock -x "+lockInside+" sh -c 'touch "+rwTarget+"/held; while [ -e "+rwTarget+"/held ]; do sleep 0.1; done'")
		require.Eventually(t, func() bool {
			_, err := os.Stat(heldMarker)
			return err == nil
		}, 30*time.Second, 50*time.Millisecond, "the container never took the lock")

		_, err := hostFlock(t, lockLocal)
		assert.True(t, isWouldBlock(err), "flock on the host should fail while the container holds it, got %v", err)

		require.NoError(t, os.Remove(heldMarker))
		var held *os.File
		require.Eventually(t, func() bool {
			held, err = hostFlock(t, lockLocal)
			return err == nil
		}, 30*time.Second, 50*time.Millisecond, "the host never got the lock after the container released it")
		require.NoError(t, held.Close())
	})
}

// TestMountInotifySeesContainerWrite checks an inotify watch on the host sees
// a write made in the container.
func TestMountInotifySeesContainerWrite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	env := startMountsContainer(ctx, t, "rig-integration-mounts-inotify-test")
	requireNativeLinuxEngine(ctx, t, env.client)

	wait := watchForWrite(t, env.rwLocal, "watched")
	code, out := env.run(ctx, t, "echo changed > "+rwTarget+"/watched")
	require.Equal(t, 0, code, "writing in the rw mount: %s", out)
	assert.True(t, wait(10*time.Second), "the host watch should see the container's write")
}

// TestMountMissingSourceFailsAndCreatesNothing checks rig up's source check:
// a missing source fails naming the entry and the source is not created (the
// engine's bind syntax would create a missing folder). That the check runs
// before the image is built or the container is made is covered by
// TestRunSessionChecksMountSourcesFirst in cmd.
func TestMountMissingSourceFailsAndCreatesNothing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client, err := New()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	require.NoError(t, client.Ping(ctx))

	const name = "rig-integration-mounts-missing-test"
	if existing, findErr := client.FindContainer(ctx, name); findErr == nil && existing != "" {
		require.NoError(t, client.RemoveContainer(ctx, existing, true))
	}

	// The check runs where rig up runs, so it looks at paths as this process
	// sees them.
	_, local := hostTempDir(t)
	present := filepath.Join(local, "present")
	require.NoError(t, os.Mkdir(present, 0o755))
	missing := filepath.Join(local, "missing", "folder")
	mounts := []Mount{
		{Source: present, Target: "/present", Mode: MountModeRW},
		{Source: missing, Target: "/missing", Mode: MountModeRO},
	}

	err = CheckMountSources(mounts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `mounts[1] (source "`+missing+`", target "/missing")`)
	assert.Contains(t, err.Error(), "does not exist on the host")

	_, statErr := os.Stat(filepath.Join(local, "missing"))
	assert.ErrorIs(t, statErr, fs.ErrNotExist, "the missing source must not be created")
	found, err := client.FindContainer(ctx, name)
	require.NoError(t, err)
	assert.Empty(t, found, "no container should exist")
}
