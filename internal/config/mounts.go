package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Mount is one extra bind mount from the host into the container (the long
// form of a `mounts:` entry in .rig.yml).
type Mount struct {
	Source string `yaml:"source" json:"source"` // host path; ${VAR}, ~ and project-relative forms are expanded
	Target string `yaml:"target" json:"target"` // absolute path in the container
	Mode   string `yaml:"mode" json:"mode"`     // rw (default) or ro
}

// mountKeys are the only keys a mount entry may have. Any other key is
// refused, since a misspelt mode would otherwise turn a read-only mount rw.
var mountKeys = map[string]bool{"source": true, "target": true, "mode": true}

// UnmarshalYAML decodes a mount entry, refusing any key other than source,
// target and mode.
func (m *Mount) UnmarshalYAML(node *yaml.Node) error {
	if err := checkMountKeys(node); err != nil {
		return err
	}
	type plain Mount
	return node.Decode((*plain)(m))
}

// checkMountKeys returns an error naming the first key of a mount entry that
// is not source, target or mode.
func checkMountKeys(node *yaml.Node) error {
	return checkEntryKeys(node, mountKeys, "mounts entry", "source, target, mode")
}

// checkEntryKeys returns an error naming the first key of a mapping entry
// that is not in allowed; what names the entry and expected lists the allowed
// keys in the message. Keys brought in by a YAML merge (<<) are checked too.
// A node that is not a mapping is left to the decoder to refuse.
func checkEntryKeys(node *yaml.Node, allowed map[string]bool, what, expected string) error {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return checkEntryKeys(node.Alias, allowed, what, expected)
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Value == "<<" && key.Tag == "!!merge" {
			if err := checkMergedEntryKeys(value, allowed, what, expected); err != nil {
				return err
			}
			continue
		}
		if !allowed[key.Value] {
			return fmt.Errorf("line %d: %s has unknown key %q (expected %s)", key.Line, what, key.Value, expected)
		}
	}
	return nil
}

// checkMergedEntryKeys checks the mapping, or sequence of mappings, a merge
// key brings into an entry.
func checkMergedEntryKeys(value *yaml.Node, allowed map[string]bool, what, expected string) error {
	if value.Kind == yaml.SequenceNode {
		for _, item := range value.Content {
			if err := checkEntryKeys(item, allowed, what, expected); err != nil {
				return err
			}
		}
		return nil
	}
	return checkEntryKeys(value, allowed, what, expected)
}

// Mount modes.
const (
	MountModeRW = "rw"
	MountModeRO = "ro"
)

// Container paths a mount target may not be or sit under. They are defined
// here, not in internal/docker, so config does not depend on the engine code;
// the container setup can reuse them.
const (
	// ContainerWorkspace is where the project is mounted.
	ContainerWorkspace = "/workspace"
	// ContainerRigStateDir holds rig's own state inside the project mount.
	ContainerRigStateDir = "/workspace/.rig"
	// ContainerEngineSocket is where the engine socket is mounted.
	ContainerEngineSocket = "/var/run/docker.sock"
	// ContainerHerdrSocket is where the herdr control socket is presented.
	ContainerHerdrSocket = "/run/herdr/herdr.sock"
)

// kernelFilesystems are container paths whose replacement breaks the
// container outright.
var kernelFilesystems = []string{"/proc", "/sys", "/dev"}

// GetMode returns the mount mode, defaulting to rw.
func (m Mount) GetMode() string {
	if m.Mode == "" {
		return MountModeRW
	}
	return m.Mode
}

// mountEntryName names a mount entry in error messages.
func mountEntryName(i int, m Mount) string {
	return fmt.Sprintf("mounts[%d] (source %q, target %q)", i, m.Source, m.Target)
}

// validateMounts checks every mount's mode and target, and that no two
// targets are the same after cleaning. It does not look at the host: sources
// are neither expanded nor checked for existence here.
func validateMounts(mounts []Mount) error {
	seen := make(map[string]int, len(mounts))
	for i, m := range mounts {
		name := mountEntryName(i, m)
		if mode := m.GetMode(); mode != MountModeRW && mode != MountModeRO {
			return fmt.Errorf("%s: mode must be rw or ro, got %q", name, m.Mode)
		}
		if strings.TrimSpace(m.Source) == "" {
			return fmt.Errorf("%s: source is required", name)
		}
		if err := validateMountTarget(m.Target); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		target := filepath.Clean(m.Target)
		if first, ok := seen[target]; ok {
			return fmt.Errorf("%s: target %s is already used by mounts[%d]", name, target, first)
		}
		seen[target] = i
	}
	return nil
}

