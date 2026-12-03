// Package dockerfile generates the image's Dockerfile and in-image scripts from the config.
package dockerfile

import (
	_ "embed"
	"strings"
)

//go:embed scripts/rig-md-server.js
var markdownServerScript string

//go:embed scripts/rig-md-client.js
var markdownClientJS string

//go:embed scripts/rig-md-styles.css
var markdownCSS string

//go:embed scripts/rig-sandbox-skill.md
var rigSandboxSkill string

//go:embed scripts/rig-herdr-claude-hook.sh
var herdrClaudeHook string

//go:embed scripts/rig-nvim-init.lua
var nvimInitScript string

//go:embed scripts/rig-mcp-sync.js
var mcpSyncScript string

//go:embed scripts/rig-update.sh.tmpl
var updateScriptTemplate string

// GetMarkdownServerScript returns the server JS with CSS and client JS injected.
func GetMarkdownServerScript() string {
	// Escape the CSS and client JS for embedding as JS string literals
	cssEscaped := escapeForJSString(markdownCSS)
	clientJSEscaped := escapeForJSString(markdownClientJS)

	s := markdownServerScript
	s = strings.Replace(s, "RIG_INJECTED_CSS", "`"+cssEscaped+"`", 1)
	s = strings.Replace(s, "RIG_INJECTED_CLIENT_JS", "`"+clientJSEscaped+"`", 1)
	return s
}

// escapeForJSString escapes content for safe embedding inside a JS template literal (backticks).
func escapeForJSString(s string) string {
	// Escape backticks and ${} template expressions
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "`", "\\`")
	s = strings.ReplaceAll(s, "${", "\\${")
	return s
}
