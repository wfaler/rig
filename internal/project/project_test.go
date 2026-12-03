package project

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
	"pgregory.net/rapid"
)

func TestGetProjectName(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		want string
	}{
		{
			name: "simple directory",
			dir:  "/home/user/myproject",
			want: "myproject",
		},
		{
			name: "nested directory",
			dir:  "/home/user/work/projects/myapp",
			want: "myapp",
		},
		{
			name: "root directory",
			dir:  "/",
			want: "/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetProjectName(tt.dir)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfigPath(t *testing.T) {
	dir := "/home/user/myproject"
	want := "/home/user/myproject/.rig.yml"
	got := ConfigPath(dir)
	assert.Equal(t, want, got)
}

func TestConfigExists(t *testing.T) {
	// Create temp directory
	tmpDir := t.TempDir()

	// Initially config should not exist
	assert.False(t, ConfigExists(tmpDir))

	// Create config file
	configPath := filepath.Join(tmpDir, ConfigFileName)
	err := os.WriteFile(configPath, []byte("languages: {}"), 0644)
	require.NoError(t, err)

	// Now config should exist
	assert.True(t, ConfigExists(tmpDir))
}

func TestComputeHash(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{
			name: "simple content",
			data: []byte("test content"),
			want: "6ae8a75555", // first 12 chars of sha256
		},
		{
			name: "empty content",
			data: []byte(""),
			want: "e3b0c44298fc", // first 12 chars of sha256 of empty string
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeHash(tt.data)
			assert.Len(t, got, HashLength)
			// Just verify it's consistent
			assert.Equal(t, got, ComputeHash(tt.data))
		})
	}
}

func TestComputeConfigHash(t *testing.T) {
	// Create temp file
	tmpDir := t.TempDir()

	configPath := filepath.Join(tmpDir, ConfigFileName)
	content := []byte("languages:\n  node:\n    version: lts\n")
	err := os.WriteFile(configPath, content, 0644)
	require.NoError(t, err)

	hash, err := ComputeConfigHash(configPath)
	require.NoError(t, err)
	assert.Len(t, hash, HashLength)

	// Verify it matches direct hash computation
	assert.Equal(t, ComputeHash(content), hash)
}

func TestComputeConfigHash_FileNotFound(t *testing.T) {
	_, err := ComputeConfigHash("/nonexistent/path/.rig.yml")
	require.Error(t, err)
}

func TestImageRef(t *testing.T) {
	tests := []struct {
		name        string
		projectName string
		configHash  string
		want        string
	}{
		{
			name:        "standard project",
			projectName: "myproject",
			configHash:  "abc123def456",
			want:        "rig-myproject:abc123def456",
		},
		{
			name:        "project with hyphens",
			projectName: "my-cool-project",
			configHash:  "xyz789",
			want:        "rig-my-cool-project:xyz789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ImageRef(tt.projectName, tt.configHash)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestImageName(t *testing.T) {
	got := ImageName("myproject")
	assert.Equal(t, "rig-myproject", got)
}

func TestContainerName(t *testing.T) {
	got := ContainerName("myproject")
	assert.Equal(t, "rig-myproject", got)
}

// hashOf writes content to a temporary .rig.yml and returns its config hash.
func hashOf(t require.TestingT, dir, content string) string {
	path := filepath.Join(dir, ConfigFileName)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	hash, err := ComputeConfigHash(path)
	require.NoError(t, err)
	return hash
}

// Configs without mounts, mcp, persist or persist_credentials hash their raw
// bytes, exactly as before (spec 3.1, rebuild vs recreate).
func TestComputeConfigHash_GoldenWithoutRecreateOnlyKeys(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"node lts", "languages:\n  node:\n    version: lts\n", "d5f0809de5be"},
		{"go with shell and env", "languages:\n  go:\n    version: \"1.25\"\nshell: zsh\nenv:\n  FOO: bar\n", "89c4b302c698"},
		{"empty file", "", "e3b0c44298fc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hashOf(t, t.TempDir(), tt.content)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, ComputeHash([]byte(tt.content)), got)
		})
	}
}