// validateMountTarget checks one container target path. The checks run on
// the cleaned path, from the most specific reserved path to the broadest, so
// each rejection gets its own message.
func validateMountTarget(raw string) error {
	if raw == "" {
		return errors.New("target is required")
	}
	if !filepath.IsAbs(raw) {
		return fmt.Errorf("target must be an absolute path, got %q", raw)
	}
	target := filepath.Clean(raw)
	switch {
	case target == "/":
		return errors.New("target cannot be / (the container's root)")
	case isAtOrUnder(target, ContainerEngineSocket):
		return fmt.Errorf("target cannot be the engine socket path %s", ContainerEngineSocket)
	case isAtOrUnder(target, ContainerHerdrSocket):
		return fmt.Errorf("target cannot be the herdr socket path %s", ContainerHerdrSocket)
	case isAtOrUnder(target, ContainerRigStateDir):
		return fmt.Errorf("target cannot be %s or under it (rig's own state)", ContainerRigStateDir)
	case isAtOrUnder(target, ContainerWorkspace):
		return fmt.Errorf("target cannot be %s or under it (the project is mounted there)", ContainerWorkspace)
	}
	for _, fs := range kernelFilesystems {
		if isAtOrUnder(target, fs) {
			return fmt.Errorf("target cannot be %s or under it", fs)
		}
	}
	return nil
}

// isAtOrUnder reports whether the cleaned path p is dir or inside it.
func isAtOrUnder(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}

// ResolveMounts returns the configured mounts validated and expanded for the
// host: each source has ${VAR} references replaced from the host
// environment, then a leading ~ replaced by the user's home directory, then a
// relative path made relative to projectDir, then cleaned. Targets are
// cleaned and modes defaulted. projectDir must be absolute. The config itself
// is not changed. Sources are not checked for existence.
func (c *Config) ResolveMounts(projectDir string) ([]Mount, error) {
	return resolveMounts(c.Mounts, projectDir, os.LookupEnv, os.UserHomeDir)
}

// resolveMounts is ResolveMounts with the host environment passed in.
func resolveMounts(
	mounts []Mount,
	projectDir string,
	lookupEnv func(string) (string, bool),
	homeDir func() (string, error),
) ([]Mount, error) {
	if len(mounts) == 0 {
		return nil, nil
	}
	if !filepath.IsAbs(projectDir) {
		return nil, fmt.Errorf("resolving mounts: project directory must be absolute, got %q", projectDir)
	}
	if err := validateMounts(mounts); err != nil {
		return nil, err
	}
	resolved := make([]Mount, 0, len(mounts))
	for i, m := range mounts {
		source, err := expandMountSource(m.Source, projectDir, lookupEnv, homeDir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", mountEntryName(i, m), err)
		}
		resolved = append(resolved, Mount{
			Source: source,
			Target: filepath.Clean(m.Target),
			Mode:   m.GetMode(),
		})
	}
	return resolved, nil
}

// expandMountSource expands one host source path: ${VAR}, then ~, then
// relative to projectDir, then filepath.Clean.
func expandMountSource(
	raw, projectDir string,
	lookupEnv func(string) (string, bool),
	homeDir func() (string, error),
) (string, error) {
	source, err := expandRequiredVars(raw, lookupEnv)
	if err != nil {
		return "", err
	}
	if source == "" {
		return "", fmt.Errorf("source %q expands to an empty path", raw)
	}
	source, err = expandHome(source, homeDir)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(source) {
		source = filepath.Join(projectDir, source)
	}
	return filepath.Clean(source), nil
}

// expandRequiredVars replaces $VAR and ${VAR} from the environment. A
// variable that is unset or empty is an error naming it (and every other
// such variable), so a source never silently collapses to another path.
func expandRequiredVars(s string, lookupEnv func(string) (string, bool)) (string, error) {
	if err := checkVarSyntax(s); err != nil {
		return "", err
	}
	missing := map[string]bool{}
	out := os.Expand(s, func(name string) string {
		v, ok := lookupEnv(name)
		if !ok || v == "" {
			missing[name] = true
		}
		return v
	})
	if len(missing) == 0 {
		return out, nil
	}
	names := make([]string, 0, len(missing))
	for n := range missing {
		names = append(names, "${"+n+"}")
	}
	sort.Strings(names)
	return "", fmt.Errorf("environment variable %s is not set or empty", strings.Join(names, ", "))
}

// checkVarSyntax refuses a ${ with no closing } and an empty ${}, which
// os.Expand would otherwise drop silently, turning the source into another
// path.
func checkVarSyntax(s string) error {
	for i := 0; i+1 < len(s); i++ {
		if s[i] != '$' || s[i+1] != '{' {
			continue
		}
		end := strings.IndexByte(s[i+2:], '}')
		if end <= 0 {
			return fmt.Errorf("malformed variable reference in source %q", s)
		}
		i += 2 + end
	}
	return nil
}

// expandHome replaces a leading ~ (alone or followed by /) with the user's
// home directory. The ~user form is refused rather than taken literally.
func expandHome(p string, homeDir func() (string, error)) (string, error) {
	if !strings.HasPrefix(p, "~") {
		return p, nil
	}
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return "", fmt.Errorf("source %q: only ~ and ~/ are supported, not ~user", p)
	}
	home, err := homeDir()
	if err != nil {
		return "", fmt.Errorf("expanding ~ in source %q: %w", p, err)
	}
	if home == "" {
		return "", fmt.Errorf("expanding ~ in source %q: home directory is unknown", p)
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~")), nil
}
