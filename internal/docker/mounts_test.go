package docker

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestCheckMountSources(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	require.NoError(t, os.Mkdir(folder, 0o755))
	file := filepath.Join(dir, "sometool")
	require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o755))
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(folder, link))
	dangling := filepath.Join(dir, "dangling")
	require.NoError(t, os.Symlink(filepath.Join(dir, "gone"), dangling))
	missing := filepath.Join(dir, "missing", "deeper")

	tests := []struct {
		name    string
		mounts  []Mount
		wantErr string
	}{
		{"no mounts", nil, ""},
		{"folder, file and symlink to a folder", []Mount{
			{Source: folder, Target: "/notes", Mode: MountModeRW},
			{Source: file, Target: "/usr/local/bin/sometool", Mode: MountModeRO},
			{Source: link, Target: "/link", Mode: MountModeRW},
		}, ""},
		{"missing source names the entry", []Mount{
			{Source: folder, Target: "/notes", Mode: MountModeRW},
			{Source: missing, Target: "/data", Mode: MountModeRO},
		}, `mounts[1] (source "` + missing + `", target "/data"): source ` + missing + ` does not exist on the host`},
		{"dangling symlink counts as missing", []Mount{
			{Source: dangling, Target: "/d", Mode: MountModeRW},
		}, `mounts[0] (source "` + dangling + `", target "/d"): source ` + dangling + ` does not exist on the host`},
		{"colon in source", []Mount{
			{Source: folder + ":x", Target: "/notes", Mode: MountModeRW},
		}, `mounts[0] (source "` + folder + `:x", target "/notes"): source cannot contain ':'`},
		{"colon in target", []Mount{
			{Source: folder, Target: "/no:tes", Mode: MountModeRW},
		}, `mounts[0] (source "` + folder + `", target "/no:tes"): target cannot contain ':'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckMountSources(tt.mounts)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}

	t.Run("a missing source is not created", func(t *testing.T) {
		require.Error(t, CheckMountSources([]Mount{{Source: missing, Target: "/data", Mode: MountModeRW}}))
		_, err := os.Lstat(filepath.Dir(missing))
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
}

func TestCheckMountSourcesStatError(t *testing.T) {
	denied := errors.New("permission denied")
	err := checkMountSources(
		[]Mount{{Source: "/secret/x", Target: "/x", Mode: MountModeRW}},
		func(string) (fs.FileInfo, error) { return nil, denied },
	)
	require.ErrorIs(t, err, denied)
	assert.Contains(t, err.Error(), `mounts[0] (source "/secret/x", target "/x"): checking source`)
}

func TestMountBinds(t *testing.T) {
	tests := []struct {
		name     string
		mounts   []Mount
		expected []string
	}{
		{"none", nil, []string{}},
		{"rw, ro and default mode in order", []Mount{
			{Source: "/home/me/notes", Target: "/notes", Mode: MountModeRW},
			{Source: "/usr/bin/tool", Target: "/usr/local/bin/tool", Mode: MountModeRO},
			{Source: "/data", Target: "/data"},
		}, []string{"/home/me/notes:/notes", "/usr/bin/tool:/usr/local/bin/tool:ro", "/data:/data"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, MountBinds(tt.mounts))
		})
	}
}

func TestMountsEnvValue(t *testing.T) {
	tests := []struct {
		name     string
		workDir  string
		mounts   []Mount
		expected string
	}{
		{"workspace only", "/home/me/proj", nil,
			`[{"source":"/home/me/proj","target":"/workspace","mode":"rw"}]`},
		{"workspace first, then mounts in order", "/home/me/proj", []Mount{
			{Source: "/home/me/Vaults/Work", Target: "/vault", Mode: MountModeRW},
			{Source: "/opt/data", Target: "/data", Mode: MountModeRO},
		}, `[{"source":"/home/me/proj","target":"/workspace","mode":"rw"},` +
			`{"source":"/home/me/Vaults/Work","target":"/vault","mode":"rw"},` +
			`{"source":"/opt/data","target":"/data","mode":"ro"}]`},
		{"empty mode is written as rw", "/p", []Mount{{Source: "/a", Target: "/a"}},
			`[{"source":"/p","target":"/workspace","mode":"rw"},{"source":"/a","target":"/a","mode":"rw"}]`},
		{"HTML characters and quotes are kept readable", "/p", []Mount{{Source: `/a&b<c>"d`, Target: "/x", Mode: MountModeRW}},
			`[{"source":"/p","target":"/workspace","mode":"rw"},{"source":"/a&b<c>\"d","target":"/x","mode":"rw"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, err := MountsEnvValue(tt.workDir, tt.mounts)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, value)
		})
	}
}

func TestRecordedMounts(t *testing.T) {
	tests := []struct {
		name     string
		recorded string
		expected string
	}{
		{"missing value counts as just /workspace", "",
			`[{"source":"/home/me/proj","target":"/workspace","mode":"rw"}]`},
		{"spaced JSON is made compact", `[ {"source": "/p", "target": "/workspace", "mode": "rw"} ]`,
			`[{"source":"/p","target":"/workspace","mode":"rw"}]`},
		{"unparsable value is kept", "not json", "not json"},
		{"null is kept", "null", "null"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, err := RecordedMounts(tt.recorded, "/home/me/proj")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, value)
		})
	}
}

// TestRecordedMountsRoundTrip checks that any value rig writes reads back
// unchanged, so a container is never recreated for mounts that did not change.
func TestRecordedMountsRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		workDir := rapid.String().Draw(t, "workDir")
		mounts := rapid.SliceOf(rapid.Custom(func(t *rapid.T) Mount {
			return Mount{
				Source: rapid.String().Draw(t, "source"),
				Target: rapid.String().Draw(t, "target"),
				Mode:   rapid.SampledFrom([]string{MountModeRW, MountModeRO}).Draw(t, "mode"),
			}
		})).Draw(t, "mounts")

		value, err := MountsEnvValue(workDir, mounts)
		require.NoError(t, err)
		var decoded []Mount
		require.NoError(t, json.Unmarshal([]byte(value), &decoded))
		require.Len(t, decoded, len(mounts)+1)
		assert.Equal(t, ContainerWorkspace, decoded[0].Target)

		recorded, err := RecordedMounts(value, workDir)
		require.NoError(t, err)
		assert.Equal(t, value, recorded)
		assert.Empty(t, RecreateReasons(ContainerState{Mounts: recorded}, ContainerState{Mounts: value}))
	})
}

func TestDarwinMountNotes(t *testing.T) {
	mounts := []Mount{
		{Source: "/Users/me/notes", Target: "/notes", Mode: MountModeRW},
		{Source: "/opt/data", Target: "/data", Mode: MountModeRO},
		{Source: "/Users/me/x", Target: "/x"},
	}
	tests := []struct {
		name     string
		goos     string
		mounts   []Mount
		expected []string
	}{
		{"one note per rw mount on darwin", "darwin", mounts, []string{
			"note: /notes: file locks and change notifications across the VM file share aren't guaranteed",
			"note: /x: file locks and change notifications across the VM file share aren't guaranteed",
		}},
		{"nothing on linux", "linux", mounts, nil},
		{"nothing without mounts", "darwin", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, DarwinMountNotes(tt.goos, tt.mounts))
		})
	}
}

func TestDescribeMounts(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected string
	}{
		{"empty", "", "(none)"},
		{"entries", `[{"source":"/p","target":"/workspace","mode":"rw"},{"source":"/d","target":"/d","mode":"ro"}]`,
			"/p:/workspace, /d:/d:ro"},
		{"unparsable shown as it is", "nope", "nope"},
		{"empty list shown as it is", "[]", "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, describeMounts(tt.value))
		})
	}
}