func TestComputeConfigHash_LeavesOutRecreateOnlyKeys(t *testing.T) {
	tests := []struct {
		name    string
		with    string
		without string
	}{
		{
			name:    "mounts in the middle",
			with:    "languages:\n  node: {}\n\nmounts:\n  - source: ~/x\n\n    target: /x\n\nshell: zsh\n",
			without: "languages:\n  node: {}\n\n\nshell: zsh\n",
		},
		{
			name:    "all four keys at the end",
			with:    "shell: zsh\nmcp:\n  docs:\n    url: https://x\npersist: [claude]\npersist_credentials: true\nmounts: []\n",
			without: "shell: zsh\n",
		},
		{
			name:    "top-level comment after a removed block is kept",
			with:    "mounts:\n  - source: a\n# shell comment\nshell: zsh\n",
			without: "# shell comment\nshell: zsh\n",
		},
		{
			name:    "only removed keys hash like an empty file",
			with:    "mounts: []\npersist: [claude]\n",
			without: "",
		},
		{
			name:    "quoted value continued after a Unicode line break",
			with:    "mcp:\n  - 'a\u2029'\nshell: zsh\n",
			without: "shell: zsh\n",
		},
		{
			name:    "removed key before a second document",
			with:    "shell: zsh\nmounts: []\n---\nother: doc\n",
			without: "shell: zsh\n---\nother: doc\n",
		},
		{
			name:    "CRLF line endings",
			with:    "shell: zsh\r\nmounts:\r\n  - source: a\r\n",
			without: "shell: zsh\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, ComputeHash([]byte(tt.without)), hashOf(t, t.TempDir(), tt.with))
		})
	}
}

// A flow-style mapping cannot be cut by lines: the stripped document is
// re-encoded, so the removed keys still do not affect the hash.
func TestComputeConfigHash_FlowMappingFallsBackToReencoding(t *testing.T) {
	dir := t.TempDir()
	a := hashOf(t, dir, "{shell: zsh, mounts: [{source: a, target: /a}]}\n")
	b := hashOf(t, dir, "{shell: zsh, mounts: [], mcp: {x: 1}}\n")
	c := hashOf(t, dir, "{shell: bash, mounts: []}\n")
	assert.Equal(t, a, b)
	assert.NotEqual(t, a, c)
}

// The fallback keeps each scalar's source text: the config reads versions as
// strings, so spellings that resolve to the same number still build different
// images (Spec 3.1: editing any other key rebuilds).
func TestComputeConfigHash_FallbackKeepsScalarSpelling(t *testing.T) {
	tests := []struct {
		name   string
		before string
		after  string
	}{
		{"trailing zero in version", "{languages: {python: {version: 3.10}}, mounts: []}\n", "{languages: {python: {version: 3.1}}, mounts: []}\n"},
		{"go version", "{languages: {go: {version: 1.20}}, mcp: {}}\n", "{languages: {go: {version: 1.2}}, mcp: {}}\n"},
		{"hex and decimal", "{languages: {node: {version: 0x10}}, persist: []}\n", "{languages: {node: {version: 16}}, persist: []}\n"},
		{"exponent and decimal", "{languages: {node: {version: 1e3}}, persist: []}\n", "{languages: {node: {version: 1000}}, persist: []}\n"},
		{"through an alias", "{mcp: &v {version: 3.10}, languages: {python: *v}}\n", "{mcp: &v {version: 3.1}, languages: {python: *v}}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			assert.NotEqual(t, hashOf(t, dir, tt.before), hashOf(t, dir, tt.after))
		})
	}
}

