package dockerfile

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"

	"github.com/wfaler/rig/internal/config"
	"github.com/wfaler/rig/internal/herdr"
)

const (
	// RigStateDir holds state rig keeps in the workspace so it survives
	// container recreation. It contains a self-ignoring .gitignore.
	RigStateDir = "/workspace/.rig"

	// ClaudeStateDir is where Claude Code's per-project state (auto-memory
	// and session transcripts) is kept.
	ClaudeStateDir = RigStateDir + "/claude"
)

// TemplateData holds the data passed to the Dockerfile template
type TemplateData struct {
	LanguageInstalls     string
	BuildSystemInstalls  string
	HasNode              bool
	HasJava              bool
	Env                  map[string]string
	CodeServer           bool
	CodeServerPort       int
	CodeServerTheme      string
	CodeServerExtensions []string
	MarkdownServer       bool
	MarkdownServerPort   int
	Herdr                bool
	HerdrAgent           string
	HerdrSocketPath      string
	Shell                string
	Neovim               bool
	NeovimConfigClone    string
	NeovimSetup          string
	PersistClaudeState   bool
	RigStateDir          string
	ClaudeStateDir       string

	// Install commands shared with the update script
	AgentNPMPackages       string
	MarkdownNPMPackage     string
	HerdrBinaryURL         string
	HerdrSkillURL          string
	HerdrBinPath           string
	HerdrClaudeHookPath    string
	HerdrClaudeHookInstall string
	CodeServerInstall      string
	NeovimInstall          string
	NeovimAliases          string
	NvimInitScriptPath     string
	UpdateScriptPath       string
	MCPSyncPath            string
	MCPSyncFile            string
	MCPSyncRun             string
}

// BuildContext holds the Dockerfile and any extra files needed in the build context
type BuildContext struct {
	Dockerfile string
	ExtraFiles map[string][]byte // filename -> content
}

// Generate creates a Dockerfile string from the config
func Generate(cfg *config.Config) (*BuildContext, error) {
	// Build language installation commands
	var langInstalls []string
	for lang, langCfg := range cfg.Languages {
		install := GenerateLanguageInstall(lang, langCfg)
		if install != "" {
			langInstalls = append(langInstalls, install)
		}
	}

	// Build build system installation commands
	var bsInstalls []string
	for lang, langCfg := range cfg.Languages {
		install := GenerateBuildSystemInstall(lang, langCfg)
		if install != "" {
			bsInstalls = append(bsInstalls, install)
		}
	}

	// Get VS Code extensions from config (user specifies all extensions explicitly)
	var extensions []string
	if cfg.IsCodeServerEnabled() {
		extensions = cfg.GetCodeServerExtensions()
	}

	data := TemplateData{
		LanguageInstalls:       strings.Join(langInstalls, "\n\n"),
		BuildSystemInstalls:    strings.Join(bsInstalls, "\n\n"),
		HasNode:                cfg.HasLanguage("node"),
		HasJava:                cfg.HasLanguage("java"),
		Env:                    cfg.Env,
		CodeServer:             cfg.IsCodeServerEnabled(),
		CodeServerPort:         cfg.GetCodeServerPort(),
		CodeServerTheme:        cfg.GetCodeServerTheme(),
		CodeServerExtensions:   extensions,
		MarkdownServer:         cfg.IsMarkdownServerEnabled(),
		MarkdownServerPort:     cfg.GetMarkdownServerPort(),
		Herdr:                  cfg.IsHerdrEnabled(),
		HerdrAgent:             cfg.GetHerdrAgent(),
		HerdrSocketPath:        herdr.ContainerSocketPath,
		Shell:                  cfg.GetShell(),
		Neovim:                 cfg.IsNeovimEnabled(),
		PersistClaudeState:     cfg.IsClaudeStatePersisted(),
		RigStateDir:            RigStateDir,
		ClaudeStateDir:         ClaudeStateDir,
		AgentNPMPackages:       agentNPMPackages,
		MarkdownNPMPackage:     markdownNPMPackage,
		HerdrBinaryURL:         herdrBinaryURL,
		HerdrSkillURL:          herdrSkillURL,
		HerdrBinPath:           herdr.ContainerBinPath,
		HerdrClaudeHookPath:    HerdrClaudeHookPath,
		HerdrClaudeHookInstall: herdrClaudeHookInstall,
		CodeServerInstall:      codeServerInstall,
		NeovimInstall:          neovimInstall,
		NeovimAliases:          neovimAliases(vimAliasDir, NvimBinPath),
		NvimInitScriptPath:     NvimInitScriptPath,
		UpdateScriptPath:       UpdateScriptPath,
		MCPSyncPath:            MCPSyncPath,
		MCPSyncFile:            mcpSyncFile,
		MCPSyncRun:             mcpSyncRun,
	}
	if repo := cfg.GetNeovimConfigRepo(); repo != nil {
		data.NeovimConfigClone = neovimConfigClone(repo)
		data.NeovimSetup = neovimSetup(cfg, false)
	}

	tmpl, err := template.New("dockerfile").Parse(BaseTemplate)
	if err != nil {
		return nil, fmt.Errorf("parsing template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("executing template: %w", err)
	}

	ctx := &BuildContext{
		Dockerfile: buf.String(),
		ExtraFiles: make(map[string][]byte),
	}

	updateScript, err := GenerateUpdateScript(cfg)
	if err != nil {
		return nil, err
	}
	ctx.ExtraFiles[updateScriptFile] = []byte(updateScript)
	ctx.ExtraFiles[mcpSyncFile] = []byte(mcpSyncScript)

	if cfg.IsMarkdownServerEnabled() {
		ctx.ExtraFiles["rig-md-server.js"] = []byte(GetMarkdownServerScript())
	}

	if cfg.IsHerdrEnabled() {
		ctx.ExtraFiles["rig-sandbox-skill.md"] = []byte(rigSandboxSkill)
		ctx.ExtraFiles[herdrClaudeHookFile] = []byte(herdrClaudeHook)
	}

	if cfg.GetNeovimConfigRepo() != nil {
		ctx.ExtraFiles[nvimInitScriptFile] = []byte(nvimInitScript)
	}

	return ctx, nil
}
