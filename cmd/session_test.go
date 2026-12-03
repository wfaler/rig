package cmd

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wfaler/rig/internal/config"
	"github.com/wfaler/rig/internal/docker"
)

func TestResolveMounts(t *testing.T) {
	projectDir := t.TempDir()
	present := filepath.Join(projectDir, "present")
	require.NoError(t, os.Mkdir(present, 0o755))
	other := t.TempDir()
	missing := filepath.Join(projectDir, "missing", "folder")
	t.Setenv("RIG_TEST_MOUNT_SOURCE", other)

	tests := []struct {
		name      string
		mounts    []config.Mount
		expected  []docker.Mount
		errSubstr string
	}{
		{
			name:     "no mounts",
			mounts:   nil,
			expected: []docker.Mount{},
		},
		{
			name: "order and modes are carried over",
			mounts: []config.Mount{
				{Source: "./present", Target: "/present", Mode: "ro"},
				{Source: "${RIG_TEST_MOUNT_SOURCE}", Target: "/other/"},
			},
			expected: []docker.Mount{
				{Source: present, Target: "/present", Mode: docker.MountModeRO},
				{Source: other, Target: "/other", Mode: docker.MountModeRW},
			},
		},
		{
			name: "missing source",
			mounts: []config.Mount{
				{Source: present, Target: "/present"},
				{Source: missing, Target: "/missing", Mode: "ro"},
			},
			errSubstr: `mounts[1] (source "` + missing + `", target "/missing")`,
		},
		{
			name: "unset variable",
			mounts: []config.Mount{
				{Source: "${RIG_TEST_MOUNT_UNSET_VARIABLE}/x", Target: "/x"},
			},
			errSubstr: "mounts[0]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{Mounts: tt.mounts}
			mounts, err := resolveMounts(cfg, projectDir)
			if tt.errSubstr != "" {
				require.Error(t, err)
				assert.Nil(t, mounts)
				assert.Regexp(t, `^invalid config: `, err.Error())
				assert.Contains(t, err.Error(), tt.errSubstr)
				_, statErr := os.Stat(filepath.Join(projectDir, "missing"))
				assert.ErrorIs(t, statErr, fs.ErrNotExist, "a missing source must not be created")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, mounts)
		})
	}
}

func TestPrepareMounts(t *testing.T) {
	projectDir := t.TempDir()
	rw := filepath.Join(projectDir, "rw")
	ro := filepath.Join(projectDir, "ro")
	require.NoError(t, os.Mkdir(rw, 0o755))
	require.NoError(t, os.Mkdir(ro, 0o755))
	cfg := &config.Config{Mounts: []config.Mount{
		{Source: rw, Target: "/rw"},
		{Source: ro, Target: "/ro", Mode: "ro"},
	}}

	tests := []struct {
		name     string
		goos     string
		expected string
	}{
		{"darwin notes each rw mount", "darwin",
			"note: /rw: file locks and change notifications across the VM file share aren't guaranteed\n"},
		{"linux prints nothing", "linux", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			mounts, err := prepareMounts(cfg, projectDir, tt.goos, &out)
			require.NoError(t, err)
			assert.Len(t, mounts, 2)
			assert.Equal(t, tt.expected, out.String())
		})
	}

	t.Run("an error prints nothing", func(t *testing.T) {
		bad := &config.Config{Mounts: []config.Mount{
			{Source: filepath.Join(projectDir, "absent"), Target: "/absent"},
		}}
		var out bytes.Buffer
		mounts, err := prepareMounts(bad, projectDir, "darwin", &out)
		require.Error(t, err)
		assert.Nil(t, mounts)
		assert.Empty(t, out.String())
	})
}

// TestRunSessionChecksMountSourcesFirst checks SPEC 3.1 "In the container": a
// missing source fails before the image is built or any container is made.
// The Docker host points at a socket that does not exist, so any step that
// talks to the engine before the check would fail with a different error.
func TestRunSessionChecksMountSourcesFirst(t *testing.T) {
	projectDir := t.TempDir()
	missing := filepath.Join(projectDir, "missing", "folder")
	rigYml := "herdr:\n  enabled: false\nmounts:\n  - source: " + missing + "\n    target: /missing\n"
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, configFileName), []byte(rigYml), 0o600))
	t.Setenv("HERDR_ENV", "")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(projectDir, "no-docker.sock"))
	t.Chdir(projectDir)

	err := runSession(nil)

	require.Error(t, err)
	assert.Regexp(t, `^invalid config: `, err.Error())
	assert.Contains(t, err.Error(), `mounts[0] (source "`+missing+`", target "/missing")`)
	assert.Contains(t, err.Error(), "does not exist on the host")
	_, statErr := os.Stat(filepath.Join(projectDir, "missing"))
	assert.ErrorIs(t, statErr, fs.ErrNotExist, "the missing source must not be created")
}