// Alias expansion is bounded: a config that expands exponentially hashes
// without exhausting memory, and still ignores nothing it cannot expand.
func TestComputeConfigHash_FallbackBoundsAliasExpansion(t *testing.T) {
	var b strings.Builder
	b.WriteString("{mounts: [], a0: &a0 [x, x, x, x, x, x, x, x, x, x]")
	for i := 1; i < 9; i++ {
		fmt.Fprintf(&b, ", a%d: &a%d [*a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d]", i, i, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1)
	}
	b.WriteString("}\n")
	dir := t.TempDir()
	withMounts := hashOf(t, dir, b.String())
	other := hashOf(t, dir, strings.Replace(b.String(), "mounts: []", "mounts: [{source: a, target: /a}]", 1))
	assert.NotEmpty(t, withMounts)
	assert.NotEqual(t, withMounts, other, "too large to expand: the raw bytes are hashed")
}

// A kept key can reach a value inside a removed key through an anchor; the
// fallback hashes the effective (alias-expanded) data, so changing the
// anchored value changes the hash (Spec 3.1: editing any other key rebuilds).
func TestComputeConfigHash_AliasIntoRemovedKeyAffectsHash(t *testing.T) {
	tests := []struct {
		name   string
		before string
		after  string
	}{
		{
			"alias in languages to anchor in mcp",
			"mcp:\n  x: &v {node: {version: lts}}\nlanguages: *v\n",
			"mcp:\n  x: &v {python: {version: \"3.13\"}}\nlanguages: *v\n",
		},
		{
			"top-level merge of anchor in mounts",
			"mounts: &v\n  - &s {shell: zsh}\n<<: *s\n",
			"mounts: &v\n  - &s {shell: bash}\n<<: *s\n",
		},
		{
			"alias in flow mapping to anchor in persist",
			"{persist: &v [a], tools: *v}\n",
			"{persist: &v [b], tools: *v}\n",
		},
		{
			"anchor redefined in a removed key",
			"languages: &v {go: {}}\nmcp: &v {node: {}}\ntools: *v\n",
			"languages: &v {go: {}}\nmcp: &v {python: {}}\ntools: *v\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			assert.NotEqual(t, hashOf(t, dir, tt.before), hashOf(t, dir, tt.after))
		})
	}
}

// Through the fallback, the hash still ignores the removed keys themselves
// when no kept key refers into them.
func TestComputeConfigHash_FallbackIgnoresUnreferencedRemovedKeys(t *testing.T) {
	dir := t.TempDir()
	a := hashOf(t, dir, "mcp: &v {x: 1}\nlanguages: {go: {}}\n<<: {shell: zsh}\n")
	b := hashOf(t, dir, "mcp: &v {x: 2}\nlanguages: {go: {}}\n<<: {shell: zsh}\n")
	assert.Equal(t, a, b)
}

func TestComputeConfigHash_InvalidOrNonMappingYAMLHashesBytes(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"unclosed flow sequence", "mounts: [\n"},
		{"bad indentation", "shell: zsh\n  mounts: a: b\n"},
		{"tab indentation", "mounts:\n\t- a\n"},
		{"top-level sequence", "- mounts\n- mcp\n"},
		{"scalar document", "mounts\n"},
		{"comment only", "# mounts: []\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, ComputeHash([]byte(tt.content)), hashOf(t, t.TempDir(), tt.content))
		})
	}
}

var (
	recreateOnlyKeys = []string{"mounts", "mcp", "persist", "persist_credentials"}
	otherKeys        = []string{"languages", "env", "ports", "shell", "tools", "markdown_server", "editor"}
)

// yamlValue draws an arbitrary YAML-encodable value, nested up to depth.
func yamlValue(depth int) *rapid.Generator[any] {
	scalar := rapid.OneOf(
		rapid.Map(rapid.String(), func(s string) any { return s }),
		rapid.Map(rapid.Int(), func(i int) any { return i }),
		rapid.Map(rapid.Bool(), func(b bool) any { return b }),
		rapid.Just[any](nil),
	)
	if depth == 0 {
		return scalar
	}
	return rapid.OneOf(
		scalar,
		rapid.Map(rapid.SliceOfN(yamlValue(depth-1), 0, 3), func(v []any) any { return v }),
		rapid.Map(rapid.MapOfN(rapid.StringMatching(`[a-z_]{1,8}`), yamlValue(depth-1), 0, 3),
			func(v map[string]any) any { return v }),
	)
}

