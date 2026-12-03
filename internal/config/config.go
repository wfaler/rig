// Package config parses and validates .rig.yml.
package config

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the .assistant.yml file
type Config struct {
	Languages      map[string]LanguageConfig `yaml:"languages"`
	Ports          []string                  `yaml:"ports"`
	Env            map[string]string         `yaml:"env"`
	CodeServer     *CodeServerConfig         `yaml:"code_server"`
	MarkdownServer *MarkdownServerConfig     `yaml:"markdown_server"`
	Herdr          *HerdrConfig              `yaml:"herdr"`
	Claude         *ClaudeConfig             `yaml:"claude"`
	Neovim         *NeovimConfig             `yaml:"neovim"`
	Shell          string                    `yaml:"shell"`  // bash (default), zsh, fish
	Mounts         []Mount                   `yaml:"mounts"` // extra bind mounts (long form only)
	MCP            map[string]MCPServer      `yaml:"mcp"`    // MCP servers by name, set up in the agents
}

// SupportedShells lists valid shell options
var SupportedShells = map[string]bool{
	"bash": true,
	"zsh":  true,
	"fish": true,
}

// GetShell returns the configured shell, defaulting to zsh (with oh-my-zsh)
func (c *Config) GetShell() string {
	if c.Shell == "" {
		return "zsh"
	}
	return c.Shell
}

// CodeServerConfig defines code-server (VS Code in browser) settings
type CodeServerConfig struct {
	Enabled    bool     `yaml:"enabled"`    // Enable code-server
	Port       int      `yaml:"port"`       // Port for code-server (default: 8080)
	Theme      string   `yaml:"theme"`      // VS Code theme (default: "Default Dark Modern")
	Extensions []string `yaml:"extensions"` // Additional extensions to install
}

// IsCodeServerEnabled returns true if code-server is enabled
func (c *Config) IsCodeServerEnabled() bool {
	return c.CodeServer != nil && c.CodeServer.Enabled
}

// GetCodeServerPort returns the code-server port, defaulting to 8080
func (c *Config) GetCodeServerPort() int {
	if c.CodeServer == nil || c.CodeServer.Port == 0 {
		return 8080
	}
	return c.CodeServer.Port
}

// GetCodeServerTheme returns the code-server theme, defaulting to "Default Dark Modern"
func (c *Config) GetCodeServerTheme() string {
	if c.CodeServer == nil || c.CodeServer.Theme == "" {
		return "Default Dark Modern"
	}
	return c.CodeServer.Theme
}

// GetCodeServerExtensions returns additional extensions to install
func (c *Config) GetCodeServerExtensions() []string {
	if c.CodeServer == nil {
		return nil
	}
	return c.CodeServer.Extensions
}

// MarkdownServerConfig defines markdown server settings
type MarkdownServerConfig struct {
	Enabled bool `yaml:"enabled"` // Enable/disable markdown server
	Port    int  `yaml:"port"`    // Port for markdown server (default: 3030)
}

// IsMarkdownServerEnabled returns true if the markdown server is enabled.
// It is disabled by default and only runs when explicitly enabled.
func (c *Config) IsMarkdownServerEnabled() bool {
	return c.MarkdownServer != nil && c.MarkdownServer.Enabled
}

// GetMarkdownServerPort returns the markdown server port, defaulting to 3030
func (c *Config) GetMarkdownServerPort() int {
	if c.MarkdownServer == nil || c.MarkdownServer.Port == 0 {
		return 3030
	}
	return c.MarkdownServer.Port
}

// HerdrConfig defines integration with the herdr terminal agent multiplexer.
// When rig runs inside a herdr-managed pane, this controls whether the herdr
// CLI and agent skill are baked into the image so the containerized agent can
// talk back to the herdr socket.
type HerdrConfig struct {
	Enabled *bool  `yaml:"enabled"` // nil means "default" (enabled)
	Agent   string `yaml:"agent"`   // HERDR_AGENT value herdr uses to detect the agent (default: "claude")
}

// SupportedHerdrAgents lists the agent identifiers herdr can be told to detect.
var SupportedHerdrAgents = map[string]bool{
	"claude": true,
	"gemini": true,
	"codex":  true,
}

// DefaultHerdrAgent is used when no herdr.agent is configured.
const DefaultHerdrAgent = "claude"

// IsHerdrEnabled reports whether herdr integration should be baked into the
// image. It is enabled by default unless explicitly disabled.
func (c *Config) IsHerdrEnabled() bool {
	if c.Herdr == nil || c.Herdr.Enabled == nil {
		return true // enabled by default
	}
	return *c.Herdr.Enabled
}

// GetHerdrAgent returns the configured HERDR_AGENT value, defaulting to "claude".
func (c *Config) GetHerdrAgent() string {
	if c.Herdr == nil || c.Herdr.Agent == "" {
		return DefaultHerdrAgent
	}
	return c.Herdr.Agent
}

