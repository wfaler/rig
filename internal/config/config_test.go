package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func boolPtr(b bool) *bool { return &b }

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		want    *Config
		wantErr bool
	}{
		{
			name: "valid config with all fields",
			yaml: `
languages:
  node:
    version: "lts"
    build_systems:
      npm: "true"
  python:
    version: "3.12"
    build_systems:
      poetry: "1.7.0"
ports:
  - "8080:8080"
  - "3000"
env:
  API_KEY: "test-key"
`,
			want: &Config{
				Languages: map[string]LanguageConfig{
					"node": {
						Version:      "lts",
						BuildSystems: map[string]string{"npm": "true"},
					},
					"python": {
						Version:      "3.12",
						BuildSystems: map[string]string{"poetry": "1.7.0"},
					},
				},
				Ports: []string{"8080:8080", "3000"},
				Env: map[string]string{
					"API_KEY": "test-key",
				},
			},
			wantErr: false,
		},
		{
			name: "empty config",
			yaml: ``,
			want: &Config{
				Languages: map[string]LanguageConfig{},
				Ports:     nil,
				Env:       map[string]string{},
			},
			wantErr: false,
		},
		{
			name: "minimal language config",
			yaml: `
languages:
  go:
    version: "1.22"
`,
			want: &Config{
				Languages: map[string]LanguageConfig{
					"go": {Version: "1.22"},
				},
				Ports: nil,
				Env:   map[string]string{},
			},
			wantErr: false,
		},
		{
			name: "config with code_server enabled",
			yaml: `
languages:
  node:
    version: "lts"
code_server:
  enabled: true
  port: 9000
  theme: "Monokai"
  extensions:
    - github.copilot
`,
			want: &Config{
				Languages: map[string]LanguageConfig{
					"node": {Version: "lts"},
				},
				Ports: nil,
				Env:   map[string]string{},
				CodeServer: &CodeServerConfig{
					Enabled:    true,
					Port:       9000,
					Theme:      "Monokai",
					Extensions: []string{"github.copilot"},
				},
			},
			wantErr: false,
		},
		{
			name: "config with code_server disabled",
			yaml: `
code_server:
  enabled: false
`,
			want: &Config{
				Languages: map[string]LanguageConfig{},
				Ports:     nil,
				Env:       map[string]string{},
				CodeServer: &CodeServerConfig{
					Enabled: false,
				},
			},
			wantErr: false,
		},
		{
			name:    "invalid yaml",
			yaml:    `languages: [invalid`,
			want:    nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.yaml))
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid node config",
			config: Config{
				Languages: map[string]LanguageConfig{
					"node": {Version: "lts", BuildSystems: map[string]string{"npm": "true"}},
				},
			},
			wantErr: false,
		},
		{
			name: "valid multi-language config",
			config: Config{
				Languages: map[string]LanguageConfig{
					"node":   {Version: "20", BuildSystems: map[string]string{"yarn": "true"}},
					"python": {Version: "3.12", BuildSystems: map[string]string{"poetry": "1.8.0"}},
					"java":   {Version: "21", BuildSystems: map[string]string{"gradle": "8.5"}},
				},
			},
			wantErr: false,
		},
		{
			name: "invalid language",
			config: Config{
				Languages: map[string]LanguageConfig{
					"cobol": {},
				},
			},
			wantErr: true,
			errMsg:  "unsupported language: cobol",
		},
		{
			name: "invalid build system for language",
			config: Config{
				Languages: map[string]LanguageConfig{
					"node": {BuildSystems: map[string]string{"gradle": "true"}},
				},
			},
			wantErr: true,
			errMsg:  "invalid build system",
		},
		{
			name: "valid port - single",
			config: Config{
				Ports: []string{"8080"},
			},
			wantErr: false,
		},
		{
			name: "valid port - mapping",
			config: Config{
				Ports: []string{"8080:3000"},
			},
			wantErr: false,
		},
		{
			name: "invalid port - non-numeric",
			config: Config{
				Ports: []string{"abc"},
			},
			wantErr: true,
			errMsg:  "invalid port",
		},
		{
			name: "invalid port - bad format",
			config: Config{
				Ports: []string{"8080:3000:1234"},
			},
			wantErr: true,
			errMsg:  "invalid port",
		},
		{
			name: "language without build system is valid",
			config: Config{
				Languages: map[string]LanguageConfig{
					"go": {Version: "1.22"},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestExpandEnvVars(t *testing.T) {
	// Set test environment variable
	t.Setenv("TEST_API_KEY", "secret-value")

	cfg := &Config{
		Env: map[string]string{
			"API_KEY":  "${TEST_API_KEY}",
			"STATIC":   "static-value",
			"COMBINED": "prefix-${TEST_API_KEY}-suffix",
		},
	}

	cfg.ExpandEnvVars()

	assert.Equal(t, "secret-value", cfg.Env["API_KEY"])
	assert.Equal(t, "static-value", cfg.Env["STATIC"])
	assert.Equal(t, "prefix-secret-value-suffix", cfg.Env["COMBINED"])
}

func TestLanguageConfigGetVersion(t *testing.T) {
	tests := []struct {
		name   string
		config LanguageConfig
		want   string
	}{
		{
			name:   "explicit version",
			config: LanguageConfig{Version: "20.10.0"},
			want:   "20.10.0",
		},
		{
			name:   "lts version",
			config: LanguageConfig{Version: "lts"},
			want:   "lts",
		},
		{
			name:   "empty defaults to latest",
			config: LanguageConfig{},
			want:   "latest",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.config.GetVersion())
		})
	}
}

func TestHasLanguage(t *testing.T) {
	cfg := &Config{
		Languages: map[string]LanguageConfig{
			"node": {Version: "lts"},
		},
	}

	assert.True(t, cfg.HasLanguage("node"))
	assert.False(t, cfg.HasLanguage("python"))
}

func TestGetShell(t *testing.T) {
	tests := []struct {
		name   string
		config Config
		want   string
	}{
		{
			name:   "empty defaults to zsh",
			config: Config{},
			want:   "zsh",
		},
		{
			name:   "bash explicitly set",
			config: Config{Shell: "bash"},
			want:   "bash",
		},
		{
			name:   "zsh explicitly set",
			config: Config{Shell: "zsh"},
			want:   "zsh",
		},
		{
			name:   "fish",
			config: Config{Shell: "fish"},
			want:   "fish",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.config.GetShell())
		})
	}
}

func TestShellValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid bash",
			config:  Config{Shell: "bash"},
			wantErr: false,
		},
		{
			name:    "valid zsh",
			config:  Config{Shell: "zsh"},
			wantErr: false,
		},
		{
			name:    "valid fish",
			config:  Config{Shell: "fish"},
			wantErr: false,
		},
		{
			name:    "empty shell is valid (defaults to bash)",
			config:  Config{},
			wantErr: false,
		},
		{
			name:    "invalid shell",
			config:  Config{Shell: "csh"},
			wantErr: true,
			errMsg:  "unsupported shell",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestParseWithShell(t *testing.T) {
	yaml := `
shell: zsh
languages:
  node:
    version: "lts"
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)
	assert.Equal(t, "zsh", cfg.Shell)
	assert.Equal(t, "zsh", cfg.GetShell())
}

func TestGetBuildSystems(t *testing.T) {
	tests := []struct {
		name   string
		config LanguageConfig
		want   map[string]string
	}{
		{
			name:   "empty config returns nil",
			config: LanguageConfig{},
			want:   nil,
		},
		{
			name: "build_systems with versions",
			config: LanguageConfig{
				BuildSystems: map[string]string{
					"gradle": "8.5",
					"maven":  "3.9",
				},
			},
			want: map[string]string{"gradle": "8.5", "maven": "3.9"},
		},
		{
			name: "build_systems with true normalizes to empty",
			config: LanguageConfig{
				BuildSystems: map[string]string{
					"gradle": "true",
					"maven":  "latest",
					"sbt":    "1.9.8",
				},
			},
			want: map[string]string{"gradle": "", "maven": "", "sbt": "1.9.8"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.config.GetBuildSystems()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseWithBuildSystems(t *testing.T) {
	yaml := `
languages:
  java:
    version: "21"
    build_systems:
      gradle: "8.5"
      maven: "true"
      sbt: "1.9.8"
  python:
    version: "3.12"
    build_systems:
      poetry: "1.8.0"
      pip: "latest"
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)

	// Check Java build systems
	javaCfg := cfg.Languages["java"]
	assert.Equal(t, "21", javaCfg.Version)
	assert.Equal(t, map[string]string{
		"gradle": "8.5",
		"maven":  "true",
		"sbt":    "1.9.8",
	}, javaCfg.BuildSystems)

	// Test normalized GetBuildSystems
	javaBuildSystems := javaCfg.GetBuildSystems()
	assert.Equal(t, "8.5", javaBuildSystems["gradle"])
	assert.Equal(t, "", javaBuildSystems["maven"])
	assert.Equal(t, "1.9.8", javaBuildSystems["sbt"])

	// Check Python build systems
	pythonCfg := cfg.Languages["python"]
	pythonBuildSystems := pythonCfg.GetBuildSystems()
	assert.Equal(t, "1.8.0", pythonBuildSystems["poetry"])
	assert.Equal(t, "", pythonBuildSystems["pip"])
}

func TestMarkdownServerDefaults(t *testing.T) {
	tests := []struct {
		name        string
		mdServer    *MarkdownServerConfig
		wantEnabled bool
		wantPort    int
	}{
		{"absent defaults to disabled", nil, false, 3030},
		{"port without enabled stays disabled", &MarkdownServerConfig{Port: 4040}, false, 4040},
		{"explicitly disabled", &MarkdownServerConfig{Enabled: false}, false, 3030},
		{"explicitly enabled uses default port", &MarkdownServerConfig{Enabled: true}, true, 3030},
		{"explicitly enabled with custom port", &MarkdownServerConfig{Enabled: true, Port: 4040}, true, 4040},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{MarkdownServer: tt.mdServer}
			assert.Equal(t, tt.wantEnabled, cfg.IsMarkdownServerEnabled())
			assert.Equal(t, tt.wantPort, cfg.GetMarkdownServerPort())
		})
	}
}

func TestParseWithMarkdownServer(t *testing.T) {
	yaml := `
markdown_server:
  enabled: true
  port: 4000
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)
	assert.True(t, cfg.IsMarkdownServerEnabled())
	assert.Equal(t, 4000, cfg.GetMarkdownServerPort())
}

func TestParseWithMarkdownServerDisabled(t *testing.T) {
	yaml := `
markdown_server:
  enabled: false
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)
	assert.False(t, cfg.IsMarkdownServerEnabled())
}

func TestGetAllPortsIncludesMarkdownServer(t *testing.T) {
	// Default config (markdown server disabled)
	cfg := &Config{
		Ports: []string{"8080"},
	}
	ports := cfg.GetAllPorts()
	assert.NotContains(t, ports, "3030")
	assert.Contains(t, ports, "8080")

	// Markdown server enabled
	cfg2 := &Config{
		Ports:          []string{"8080"},
		MarkdownServer: &MarkdownServerConfig{Enabled: true},
	}
	ports2 := cfg2.GetAllPorts()
	assert.Contains(t, ports2, "3030")
	assert.Contains(t, ports2, "8080")
}