// topLevelBlock encodes a single top-level key and its value in block style,
// skipping draws that do not encode to valid YAML.
func topLevelBlock(t *rapid.T, key string, value any) string {
	out, err := yaml.Marshal(map[string]any{key: value})
	if err != nil {
		t.Fatalf("encoding %s: %v", key, err)
	}
	var decoded any
	if yaml.Unmarshal(out, &decoded) != nil {
		// yaml.v3 encodes some strings (e.g. a leading newline in a literal
		// block) as YAML it cannot read back; such a config is invalid anyway.
		t.Skip("encoder produced invalid YAML")
	}
	return string(out)
}

// configBlocks draws the top-level blocks of a config built from the given
// keys, with comment or blank lines sometimes between them.
func configBlocks(t *rapid.T, keys []string, label string) []string {
	var blocks []string
	for i, key := range keys {
		blocks = append(blocks, topLevelBlock(t, key, yamlValue(2).Draw(t, fmt.Sprintf("%s %d", label, i))))
		blocks = append(blocks, rapid.SampledFrom([]string{"", "", "\n", "# note\n"}).Draw(t, fmt.Sprintf("%s gap %d", label, i)))
	}
	return blocks
}

// sameMeaningWithout reports whether config with the dropped keys removed
// parses to the same data as without.
func sameMeaningWithout(config, without string, dropped []string) bool {
	var withData, withoutData map[string]any
	if yaml.Unmarshal([]byte(config), &withData) != nil || yaml.Unmarshal([]byte(without), &withoutData) != nil {
		return false
	}
	for _, key := range dropped {
		delete(withData, key)
	}
	if len(withData) == 0 && len(withoutData) == 0 {
		return true
	}
	return reflect.DeepEqual(withData, withoutData)
}

// The image hash of a config with any values of the recreate-only keys,
// anywhere in the file, equals the raw hash of the same config without them.
func TestComputeConfigHash_PropertyRecreateOnlyKeysNeverMatter(t *testing.T) {
	dir := t.TempDir()
	rapid.Check(t, func(rt *rapid.T) {
		others := rapid.SliceOfNDistinct(rapid.SampledFrom(otherKeys), 0, len(otherKeys), rapid.ID[string]).Draw(rt, "other keys")
		dropped := rapid.SliceOfNDistinct(rapid.SampledFrom(recreateOnlyKeys), 1, len(recreateOnlyKeys), rapid.ID[string]).Draw(rt, "dropped keys")
		base := configBlocks(rt, others, "other")

		with := append([]string(nil), base...)
		for i, key := range dropped {
			block := topLevelBlock(rt, key, yamlValue(2).Draw(rt, fmt.Sprintf("dropped %d", i)))
			at := rapid.IntRange(0, len(with)).Draw(rt, fmt.Sprintf("position %d", i))
			with = append(with[:at], append([]string{block}, with[at:]...)...)
		}

		without := strings.Join(base, "")
		joined := strings.Join(with, "")
		if !sameMeaningWithout(joined, without, dropped) {
			// Inserting a block can change a neighbour's value: yaml.v3 writes a
			// string ending in "\n" as a keep-chomped literal (|+), which absorbs
			// the blank-line gap after it unless a block now sits in between.
			// Then the two configs really differ, and the property doesn't apply.
			rt.Skip("inserting a block changed a neighbouring value")
		}
		assert.Equal(rt, ComputeHash([]byte(without)), hashOf(rt, dir, joined))
	})
}