// ClaudeConfig defines how Claude Code's own state is handled in the container.
type ClaudeConfig struct {
	// PersistState links Claude Code's per-project state (auto-memory and
	// session transcripts) into the workspace so it survives container
	// recreation. nil means "default" (enabled).
	PersistState *bool `yaml:"persist_state"`
}

// IsClaudeStatePersisted reports whether Claude Code's per-project state
// should be kept in the workspace. It is enabled by default unless explicitly
// disabled.
func (c *Config) IsClaudeStatePersisted() bool {
	if c.Claude == nil || c.Claude.PersistState == nil {
		return true // enabled by default
	}
	return *c.Claude.PersistState
}

// NeovimConfig defines whether Neovim is installed and which config it uses.
type NeovimConfig struct {
	Enabled *bool             `yaml:"enabled"` // nil means "default" (enabled)
	Config  *NeovimConfigRepo `yaml:"config"`  // nil means Neovim's defaults
}

// NeovimConfigRepo locates a Neovim config in a git repository. It is cloned
// into the image at build time, and its plugins and tools are pre-installed.
type NeovimConfigRepo struct {
	Repo string `yaml:"repo"` // https URL of the git repository
	Path string `yaml:"path"` // directory within the repository (default: its root)
	Ref  string `yaml:"ref"`  // branch or tag to check out (default: the default branch)
}

// safeGitWordPattern restricts a Neovim config ref or path to characters that
// are safe in git arguments and shell words.
var safeGitWordPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// IsNeovimEnabled reports whether Neovim should be installed. It is enabled by
// default unless explicitly disabled.
func (c *Config) IsNeovimEnabled() bool {
	if c.Neovim == nil || c.Neovim.Enabled == nil {
		return true // enabled by default
	}
	return *c.Neovim.Enabled
}

// GetNeovimConfigRepo returns the Neovim config repository to install, or nil
// when Neovim is disabled or should run with its defaults.
func (c *Config) GetNeovimConfigRepo() *NeovimConfigRepo {
	if !c.IsNeovimEnabled() || c.Neovim == nil || c.Neovim.Config == nil {
		return nil
	}
	return c.Neovim.Config
}

// validateNeovimConfigRepo checks a Neovim config repository. The values end
// up as git arguments in the image build, so they are kept to safe forms.
func validateNeovimConfigRepo(r *NeovimConfigRepo) error {
	u, err := url.Parse(r.Repo)
	if err != nil || u.Scheme != "https" || u.Host == "" || strings.ContainsAny(r.Repo, " \t\n'\"\\") {
		return fmt.Errorf("neovim.config.repo must be an https git URL, got %q", r.Repo)
	}
	if r.Path != "" && !isSafeRelativePath(r.Path) {
		return fmt.Errorf("neovim.config.path must be a relative path within the repository, got %q", r.Path)
	}
	if r.Ref != "" && (!safeGitWordPattern.MatchString(r.Ref) || strings.HasPrefix(r.Ref, "-") || strings.Contains(r.Ref, "..")) {
		return fmt.Errorf("neovim.config.ref must be a branch or tag name, got %q", r.Ref)
	}
	return nil
}

// isSafeRelativePath reports whether p is a relative path that stays within
// its root and contains only safe characters.
func isSafeRelativePath(p string) bool {
	if !safeGitWordPattern.MatchString(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "-") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// GetAllPorts returns all configured ports, including code-server port if enabled
func (c *Config) GetAllPorts() []string {
	ports := make([]string, len(c.Ports))
	copy(ports, c.Ports)

	if c.IsCodeServerEnabled() {
		csPort := fmt.Sprintf("%d", c.GetCodeServerPort())
		// Check if port is already in the list
		found := false
		for _, p := range ports {
			if p == csPort || strings.HasPrefix(p, csPort+":") || strings.HasSuffix(p, ":"+csPort) {
				found = true
				break
			}
		}
		if !found {
			ports = append(ports, csPort)
		}
	}

	if c.IsMarkdownServerEnabled() {
		mdPort := fmt.Sprintf("%d", c.GetMarkdownServerPort())
		found := false
		for _, p := range ports {
			if p == mdPort || strings.HasPrefix(p, mdPort+":") || strings.HasSuffix(p, ":"+mdPort) {
				found = true
				break
			}
		}
		if !found {
			ports = append(ports, mdPort)
		}
	}

	return ports
}

// LanguageConfig defines a language runtime configuration
type LanguageConfig struct {
	Version      string            `yaml:"version"`       // "20.10.0", "lts", "latest", or "" (defaults to latest)
	BuildSystems map[string]string `yaml:"build_systems"` // Build systems with optional versions (e.g., "gradle": "8.5" or "maven": "true")
}

// SupportedLanguages lists valid language identifiers
var SupportedLanguages = map[string]bool{
	"go":     true,
	"node":   true,
	"rust":   true,
	"java":   true,
	"python": true,
	"ruby":   true,
}

// BuildSystemsForLanguage maps languages to their valid build systems
var BuildSystemsForLanguage = map[string][]string{
	"go":     {}, // built-in
	"node":   {"npm", "yarn", "pnpm"},
	"rust":   {"cargo"},
	"java":   {"gradle", "maven", "ant", "sbt"},
	"python": {"pip", "poetry", "pipenv", "uv"},
	"ruby":   {"bundler", "gem"},
}

// Load reads and parses the config file from the given path
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	return Parse(data)
}

