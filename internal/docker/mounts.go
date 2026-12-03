package docker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// EnvMounts is the container-side environment variable listing what is
// mounted into the container: a compact JSON array of {source, target, mode}
// objects, /workspace first, then the extra mounts in config order. It also
// records the mounts a container was created with, so a change can be
// detected and the container recreated.
const EnvMounts = "RIG_MOUNTS"

// Mount modes, as written in RIG_MOUNTS and .rig.yml.
const (
	MountModeRW = "rw"
	MountModeRO = "ro"
)

// Mount is one bind mount from a host path into the container. Sources are
// host paths already expanded by the config (absolute and cleaned).
type Mount struct {
	Source string `json:"source"` // absolute host path
	Target string `json:"target"` // absolute container path
	Mode   string `json:"mode"`   // rw or ro
}

// readOnly reports whether the mount is read-only.
func (m Mount) readOnly() bool {
	return m.Mode == MountModeRO
}

// mountName names a mount entry in error messages, by its position in the
// config's mounts: list.
func mountName(i int, m Mount) string {
	return fmt.Sprintf("mounts[%d] (source %q, target %q)", i, m.Source, m.Target)
}

// CheckMountSources checks, on the host, that every mount's source exists (a
// file or a folder; symlinks are followed) and that neither path contains a
// ':', which the engine's bind syntax cannot carry. It fails on the first bad
// entry, naming it. It never creates anything: a missing source is an error,
// not something to make.
func CheckMountSources(mounts []Mount) error {
	return checkMountSources(mounts, os.Stat)
}

// checkMountSources is CheckMountSources with the host's stat passed in.
func checkMountSources(mounts []Mount, stat func(string) (fs.FileInfo, error)) error {
	for i, m := range mounts {
		name := mountName(i, m)
		if strings.Contains(m.Source, ":") {
			return fmt.Errorf("%s: source cannot contain ':'", name)
		}
		if strings.Contains(m.Target, ":") {
			return fmt.Errorf("%s: target cannot contain ':'", name)
		}
		if _, err := stat(m.Source); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%s: source %s does not exist on the host (rig does not create it)", name, m.Source)
			}
			return fmt.Errorf("%s: checking source: %w", name, err)
		}
	}
	return nil
}

// MountBinds returns the engine bind specs for the extra mounts, in order:
// "source:target", with ":ro" appended for read-only mounts.
func MountBinds(mounts []Mount) []string {
	binds := make([]string, 0, len(mounts))
	for _, m := range mounts {
		bind := m.Source + ":" + m.Target
		if m.readOnly() {
			bind += ":" + MountModeRO
		}
		binds = append(binds, bind)
	}
	return binds
}

// MountsEnvValue returns the RIG_MOUNTS value for a container whose project
// directory on the host is workDir: a compact JSON array with /workspace
// first, then the extra mounts in order (an empty mode is written as rw). HTML characters are not escaped, so
// paths read back as written.
func MountsEnvValue(workDir string, mounts []Mount) (string, error) {
	all := make([]Mount, 0, len(mounts)+1)
	all = append(all, Mount{Source: workDir, Target: ContainerWorkspace, Mode: MountModeRW})
	for _, m := range mounts {
		if m.Mode == "" {
			m.Mode = MountModeRW
		}
		all = append(all, m)
	}
	return encodeMounts(all)
}

// encodeMounts writes a mount list as compact JSON without HTML escaping.
func encodeMounts(mounts []Mount) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(mounts); err != nil {
		return "", fmt.Errorf("encoding %s: %w", EnvMounts, err)
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// RecordedMounts returns the mounts state recorded in an existing container,
// in the form MountsEnvValue produces, from its RIG_MOUNTS value. A container
// created before RIG_MOUNTS existed (recorded == "") had only /workspace,
// mounted from workDir, so it compares equal to a config without mounts and
// is not recreated. A value that does not parse is returned unchanged, so it
// differs from any desired value and the container is recreated.
func RecordedMounts(recorded, workDir string) (string, error) {
	if recorded == "" {
		return MountsEnvValue(workDir, nil)
	}
	var mounts []Mount
	if err := json.Unmarshal([]byte(recorded), &mounts); err != nil {
		return recorded, nil
	}
	if mounts == nil {
		return recorded, nil
	}
	return encodeMounts(mounts)
}

// DarwinMountNotes returns the notes rig up prints on macOS, one per rw
// mount, about what the VM file share doesn't guarantee. On any other goos it
// returns nil.
func DarwinMountNotes(goos string, mounts []Mount) []string {
	if goos != "darwin" {
		return nil
	}
	var notes []string
	for _, m := range mounts {
		if m.readOnly() {
			continue
		}
		notes = append(notes, fmt.Sprintf(
			"note: %s: file locks and change notifications across the VM file share aren't guaranteed", m.Target))
	}
	return notes
}

// describeMounts renders a RIG_MOUNTS value for humans as
// "source:target[:ro]" entries joined by ", ". A value that does not parse is
// shown as it is.
func describeMounts(value string) string {
	if value == "" {
		return "(none)"
	}
	var mounts []Mount
	if err := json.Unmarshal([]byte(value), &mounts); err != nil || len(mounts) == 0 {
		return value
	}
	return strings.Join(MountBinds(mounts), ", ")
}