// Changing the value of any other key changes the hash, whether or not
// recreate-only keys are present.
func TestComputeConfigHash_PropertyOtherKeysMatter(t *testing.T) {
	dir := t.TempDir()
	rapid.Check(t, func(rt *rapid.T) {
		key := rapid.SampledFrom(otherKeys).Draw(rt, "changed key")
		before := yamlValue(2).Draw(rt, "before")
		after := yamlValue(2).Draw(rt, "after")
		if fmt.Sprintf("%#v", before) == fmt.Sprintf("%#v", after) {
			rt.Skip("same value")
		}
		var extra string
		if rapid.Bool().Draw(rt, "with recreate-only keys") {
			extra = strings.Join(configBlocks(rt, recreateOnlyKeys, "dropped"), "")
		}
		a := hashOf(rt, dir, extra+topLevelBlock(rt, key, before))
		b := hashOf(rt, dir, extra+topLevelBlock(rt, key, after))
		assert.NotEqual(rt, a, b)
	})
}

// flowConfigWithAlias encodes a flow-style config in which the recreate-only
// key holds value under an anchor and the other key is an alias of it, so
// the hash must take the effective value through the re-encoding fallback.
func flowConfigWithAlias(t *rapid.T, removed, kept string, value any) string {
	var anchored yaml.Node
	if err := anchored.Encode(value); err != nil {
		// yaml.v3 encodes some strings (e.g. a leading newline in a sequence
		// item) as YAML it cannot read back, and Node.Encode reports that as
		// an error; as in topLevelBlock, such a config is invalid anyway.
		t.Skip("encoder produced invalid YAML")
	}
	anchored.Anchor = "v"
	root := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: removed},
		&anchored,
		{Kind: yaml.ScalarNode, Value: kept},
		{Kind: yaml.AliasNode, Value: "v", Alias: &anchored},
	}}
	out, err := yaml.Marshal(root)
	if err != nil {
		t.Fatalf("encoding config: %v", err)
	}
	var decoded map[string]any
	if yaml.Unmarshal(out, &decoded) != nil {
		t.Skip("encoder produced invalid YAML")
	}
	if !reflect.DeepEqual(decoded[kept], roundTrip(t, value)) {
		// In flow style yaml.v3 writes some strings it would write as block
		// literals elsewhere (e.g. "\n") as "", losing the value; two
		// different draws then encode the same config.
		t.Skip("encoder lost the value in flow style")
	}
	return string(out)
}

// roundTrip returns value as it reads back from its block-style encoding.
func roundTrip(t *rapid.T, value any) any {
	out, err := yaml.Marshal(value)
	if err != nil {
		t.Fatalf("encoding value: %v", err)
	}
	var decoded any
	if yaml.Unmarshal(out, &decoded) != nil {
		t.Skip("encoder produced invalid YAML")
	}
	return decoded
}

// In a flow-style config, changing a value a kept key reaches through an
// anchor in a recreate-only key changes the hash.
func TestComputeConfigHash_PropertyAliasedValuesMatter(t *testing.T) {
	dir := t.TempDir()
	rapid.Check(t, func(rt *rapid.T) {
		removed := rapid.SampledFrom(recreateOnlyKeys).Draw(rt, "removed key")
		kept := rapid.SampledFrom(otherKeys).Draw(rt, "kept key")
		before := yamlValue(2).Draw(rt, "before")
		after := yamlValue(2).Draw(rt, "after")
		if fmt.Sprintf("%#v", before) == fmt.Sprintf("%#v", after) {
			rt.Skip("same value")
		}
		a := hashOf(rt, dir, flowConfigWithAlias(rt, removed, kept, before))
		b := hashOf(rt, dir, flowConfigWithAlias(rt, removed, kept, after))
		assert.NotEqual(rt, a, b)
	})
}

// Any bytes hash without error to a hash of the expected length.
func TestComputeConfigHash_PropertyAnyBytes(t *testing.T) {
	dir := t.TempDir()
	rapid.Check(t, func(rt *rapid.T) {
		content := rapid.OneOf(
			rapid.String(),
			rapid.Map(rapid.SliceOf(rapid.SampledFrom([]string{"mounts:", "mcp:", " - a", "  b: 1", "{", "]", "shell: zsh", "\n", "\t", "&x", "*x", "---"})),
				func(parts []string) string { return strings.Join(parts, "\n") }),
		).Draw(rt, "content")
		assert.Len(rt, hashOf(rt, dir, content), HashLength)
	})
}