// Parse parses config from YAML bytes
func Parse(data []byte) (*Config, error) {
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// Initialize maps if nil
	if cfg.Languages == nil {
		cfg.Languages = make(map[string]LanguageConfig)
	}
	if cfg.Env == nil {
		cfg.Env = make(map[string]string)
	}

	return &cfg, nil
}

// ExpandEnvVars replaces ${VAR} patterns with host environment values
func (c *Config) ExpandEnvVars() {
	for key, value := range c.Env {
		c.Env[key] = os.Expand(value, os.Getenv)
	}
}

// Validate checks the config for errors
func (c *Config) Validate() error {
	// Validate languages
	for lang, langCfg := range c.Languages {
		if !SupportedLanguages[lang] {
			return fmt.Errorf("unsupported language: %s (supported: go, node, rust, java, python, ruby)", lang)
		}

		// Validate build systems (supports both legacy single and new multiple format)
		buildSystems := langCfg.GetBuildSystems()
		validSystems := BuildSystemsForLanguage[lang]
		for bs := range buildSystems {
			if !contains(validSystems, bs) {
				return fmt.Errorf("invalid build system %q for language %s (valid: %s)",
					bs, lang, strings.Join(validSystems, ", "))
			}
		}
	}

	// Validate port format
	for _, port := range c.Ports {
		if err := validatePortSpec(port); err != nil {
			return fmt.Errorf("invalid port %q: %w", port, err)
		}
	}

	// Validate shell
	if c.Shell != "" && !SupportedShells[c.Shell] {
		return fmt.Errorf("unsupported shell: %s (supported: bash, zsh, fish)", c.Shell)
	}

	// Validate herdr agent
	if c.Herdr != nil && c.Herdr.Agent != "" && !SupportedHerdrAgents[c.Herdr.Agent] {
		return fmt.Errorf("unsupported herdr agent: %s (supported: claude, gemini, codex)", c.Herdr.Agent)
	}

	// Validate the Neovim config repository
	if c.Neovim != nil && c.Neovim.Config != nil {
		if err := validateNeovimConfigRepo(c.Neovim.Config); err != nil {
			return err
		}
	}

	// Validate mount modes and targets (sources are expanded and checked later)
	if err := validateMounts(c.Mounts); err != nil {
		return err
	}

	// Validate MCP server names, commands and agents (env is resolved later)
	return validateMCP(c.MCP)
}

// HasLanguage checks if a specific language is configured
func (c *Config) HasLanguage(lang string) bool {
	_, ok := c.Languages[lang]
	return ok
}

// GetVersion returns the version for a language, defaulting to "latest" if not specified
func (lc *LanguageConfig) GetVersion() string {
	if lc.Version == "" {
		return "latest"
	}
	return lc.Version
}

// GetBuildSystems returns a normalized map of build systems to their versions.
// Values of "true" or "latest" are normalized to "" (meaning latest/default version).
// Returns nil if no build systems are configured.
func (lc *LanguageConfig) GetBuildSystems() map[string]string {
	if len(lc.BuildSystems) == 0 {
		return nil
	}

	result := make(map[string]string)
	for bs, ver := range lc.BuildSystems {
		if ver == "true" || ver == "latest" {
			result[bs] = ""
		} else {
			result[bs] = ver
		}
	}
	return result
}

// validatePortSpec validates a port specification in format "port" or "host:container"
func validatePortSpec(spec string) error {
	parts := strings.Split(spec, ":")

	switch len(parts) {
	case 1:
		// Single port: "8080"
		if _, err := strconv.Atoi(parts[0]); err != nil {
			return fmt.Errorf("invalid port number: %s", parts[0])
		}
	case 2:
		// Host:Container mapping: "8080:8080"
		if _, err := strconv.Atoi(parts[0]); err != nil {
			return fmt.Errorf("invalid host port: %s", parts[0])
		}
		if _, err := strconv.Atoi(parts[1]); err != nil {
			return fmt.Errorf("invalid container port: %s", parts[1])
		}
	default:
		return fmt.Errorf("invalid format, expected 'port' or 'host:container'")
	}

	return nil
}

// contains checks if a string slice contains a value
func contains(slice []string, val string) bool {
	for _, item := range slice {
		if item == val {
			return true
		}
	}
	return false
}