func TestValidateMultipleBuildSystems(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid multiple build systems",
			config: Config{
				Languages: map[string]LanguageConfig{
					"java": {
						Version: "21",
						BuildSystems: map[string]string{
							"gradle": "8.5",
							"maven":  "true",
							"sbt":    "1.9.8",
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "invalid build system in multiple",
			config: Config{
				Languages: map[string]LanguageConfig{
					"java": {
						Version: "21",
						BuildSystems: map[string]string{
							"gradle": "8.5",
							"npm":    "true", // npm is not valid for Java
						},
					},
				},
			},
			wantErr: true,
			errMsg:  "invalid build system",
		},
		{
			name: "valid python multiple build systems",
			config: Config{
				Languages: map[string]LanguageConfig{
					"python": {
						Version: "3.12",
						BuildSystems: map[string]string{
							"poetry": "1.8.0",
							"pip":    "true",
						},
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestHerdrDefaults(t *testing.T) {
	// Default: enabled, agent "claude"
	cfg := &Config{}
	assert.True(t, cfg.IsHerdrEnabled())
	assert.Equal(t, "claude", cfg.GetHerdrAgent())

	// Explicitly disabled
	disabled := false
	cfg2 := &Config{Herdr: &HerdrConfig{Enabled: &disabled}}
	assert.False(t, cfg2.IsHerdrEnabled())

	// Explicitly enabled with custom agent
	enabled := true
	cfg3 := &Config{Herdr: &HerdrConfig{Enabled: &enabled, Agent: "gemini"}}
	assert.True(t, cfg3.IsHerdrEnabled())
	assert.Equal(t, "gemini", cfg3.GetHerdrAgent())

	// Present but enabled unset -> still enabled by default
	cfg4 := &Config{Herdr: &HerdrConfig{Agent: "codex"}}
	assert.True(t, cfg4.IsHerdrEnabled())
	assert.Equal(t, "codex", cfg4.GetHerdrAgent())
}

func TestParseWithHerdr(t *testing.T) {
	yaml := `
herdr:
  enabled: false
  agent: gemini
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)
	assert.False(t, cfg.IsHerdrEnabled())
	assert.Equal(t, "gemini", cfg.GetHerdrAgent())
}

func TestIsClaudeStatePersisted(t *testing.T) {
	enabled := true
	disabled := false
	tests := []struct {
		name     string
		claude   *ClaudeConfig
		expected bool
	}{
		{"absent defaults to enabled", nil, true},
		{"present but unset defaults to enabled", &ClaudeConfig{}, true},
		{"explicitly enabled", &ClaudeConfig{PersistState: &enabled}, true},
		{"explicitly disabled", &ClaudeConfig{PersistState: &disabled}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Claude: tt.claude}
			assert.Equal(t, tt.expected, cfg.IsClaudeStatePersisted())
		})
	}
}

func TestParseWithClaude(t *testing.T) {
	yaml := `
claude:
  persist_state: false
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)
	assert.False(t, cfg.IsClaudeStatePersisted())
}

func TestHerdrAgentValidation(t *testing.T) {
	tests := []struct {
		name    string
		agent   string
		wantErr bool
	}{
		{"claude ok", "claude", false},
		{"gemini ok", "gemini", false},
		{"codex ok", "codex", false},
		{"empty ok (defaults)", "", false},
		{"unknown rejected", "bogus", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Herdr: &HerdrConfig{Agent: tt.agent}}
			err := cfg.Validate()
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "unsupported herdr agent")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestNeovimDefaults(t *testing.T) {
	repo := &NeovimConfigRepo{Repo: "https://github.com/example/dotfiles.git"}
	tests := []struct {
		name        string
		neovim      *NeovimConfig
		wantEnabled bool
		wantRepo    *NeovimConfigRepo
	}{
		{"absent: enabled with Neovim's defaults", nil, true, nil},
		{"enabled unset: enabled", &NeovimConfig{Config: repo}, true, repo},
		{"explicitly enabled without config", &NeovimConfig{Enabled: boolPtr(true)}, true, nil},
		{"disabled ignores the config", &NeovimConfig{Enabled: boolPtr(false), Config: repo}, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Neovim: tt.neovim}
			assert.Equal(t, tt.wantEnabled, cfg.IsNeovimEnabled())
			assert.Equal(t, tt.wantRepo, cfg.GetNeovimConfigRepo())
		})
	}
}

func TestParseWithNeovim(t *testing.T) {
	yaml := `
neovim:
  config:
    repo: https://github.com/wfaler/arch-dotfiles.git
    path: .config/nvim
    ref: main
`
	cfg, err := Parse([]byte(yaml))
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	assert.True(t, cfg.IsNeovimEnabled())
	assert.Equal(t, &NeovimConfigRepo{
		Repo: "https://github.com/wfaler/arch-dotfiles.git",
		Path: ".config/nvim",
		Ref:  "main",
	}, cfg.GetNeovimConfigRepo())
}

func TestNeovimConfigRepoValidation(t *testing.T) {
	tests := []struct {
		name    string
		repo    NeovimConfigRepo
		wantErr string
	}{
		{"repo only", NeovimConfigRepo{Repo: "https://github.com/a/b"}, ""},
		{"repo, path and ref", NeovimConfigRepo{Repo: "https://github.com/a/b.git", Path: ".config/nvim", Ref: "v1.2"}, ""},
		{"nested ref", NeovimConfigRepo{Repo: "https://github.com/a/b", Ref: "feature/nvim"}, ""},
		{"empty repo", NeovimConfigRepo{}, "neovim.config.repo"},
		{"ssh repo", NeovimConfigRepo{Repo: "git@github.com:a/b.git"}, "neovim.config.repo"},
		{"http repo", NeovimConfigRepo{Repo: "http://github.com/a/b"}, "neovim.config.repo"},
		{"file repo", NeovimConfigRepo{Repo: "file:///etc"}, "neovim.config.repo"},
		{"repo with quote", NeovimConfigRepo{Repo: "https://github.com/a/b'; rm -rf /"}, "neovim.config.repo"},
		{"absolute path", NeovimConfigRepo{Repo: "https://github.com/a/b", Path: "/etc"}, "neovim.config.path"},
		{"path escaping the repo", NeovimConfigRepo{Repo: "https://github.com/a/b", Path: "nvim/../../x"}, "neovim.config.path"},
		{"path as an option", NeovimConfigRepo{Repo: "https://github.com/a/b", Path: "--no-cone"}, "neovim.config.path"},
		{"path with shell syntax", NeovimConfigRepo{Repo: "https://github.com/a/b", Path: "nvim;id"}, "neovim.config.path"},
		{"ref as an option", NeovimConfigRepo{Repo: "https://github.com/a/b", Ref: "-u"}, "neovim.config.ref"},
		{"ref with dots", NeovimConfigRepo{Repo: "https://github.com/a/b", Ref: "a..b"}, "neovim.config.ref"},
		{"ref with shell syntax", NeovimConfigRepo{Repo: "https://github.com/a/b", Ref: "$(id)"}, "neovim.config.ref"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Neovim: &NeovimConfig{Config: &tt.repo}}
			err := cfg.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// TestNeovimConfigRepoValidationProperties checks that any path or ref that
// passes validation is a plain word: no shell syntax, no option, no escape.
func TestNeovimConfigRepoValidationProperties(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		path := rapid.String().Draw(rt, "path")
		ref := rapid.String().Draw(rt, "ref")
		cfg := &Config{Neovim: &NeovimConfig{Config: &NeovimConfigRepo{
			Repo: "https://github.com/a/b",
			Path: path,
			Ref:  ref,
		}}}
		if cfg.Validate() != nil {
			return
		}
		assert.NotContains(rt, ref, "..")
		assert.NotContains(rt, strings.Split(path, "/"), "..", "%q escapes the repository", path)
		for _, s := range []string{path, ref} {
			assert.False(rt, strings.HasPrefix(s, "-"), "%q starts with -", s)
			assert.False(rt, strings.ContainsAny(s, " \t\n'\"`$;&|<>(){}\\*?![]~#"), "%q has shell syntax", s)
		}
		assert.False(rt, strings.HasPrefix(path, "/"), "%q is absolute", path)
	})
}

func TestParseWithMounts(t *testing.T) {
	cfg, err := Parse([]byte(`
mounts:
  - source: ~/Vaults/Work
    target: /vault
  - source: ../data
    target: /data
    mode: ro
`))
	require.NoError(t, err)
	assert.Equal(t, []Mount{
		{Source: "~/Vaults/Work", Target: "/vault"},
		{Source: "../data", Target: "/data", Mode: "ro"},
	}, cfg.Mounts)
	assert.Equal(t, MountModeRW, cfg.Mounts[0].GetMode(), "mode defaults to rw")
	assert.Equal(t, MountModeRO, cfg.Mounts[1].GetMode())
	require.NoError(t, cfg.Validate())
}

func TestParseRejectsUnknownMountKeys(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string // "" when the config parses
	}{
		{"misspelt mode", "mounts:\n  - source: ~/Vaults/Work\n    target: /vault\n    mdoe: ro\n",
			`line 4: mounts entry has unknown key "mdoe" (expected source, target, mode)`},
		{"compose-style read_only", "mounts:\n  - {source: /a, target: /b, read_only: true}\n",
			`unknown key "read_only"`},
		{"readonly", "mounts:\n  - source: /a\n    target: /b\n    readonly: true\n",
			`unknown key "readonly"`},
		{"second entry", "mounts:\n  - {source: /a, target: /b}\n  - {source: /c, target: /d, mod: ro}\n",
			`line 3: mounts entry has unknown key "mod"`},
		{"unknown key via merge", "base: &b {source: /a, mdoe: ro}\nmounts:\n  - {<<: *b, target: /b}\n",
			`unknown key "mdoe"`},
		{"unknown key via merge list", "x: &x {target: /b}\ny: &y {readonly: true}\nmounts:\n  - {<<: [*x, *y], source: /a}\n",
			`unknown key "readonly"`},
		{"entry from an alias", "base: &b {source: /a, target: /b, mdoe: ro}\nmounts:\n  - *b\n",
			`unknown key "mdoe"`},
		{"known keys via merge", "base: &b {source: /a, mode: ro}\nmounts:\n  - {<<: *b, target: /b}\n", ""},
		{"known keys only", "mounts:\n  - {source: /a, target: /b, mode: ro}\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.yaml))
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, cfg.Mounts, 1)
			assert.Equal(t, Mount{Source: "/a", Target: "/b", Mode: "ro"}, cfg.Mounts[0])
		})
	}
}

func TestParseRejectsShortFormMounts(t *testing.T) {
	_, err := Parse([]byte("mounts:\n  - ~/notes:/notes:ro\n"))
	require.Error(t, err, "only the long form of a mount entry is accepted")
}

func TestMountValidation(t *testing.T) {
	tests := []struct {
		name    string
		mounts  []Mount
		wantErr string // "" when the mounts are valid
	}{
		{"plain folder", []Mount{{Source: "/a", Target: "/vault"}}, ""},
		{"single file into /usr/local/bin", []Mount{{Source: "/a/tool", Target: "/usr/local/bin/tool", Mode: "ro"}}, ""},
		{"explicit rw", []Mount{{Source: "/a", Target: "/vault", Mode: "rw"}}, ""},
		{"trailing slash target", []Mount{{Source: "/a", Target: "/vault/"}}, ""},
		{"sibling of /workspace", []Mount{{Source: "/a", Target: "/workspaces"}}, ""},
		{"sibling of /dev", []Mount{{Source: "/a", Target: "/devtools"}}, ""},
		{"/run outside the herdr socket", []Mount{{Source: "/a", Target: "/run/other"}}, ""},
		{"unknown mode", []Mount{{Source: "/a", Target: "/vault", Mode: "rx"}},
			`mounts[0] (source "/a", target "/vault"): mode must be rw or ro, got "rx"`},
		{"mode in capitals", []Mount{{Source: "/a", Target: "/vault", Mode: "RO"}},
			`mode must be rw or ro, got "RO"`},
		{"empty source", []Mount{{Source: " ", Target: "/vault"}},
			`mounts[0] (source " ", target "/vault"): source is required`},
		{"empty target", []Mount{{Source: "/a"}},
			`mounts[0] (source "/a", target ""): target is required`},
		{"relative target", []Mount{{Source: "/a", Target: "vault"}},
			`mounts[0] (source "/a", target "vault"): target must be an absolute path, got "vault"`},
		{"target is /workspace", []Mount{{Source: "/a", Target: "/workspace"}},
			`target cannot be /workspace or under it (the project is mounted there)`},
		{"target under /workspace", []Mount{{Source: "/a", Target: "/workspace/sub"}},
			`target cannot be /workspace or under it`},
		{"target reaches /workspace after cleaning", []Mount{{Source: "/a", Target: "/tmp/../workspace/x"}},
			`target cannot be /workspace or under it`},
		{"target is the engine socket", []Mount{{Source: "/a", Target: "/var/run/docker.sock"}},
			`target cannot be the engine socket path /var/run/docker.sock`},
		{"target is the herdr socket", []Mount{{Source: "/a", Target: "/run/herdr/herdr.sock"}},
			`target cannot be the herdr socket path /run/herdr/herdr.sock`},
		{"target is /workspace/.rig", []Mount{{Source: "/a", Target: "/workspace/.rig"}},
			`target cannot be /workspace/.rig or under it (rig's own state)`},
		{"target under /workspace/.rig", []Mount{{Source: "/a", Target: "/workspace/.rig/home"}},
			`target cannot be /workspace/.rig or under it`},
		{"target is /", []Mount{{Source: "/a", Target: "/"}},
			`target cannot be / (the container's root)`},
		{"target cleans to /", []Mount{{Source: "/a", Target: "/x/.."}},
			`target cannot be / (the container's root)`},
		{"target is /proc", []Mount{{Source: "/a", Target: "/proc"}}, `target cannot be /proc or under it`},
		{"target under /sys", []Mount{{Source: "/a", Target: "/sys/fs"}}, `target cannot be /sys or under it`},
		{"target under /dev", []Mount{{Source: "/a", Target: "/dev/shm"}}, `target cannot be /dev or under it`},
		{"duplicate target", []Mount{{Source: "/a", Target: "/vault"}, {Source: "/b", Target: "/vault"}},
			`mounts[1] (source "/b", target "/vault"): target /vault is already used by mounts[0]`},
		{"duplicate target after cleaning", []Mount{{Source: "/a", Target: "/vault"}, {Source: "/b", Target: "/x/../vault/"}},
			`target /vault is already used by mounts[0]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Mounts: tt.mounts}
			err := cfg.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// fakeEnv returns a lookup function over a fixed environment.
func fakeEnv(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

func fakeHome(home string) func() (string, error) {
	return func() (string, error) { return home, nil }
}

func TestResolveMountsExpansion(t *testing.T) {
	env := map[string]string{"VAULT": "/srv/vault", "SUB": "notes", "TILDE": "~/x", "EMPTY": ""}
	tests := []struct {
		name       string
		source     string
		wantSource string
		wantErr    string
	}{
		{"absolute", "/srv/data", "/srv/data", ""},
		{"tilde alone", "~", "/home/me", ""},
		{"tilde path", "~/Vaults/Work", "/home/me/Vaults/Work", ""},
		{"braced var", "${VAULT}/work", "/srv/vault/work", ""},
		{"bare var", "$VAULT/work", "/srv/vault/work", ""},
		{"var then tilde", "${TILDE}/y", "/home/me/x/y", ""},
		{"relative", "data", "/proj/app/data", ""},
		{"relative with var", "${SUB}/today", "/proj/app/notes/today", ""},
		{"dot", ".", "/proj/app", ""},
		{"parent cleaned", "../shared/./lib/", "/proj/shared/lib", ""},
		{"absolute cleaned", "/srv//a/../b/", "/srv/b", ""},
		{"tilde not leading", "a/~/b", "/proj/app/a/~/b", ""},
		{"missing var", "${NOPE}/x", "", `mounts[0] (source "${NOPE}/x", target "/t"): environment variable ${NOPE} is not set or empty`},
		{"several missing vars", "${B}/${A}", "", `environment variable ${A}, ${B} is not set or empty`},
		{"empty var", "${EMPTY}", "", `environment variable ${EMPTY} is not set or empty`},
		{"tilde user", "~root/x", "", `only ~ and ~/ are supported, not ~user`},
		{"unterminated brace", "${HOME/x", "", `mounts[0] (source "${HOME/x", target "/t"): malformed variable reference in source "${HOME/x"`},
		{"empty braces", "a${}b", "", `malformed variable reference in source "a${}b"`},
		{"unterminated after a good var", "${VAULT}/${SUB", "", `malformed variable reference`},
		{"closing brace without opening", "a}b", "/proj/app/a}b", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveMounts([]Mount{{Source: tt.source, Target: "/t"}}, "/proj/app", fakeEnv(env), fakeHome("/home/me"))
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, tt.wantSource, got[0].Source)
		})
	}
}

func TestResolveMountsRefusesUnterminatedVariables(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		prefix := rapid.StringMatching(`[a-z/]*`).Draw(rt, "prefix")
		rest := rapid.StringMatching(`[A-Za-z0-9_/.]*`).Draw(rt, "rest")
		source := "/" + prefix + "${" + rest
		_, err := resolveMounts([]Mount{{Source: source, Target: "/t"}}, "/proj",
			func(string) (string, bool) { return "v", true }, fakeHome("/home/me"))
		require.Error(rt, err)
		assert.Contains(rt, err.Error(), "malformed variable reference")
	})
}

func TestResolveMountsDefaultsAndCleansTargets(t *testing.T) {
	cfg := &Config{Mounts: []Mount{
		{Source: "/a", Target: "/vault/"},
		{Source: "/b", Target: "/opt//x/../y", Mode: "ro"},
	}}
	before := append([]Mount(nil), cfg.Mounts...)
	got, err := cfg.ResolveMounts("/proj")
	require.NoError(t, err)
	assert.Equal(t, []Mount{
		{Source: "/a", Target: "/vault", Mode: "rw"},
		{Source: "/b", Target: "/opt/y", Mode: "ro"},
	}, got)
	assert.Equal(t, before, cfg.Mounts, "the config itself is left unchanged")
}

func TestResolveMountsErrors(t *testing.T) {
	t.Run("no mounts", func(t *testing.T) {
		got, err := (&Config{}).ResolveMounts("relative/is/fine/when/unused")
		require.NoError(t, err)
		assert.Empty(t, got)
	})
	t.Run("relative project dir", func(t *testing.T) {
		_, err := (&Config{Mounts: []Mount{{Source: "a", Target: "/t"}}}).ResolveMounts("proj")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "project directory must be absolute")
	})
	t.Run("invalid target is reported before expansion", func(t *testing.T) {
		_, err := resolveMounts([]Mount{{Source: "${NOPE}", Target: "/proc"}}, "/p", fakeEnv(nil), fakeHome("/h"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "target cannot be /proc")
	})
	t.Run("home directory unknown", func(t *testing.T) {
		_, err := resolveMounts([]Mount{{Source: "~/x", Target: "/t"}}, "/p", fakeEnv(nil), fakeHome(""))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "home directory is unknown")
	})
	t.Run("home directory lookup fails", func(t *testing.T) {
		failing := func() (string, error) { return "", assert.AnError }
		_, err := resolveMounts([]Mount{{Source: "~", Target: "/t"}}, "/p", fakeEnv(nil), failing)
		require.ErrorIs(t, err, assert.AnError)
	})
	t.Run("uses the host environment", func(t *testing.T) {
		t.Setenv("RIG_TEST_MOUNT_SRC", "/from/env")
		got, err := (&Config{Mounts: []Mount{{Source: "${RIG_TEST_MOUNT_SRC}/a", Target: "/t"}}}).ResolveMounts("/p")
		require.NoError(t, err)
		assert.Equal(t, "/from/env/a", got[0].Source)
	})
}

// mountPathGen draws container-ish paths that often hit the reserved ones.
func mountPathGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.Custom(func(rt *rapid.T) string {
			parts := rapid.SliceOfN(rapid.SampledFrom([]string{
				"", ".", "..", "workspace", ".rig", "proc", "sys", "dev", "var", "run", "docker.sock",
				"herdr", "herdr.sock", "vault", "usr", "x",
			}), 0, 5).Draw(rt, "parts")
			return "/" + strings.Join(parts, "/")
		}),
	)
}

// TestResolveMountsProperties checks that every accepted mount has an
// absolute, cleaned target outside /workspace and the reserved paths, that
// targets are unique, and that sources are absolute and cleaned.
func TestResolveMountsProperties(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 4).Draw(rt, "n")
		mounts := make([]Mount, n)
		for i := range mounts {
			mounts[i] = Mount{
				Source: rapid.SampledFrom([]string{"/a", "b", "~/c", "${V}/d", "../e"}).Draw(rt, "source"),
				Target: mountPathGen().Draw(rt, "target"),
				Mode:   rapid.SampledFrom([]string{"", "rw", "ro", "x"}).Draw(rt, "mode"),
			}
		}
		got, err := resolveMounts(mounts, "/proj", fakeEnv(map[string]string{"V": "/v"}), fakeHome("/home/me"))
		if err != nil {
			return
		}
		seen := map[string]bool{}
		for _, m := range got {
			assert.True(rt, strings.HasPrefix(m.Target, "/"), "%q is not absolute", m.Target)
			assert.Equal(rt, filepath.Clean(m.Target), m.Target)
			assert.NotEqual(rt, "/", m.Target)
			for _, reserved := range []string{"/workspace", "/var/run/docker.sock", "/run/herdr/herdr.sock", "/proc", "/sys", "/dev"} {
				assert.False(rt, m.Target == reserved || strings.HasPrefix(m.Target, reserved+"/"),
					"%q is at or under %s", m.Target, reserved)
			}
			assert.False(rt, seen[m.Target], "%q is used twice", m.Target)
			seen[m.Target] = true
			assert.Contains(rt, []string{"rw", "ro"}, m.Mode)
			assert.True(rt, filepath.IsAbs(m.Source), "%q is not absolute", m.Source)
			assert.Equal(rt, filepath.Clean(m.Source), m.Source)
		}
	})
}

// TestParseMountsNeverPanics feeds arbitrary YAML under mounts: to Parse,
// Validate and ResolveMounts.
func TestParseMountsNeverPanics(t *testing.T) {
	scalar := rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{"~", "${X}", "/workspace", "[", "{", "- a", "null", "1", ": :", "&a", "*a", "!!int"}),
	)
	rapid.Check(t, func(rt *rapid.T) {
		lines := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) string {
			indent := strings.Repeat(" ", rapid.IntRange(0, 6).Draw(rt, "indent"))
			key := rapid.SampledFrom([]string{"- ", "- source: ", "  source: ", "target: ", "  mode: ", "  target: ", ""}).Draw(rt, "key")
			return indent + key + scalar.Draw(rt, "value")
		}), 0, 8).Draw(rt, "lines")
		doc := "mounts:\n" + strings.Join(lines, "\n")
		assert.NotPanics(rt, func() {
			cfg, err := Parse([]byte(doc))
			if err != nil {
				return
			}
			_ = cfg.Validate()
			_, _ = cfg.ResolveMounts("/proj")
		})
	})
}

func TestParseWithMCP(t *testing.T) {
	cfg, err := Parse([]byte(`
mcp:
  notes:
    command: sometool
    args: [mcp, --dir, /vault]
    env:
      SOMETOOL_LOG: info
      API_TOKEN: ${HOST_API_TOKEN}
    agents: [claude, gemini]
  docs_2-x:
    command: other
`))
	require.NoError(t, err)
	assert.Equal(t, map[string]MCPServer{
		"notes": {
			Command: "sometool",
			Args:    []string{"mcp", "--dir", "/vault"},
			Env:     map[string]string{"SOMETOOL_LOG": "info", "API_TOKEN": "${HOST_API_TOKEN}"},
			Agents:  []string{"claude", "gemini"},
		},
		"docs_2-x": {Command: "other"},
	}, cfg.MCP, "env values are kept as written until resolution")
	require.NoError(t, cfg.Validate())
	assert.Equal(t, []string{"claude", "gemini"}, cfg.MCP["docs_2-x"].GetAgents(), "agents default to every installed agent")
	assert.Equal(t, []string{"claude", "gemini"}, cfg.MCP["notes"].GetAgents())
}

func TestParseRejectsUnknownMCPKeys(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"misspelt env", "mcp:\n  notes:\n    command: x\n    evn: {A: b}\n",
			`line 4: mcp server has unknown key "evn" (expected command, args, env, agents)`},
		{"misspelt agents via merge", "base: &b {agent: [claude]}\nmcp:\n  notes: {<<: *b, command: x}\n",
			`unknown key "agent"`},
		{"not a mapping", "mcp:\n  notes: sometool\n", "cannot unmarshal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestMCPValidation(t *testing.T) {
	tests := []struct {
		name    string
		servers map[string]MCPServer
		wantErr string // "" when valid
	}{
		{"no servers", nil, ""},
		{"minimal", map[string]MCPServer{"a": {Command: "x"}}, ""},
		{"one agent", map[string]MCPServer{"a": {Command: "x", Agents: []string{"gemini"}}}, ""},
		{"name with letters digits _ and -", map[string]MCPServer{"Ab_9-z": {Command: "x"}}, ""},
		{"name with a space", map[string]MCPServer{"my server": {Command: "x"}},
			`mcp server "my server": name must contain only letters, digits, _ and -`},
		{"name with a dot", map[string]MCPServer{"a.b": {Command: "x"}}, "name must contain only"},
		{"name with a slash", map[string]MCPServer{"a/b": {Command: "x"}}, "name must contain only"},
		{"empty name", map[string]MCPServer{"": {Command: "x"}}, "name must contain only"},
		{"no command", map[string]MCPServer{"a": {Args: []string{"x"}}}, `mcp server "a": command is required`},
		{"blank command", map[string]MCPServer{"a": {Command: "  "}}, "command is required"},
		{"unknown agent", map[string]MCPServer{"a": {Command: "x", Agents: []string{"codex"}}},
			`mcp server "a": unsupported agent "codex" (supported: claude, gemini)`},
		{"agent in the wrong case", map[string]MCPServer{"a": {Command: "x", Agents: []string{"Claude"}}}, "unsupported agent"},
		{"agent listed twice", map[string]MCPServer{"a": {Command: "x", Agents: []string{"claude", "claude"}}},
			`agent "claude" is listed twice`},
		{"empty agents list", map[string]MCPServer{"a": {Command: "x", Agents: []string{}}}, "agents cannot be empty"},
		{"first error in name order", map[string]MCPServer{"b": {}, "a": {Command: "x", Agents: []string{"codex"}}},
			`mcp server "a"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := (&Config{MCP: tt.servers}).Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestParseRejectsEmptyMCPAgents(t *testing.T) {
	cfg, err := Parse([]byte("mcp:\n  a:\n    command: x\n    agents: []\n"))
	require.NoError(t, err)
	require.Error(t, cfg.Validate())
}

// envFrom returns a lookupEnv over a fixed map.
func envFrom(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestResolveMCP(t *testing.T) {
	servers := map[string]MCPServer{
		"notes": {
			Command: "sometool",
			Args:    []string{"mcp"},
			Env: map[string]string{
				"LOG":   "info",
				"TOKEN": "${HOST_TOKEN}",
				"MIXED": "Bearer ${HOST_TOKEN}/${EMPTY}!",
				"BARE":  "pa$word $HOST_TOKEN",
			},
		},
		"search": {Command: "s", Env: map[string]string{"KEY": "${MISSING_KEY}", "OTHER": "${ALSO_MISSING}"}, Agents: []string{"gemini"}},
		"plain":  {Command: "p", Agents: []string{"claude"}},
	}
	env := envFrom(map[string]string{"HOST_TOKEN": "s3cret-value", "EMPTY": ""})
	resolved, skipped, err := resolveMCP(servers, env)
	require.NoError(t, err)

	assert.Equal(t, map[string]MCPServer{
		"notes": {
			Command: "sometool",
			Args:    []string{"mcp"},
			Env: map[string]string{
				"LOG":   "info",
				"TOKEN": "s3cret-value",
				"MIXED": "Bearer s3cret-value/!",
				"BARE":  "pa$word $HOST_TOKEN",
			},
			Agents: []string{"claude", "gemini"},
		},
		"plain": {Command: "p", Agents: []string{"claude"}},
	}, resolved, "only the server with a missing variable is dropped; literals and bare $NAME are kept")

	require.Len(t, skipped, 1)
	assert.Equal(t,
		`mcp server "search": environment variable ${ALSO_MISSING}, ${MISSING_KEY} is not set; the server is skipped`,
		skipped[0].Error())
	assert.Equal(t, "${MISSING_KEY}", servers["search"].Env["KEY"], "the config is not changed")
}

func TestResolveMCPNeverLeaksValues(t *testing.T) {
	const secret = "hunter2-SECRET"
	servers := map[string]MCPServer{
		"a": {Command: "x", Env: map[string]string{"TOKEN": secret + "${NOPE}"}},
		"b": {Command: "x", Env: map[string]string{"TOKEN": secret + "${unterminated"}},
		"c": {Command: "x", Env: map[string]string{"TOKEN": secret + "${not a name}"}},
		"d": {Command: "x", Env: map[string]string{"TOKEN": "${}" + secret}},
	}
	resolved, skipped, err := resolveMCP(servers, envFrom(map[string]string{"SET": secret}))
	require.NoError(t, err)
	assert.Empty(t, resolved)
	require.Len(t, skipped, 4)
	for _, e := range skipped {
		assert.NotContains(t, e.Error(), secret)
		assert.Contains(t, e.Error(), "the server is skipped")
	}
	assert.Contains(t, skipped[0].Error(), "${NOPE} is not set")
	assert.Contains(t, skipped[1].Error(), `mcp server "b": env TOKEN: malformed variable reference`)
	assert.Contains(t, skipped[2].Error(), "env TOKEN: malformed variable reference")
	assert.Contains(t, skipped[3].Error(), "env TOKEN: malformed variable reference")
}

func TestResolveMCPRefusesInvalidServers(t *testing.T) {
	resolved, skipped, err := resolveMCP(map[string]MCPServer{
		"ok":  {Command: "x"},
		"bad": {Command: "x", Agents: []string{"codex"}},
	}, envFrom(nil))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `mcp server "bad"`)
	assert.Nil(t, resolved)
	assert.Nil(t, skipped)
}

func TestResolveMCPEmpty(t *testing.T) {
	resolved, skipped, err := (&Config{}).ResolveMCP()
	require.NoError(t, err)
	assert.Empty(t, resolved)
	assert.Empty(t, skipped)
}

func TestResolveMCPUsesHostEnvironment(t *testing.T) {
	t.Setenv("RIG_TEST_MCP_TOKEN", "from-host")
	cfg := &Config{MCP: map[string]MCPServer{"a": {Command: "x", Env: map[string]string{"T": "${RIG_TEST_MCP_TOKEN}"}}}}
	resolved, skipped, err := cfg.ResolveMCP()
	require.NoError(t, err)
	assert.Empty(t, skipped)
	assert.Equal(t, "from-host", resolved["a"].Env["T"])
}

// TestResolveMCPProperties: every server is either resolved or skipped (never
// both), a resolved server's env has no unexpanded ${ when the host values
// have none, and no error contains an env or host value.
func TestResolveMCPProperties(t *testing.T) {
	varName := rapid.SampledFrom([]string{"A", "B", "C", "D"})
	valuePart := rapid.OneOf(
		rapid.StringMatching(`[a-z $}{]{0,6}`),
		rapid.Custom(func(rt *rapid.T) string { return "${" + varName.Draw(rt, "ref") + "}" }),
		rapid.SampledFrom([]string{"${", "${}", "$A", "${a-b}", "$${A}"}),
	)
	rapid.Check(t, func(rt *rapid.T) {
		host := map[string]string{}
		for _, n := range []string{"A", "B", "C", "D"} {
			if rapid.Bool().Draw(rt, "set "+n) {
				host[n] = "HOSTVAL" + rapid.StringMatching(`[a-z$]{0,4}`).Draw(rt, "value "+n)
			}
		}
		servers := map[string]MCPServer{}
		for i := range rapid.IntRange(0, 4).Draw(rt, "servers") {
			env := map[string]string{}
			for j := range rapid.IntRange(0, 3).Draw(rt, "env") {
				parts := rapid.SliceOfN(valuePart, 0, 4).Draw(rt, "parts")
				env[string(rune('K'+j))] = "LIT" + strings.Join(parts, "")
			}
			servers[string(rune('a'+i))] = MCPServer{Command: "x", Env: env}
		}
		resolved, skipped, err := resolveMCP(servers, envFrom(host))
		require.NoError(rt, err)
		assert.Equal(rt, len(servers), len(resolved)+len(skipped))
		for name, s := range resolved {
			assert.Len(rt, s.Env, len(servers[name].Env))
			for _, v := range s.Env {
				assert.NotContains(rt, v, "${")
			}
		}
		for _, e := range skipped {
			assert.NotContains(rt, e.Error(), "HOSTVAL")
			assert.NotContains(rt, e.Error(), "LIT")
		}
	})
}

// TestParseMCPNeverPanics feeds arbitrary YAML under mcp: to Parse, Validate
// and resolution.
func TestParseMCPNeverPanics(t *testing.T) {
	scalar := rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{"${X}", "${", "[claude]", "[", "{", "- a", "null", "1", ": :", "&a", "*a", "!!int", "codex"}),
	)
	rapid.Check(t, func(rt *rapid.T) {
		lines := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) string {
			indent := strings.Repeat(" ", rapid.IntRange(0, 6).Draw(rt, "indent"))
			key := rapid.SampledFrom([]string{"notes: ", "command: ", "args: ", "env: ", "agents: ", "  X: ", "- ", "a b: ", ""}).Draw(rt, "key")
			return indent + key + scalar.Draw(rt, "value")
		}), 0, 8).Draw(rt, "lines")
		doc := "mcp:\n" + strings.Join(lines, "\n")
		assert.NotPanics(rt, func() {
			cfg, err := Parse([]byte(doc))
			if err != nil {
				return
			}
			_ = cfg.Validate()
			_, _, _ = resolveMCP(cfg.MCP, envFrom(map[string]string{"X": "v"}))
		})
	})
}
