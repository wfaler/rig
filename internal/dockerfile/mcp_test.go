package dockerfile

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wfaler/rig/internal/config"
)

// secretValue is an env value that must never appear in rig-mcp-sync output.
const secretValue = "s3cr3t-T0KEN=xyz"

func TestGenerateInstallsMCPSync(t *testing.T) {
	configs := map[string]*config.Config{
		"no mcp servers": {},
		"with mcp servers": {MCP: map[string]config.MCPServer{
			"notes": {Command: "sometool", Env: map[string]string{"TOKEN": secretValue}},
		}},
		"bash, no optional features": {Shell: "bash", Herdr: &config.HerdrConfig{Enabled: boolPtr(false)}},
	}
	for name, cfg := range configs {
		t.Run(name, func(t *testing.T) {
			ctx, err := Generate(cfg)
			require.NoError(t, err)

			assert.Equal(t, mcpSyncScript, string(ctx.ExtraFiles["rig-mcp-sync"]))
			assert.Contains(t, ctx.Dockerfile, "COPY rig-mcp-sync /usr/local/bin/rig-mcp-sync\n")
			assert.Contains(t, ctx.Dockerfile, "RUN chmod 755 /usr/local/bin/rig-mcp-sync\n")

			call := `'  if ! (cd "$HOME" && "$HOME/.local/bin/mise" exec -- node /usr/local/bin/rig-mcp-sync); then' \`
			assert.Contains(t, ctx.Dockerfile, call)
			assert.Less(t, strings.Index(ctx.Dockerfile, call), strings.Index(ctx.Dockerfile, `'exec "$@"'`),
				"the entrypoint syncs before it runs the command")
			assert.NotContains(t, ctx.Dockerfile, secretValue, "env values never reach an image layer")
		})
	}
}

func TestMCPSyncRunHasNoSingleQuote(t *testing.T) {
	assert.NotContains(t, mcpSyncRun, "'", "the entrypoint embeds it in a single-quoted line")
}

// TestEntrypointMCPSyncFailureWarns runs the generated entrypoint with a
// failing sync: the container still starts, with a warning.
func TestEntrypointMCPSyncFailureWarns(t *testing.T) {
	requireBash(t)
	for _, tc := range []struct {
		name     string
		rigMCP   string
		syncExit string
		record   bool
		synced   bool
		warning  bool
	}{
		{name: "sync failure warns and the command still runs", rigMCP: `{"a":{"command":"x"}}`, syncExit: "1", synced: true, warning: true},
		{name: "sync success is quiet", rigMCP: `{"a":{"command":"x"}}`, syncExit: "0", synced: true},
		{name: "a record alone still syncs, to remove servers", syncExit: "0", record: true, synced: true},
		{name: "no servers and no record skips the sync"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			entrypoint := writeEntrypoint(t, home)
			bin := filepath.Join(home, ".local", "bin")
			require.NoError(t, os.MkdirAll(bin, 0o755))
			log := filepath.Join(home, "mise.log")
			writeExecutable(t, bin, "mise", "#!/bin/sh\necho \"$*\" >> \""+log+"\"\nexit \"${SYNC_EXIT:-0}\"\n")
			if tc.record {
				require.NoError(t, os.MkdirAll(filepath.Join(home, ".rig"), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(home, ".rig", "mcp-managed.json"), []byte(`{}`), 0o600))
			}

			cmd := exec.Command("bash", entrypoint, "echo", "started")
			cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "SYNC_EXIT=" + tc.syncExit}
			if tc.rigMCP != "" {
				cmd.Env = append(cmd.Env, "RIG_MCP="+tc.rigMCP)
			}
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			require.NoError(t, cmd.Run())

			assert.Contains(t, stdout.String(), "started")
			calls, err := os.ReadFile(log)
			if tc.synced {
				require.NoError(t, err)
				assert.Equal(t, "exec -- node /usr/local/bin/rig-mcp-sync\n", string(calls))
			} else {
				assert.True(t, os.IsNotExist(err), "mise must not run")
			}
			if tc.warning {
				assert.Contains(t, stderr.String(), "warning: rig-mcp-sync failed")
			} else {
				assert.NotContains(t, stderr.String(), "rig-mcp-sync")
			}
		})
	}
}

// writeEntrypoint renders the entrypoint the Dockerfile writes, by running
// its printf into a file under dir, and returns the file's path.
func writeEntrypoint(t *testing.T, dir string) string {
	t.Helper()
	ctx, err := Generate(&config.Config{Shell: "bash", Herdr: &config.HerdrConfig{Enabled: boolPtr(false)}})
	require.NoError(t, err)
	re := regexp.MustCompile(`(?s)RUN (printf '%s\\n' '#!/bin/bash'.*?) > /usr/local/bin/docker-entrypoint\.sh`)
	m := re.FindStringSubmatch(ctx.Dockerfile)
	require.NotNil(t, m, "entrypoint printf not found")
	path := filepath.Join(dir, "docker-entrypoint.sh")
	out, err := exec.Command("bash", "-c", m[1]+` > "$0"`, path).CombinedOutput()
	require.NoError(t, err, string(out))
	return path
}

func TestUpdateScriptRunsMCPStep(t *testing.T) {
	h := newUpdateScriptHarness(t)

	stdout, _, code := h.run(t, nil, "--list")
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, "  mcp          MCP servers from .rig.yml")

	_, _, code = h.run(t, nil, "mcp")
	assert.Equal(t, 0, code)
	assert.Equal(t, []string{"mise exec -- node /usr/local/bin/rig-mcp-sync"}, h.calls(t))

	_, stderr, code := h.run(t, []string{"FAIL_MISE=1"}, "mcp")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "==> mcp: FAILED")
}

// fakeClaude stands in for Claude Code's `claude mcp add-json/remove --scope
// user`: it logs its arguments (with the JSON replaced by "<json>") and edits
// $HOME/.claude.json as the real CLI does, failing like it on a duplicate add
// or a missing remove. FAKE_CLAUDE_FAIL=1 makes it fail, echoing its
// arguments as a CLI error might.
const fakeClaude = `#!/usr/bin/env node
const fs = require('fs');
const args = process.argv.slice(2);
const file = (process.env.CLAUDE_CONFIG_DIR || process.env.HOME) + '/.claude.json';
const logged = args.map((a) => (a.startsWith('{') ? '<json>' : a)).join(' ');
fs.appendFileSync(process.env.HOME + '/claude-calls.log', logged + '\n');
if (process.env.FAKE_CLAUDE_FAIL === '1') {
  process.stderr.write('boom: ' + args.join(' ') + '\n');
  process.exit(1);
}
let cfg = {};
try { cfg = JSON.parse(fs.readFileSync(file, 'utf8')); } catch (e) {}
cfg.mcpServers = cfg.mcpServers || {};
const sep = args.indexOf('--');
const name = args[sep + 1];
if (args[1] === 'add-json') {
  if (name in cfg.mcpServers) { console.error('MCP server ' + name + ' already exists in user config'); process.exit(1); }
  cfg.mcpServers[name] = JSON.parse(args[sep + 2]);
} else if (args[1] === 'remove') {
  if (!(name in cfg.mcpServers)) { console.error('No MCP server named "' + name + '" in user scope'); process.exit(1); }
  delete cfg.mcpServers[name];
}
fs.writeFileSync(file, JSON.stringify(cfg));
`

type mcpSyncHarness struct {
	home    string
	stubBin string // holds the fake claude, when the CLI is present
	node    string
}

type mcpSyncResult struct {
	stdout, stderr string
	code           int
}

func newMCPSyncHarness(t *testing.T, withClaudeCLI bool) *mcpSyncHarness {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node not available: %v", err)
	}
	h := &mcpSyncHarness{home: t.TempDir(), node: node, stubBin: t.TempDir()}
	if withClaudeCLI {
		writeExecutable(t, h.stubBin, "claude", fakeClaude)
	}
	return h
}

func (h *mcpSyncHarness) run(t *testing.T, rigMCP *string, extraEnv ...string) mcpSyncResult {
	t.Helper()
	script := filepath.Join(t.TempDir(), "rig-mcp-sync")
	require.NoError(t, os.WriteFile(script, []byte(mcpSyncScript), 0o755))
	cmd := exec.Command(h.node, script)
	cmd.Env = append([]string{"HOME=" + h.home, "PATH=" + h.stubBin + ":" + filepath.Dir(h.node)}, extraEnv...)
	if rigMCP != nil {
		cmd.Env = append(cmd.Env, "RIG_MCP="+*rigMCP)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else {
		require.NoError(t, err)
	}
	res := mcpSyncResult{stdout: stdout.String(), stderr: stderr.String(), code: code}
	assert.NotContains(t, res.stdout, secretValue, "env values are never printed")
	assert.NotContains(t, res.stderr, secretValue, "env values are never printed")
	assert.NotContains(t, res.stdout, "s3cr3t", "env values are never printed")
	assert.NotContains(t, res.stderr, "s3cr3t", "env values are never printed")
	return res
}

func (h *mcpSyncHarness) path(rel string) string { return filepath.Join(h.home, rel) }

func (h *mcpSyncHarness) writeJSON(t *testing.T, rel, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(h.path(rel)), 0o755))
	require.NoError(t, os.WriteFile(h.path(rel), []byte(content), 0o600))
}

func (h *mcpSyncHarness) readJSON(t *testing.T, rel string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(h.path(rel))
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func (h *mcpSyncHarness) servers(t *testing.T, rel string) map[string]any {
	t.Helper()
	servers, _ := h.readJSON(t, rel)["mcpServers"].(map[string]any)
	return servers
}

func (h *mcpSyncHarness) claudeCalls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(h.path("claude-calls.log"))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func strPtr(s string) *string { return &s }

const (
	claudeFile = ".claude.json"
	geminiFile = ".gemini/settings.json"
	recordFile = ".rig/mcp-managed.json"
)

// notesSpec is RIG_MCP with one server for both agents.
var notesSpec = `{"notes":{"command":"sometool","args":["mcp","--dir","/vault"],"env":{"TOKEN":"` + secretValue + `"},"agents":["claude","gemini"]}}`

func TestMCPSyncAdds(t *testing.T) {
	for _, withCLI := range []bool{true, false} {
		name := "claude through its CLI"
		if !withCLI {
			name = "claude without its CLI: config edited directly"
		}
		t.Run(name, func(t *testing.T) {
			h := newMCPSyncHarness(t, withCLI)
			h.writeJSON(t, geminiFile, `{"theme":"dark","mcpServers":{"mine":{"command":"own"}}}`)

			res := h.run(t, &notesSpec)
			assert.Equal(t, 0, res.code, res.stderr)
			assert.Contains(t, res.stdout, `claude: added MCP server "notes"`)
			assert.Contains(t, res.stdout, `gemini: added MCP server "notes"`)

			want := map[string]any{
				"command": "sometool", "args": []any{"mcp", "--dir", "/vault"},
				"env": map[string]any{"TOKEN": secretValue},
			}
			gemini := h.readJSON(t, geminiFile)
			assert.Equal(t, "dark", gemini["theme"], "other settings are kept")
			assert.Equal(t, want, h.servers(t, geminiFile)["notes"])
			assert.Equal(t, map[string]any{"command": "own"}, h.servers(t, geminiFile)["mine"], "other servers are kept")

			want["type"] = "stdio"
			assert.Equal(t, want, h.servers(t, claudeFile)["notes"])
			if withCLI {
				assert.Equal(t, []string{"mcp add-json --scope user -- notes <json>"}, h.claudeCalls(t))
			}

			assert.Equal(t, map[string]any{"claude": []any{"notes"}, "gemini": []any{"notes"}}, h.readJSON(t, recordFile))
		})
	}
}

func TestMCPSyncUnchangedDoesNothing(t *testing.T) {
	h := newMCPSyncHarness(t, true)
	require.Equal(t, 0, h.run(t, &notesSpec).code)
	require.NoError(t, os.Remove(h.path("claude-calls.log")))

	res := h.run(t, &notesSpec)
	assert.Equal(t, 0, res.code)
	assert.Empty(t, res.stdout)
	assert.Empty(t, res.stderr)
	assert.Nil(t, h.claudeCalls(t), "an up-to-date server is not re-added")
}

func TestMCPSyncReplaces(t *testing.T) {
	h := newMCPSyncHarness(t, true)
	h.writeJSON(t, claudeFile, `{"mcpServers":{"notes":{"type":"stdio","command":"old","args":[]}}}`)
	h.writeJSON(t, geminiFile, `{"mcpServers":{"notes":{"command":"old"}}}`)
	h.writeJSON(t, recordFile, `{"claude":["notes"],"gemini":["notes"]}`)

	res := h.run(t, &notesSpec)
	assert.Equal(t, 0, res.code, res.stderr)
	assert.Contains(t, res.stdout, `claude: updated MCP server "notes"`)
	assert.Contains(t, res.stdout, `gemini: updated MCP server "notes"`)
	assert.Equal(t, "sometool", h.servers(t, claudeFile)["notes"].(map[string]any)["command"])
	assert.Equal(t, "sometool", h.servers(t, geminiFile)["notes"].(map[string]any)["command"])
	assert.Equal(t, []string{
		"mcp remove --scope user -- notes",
		"mcp add-json --scope user -- notes <json>",
	}, h.claudeCalls(t))
	assert.Equal(t, map[string]any{"claude": []any{"notes"}, "gemini": []any{"notes"}}, h.readJSON(t, recordFile))
}

func TestMCPSyncRemovesUndeclared(t *testing.T) {
	tests := []struct {
		name   string
		rigMCP *string
	}{
		{"RIG_MCP empty object", strPtr(`{}`)},
		{"RIG_MCP unset", nil},
		{"server now declared for other agents only", strPtr(`{"old":{"command":"x","agents":["codex"]}}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMCPSyncHarness(t, true)
			h.writeJSON(t, claudeFile, `{"mcpServers":{"old":{"command":"x"},"mine":{"command":"y"}}}`)
			h.writeJSON(t, geminiFile, `{"mcpServers":{"old":{"command":"x"},"mine":{"command":"y"}}}`)
			h.writeJSON(t, recordFile, `{"claude":["old","gone"],"gemini":["old"]}`)

			res := h.run(t, tt.rigMCP)
			assert.Equal(t, 0, res.code, res.stderr)
			assert.Contains(t, res.stdout, `claude: removed MCP server "old"`)
			assert.Contains(t, res.stdout, `gemini: removed MCP server "old"`)
			assert.NotContains(t, res.stdout, "gone", "a managed server already absent needs no removal")
			for _, file := range []string{claudeFile, geminiFile} {
				assert.Equal(t, map[string]any{"mine": map[string]any{"command": "y"}}, h.servers(t, file))
			}
			assert.Equal(t, []string{"mcp remove --scope user -- old"}, h.claudeCalls(t))
			assert.Equal(t, map[string]any{}, h.readJSON(t, recordFile))
		})
	}
}

func TestMCPSyncKeepsUsersSameNamedEntry(t *testing.T) {
	h := newMCPSyncHarness(t, true)
	h.writeJSON(t, claudeFile, `{"mcpServers":{"notes":{"command":"users-own"}}}`)
	h.writeJSON(t, geminiFile, `{"mcpServers":{"notes":{"command":"users-own"}}}`)

	res := h.run(t, &notesSpec)
	assert.Equal(t, 0, res.code, "a kept user entry is a warning, not a failure")
	assert.Contains(t, res.stderr, `claude: keeping your own MCP server "notes"`)
	assert.Contains(t, res.stderr, `gemini: keeping your own MCP server "notes"`)
	for _, file := range []string{claudeFile, geminiFile} {
		assert.Equal(t, map[string]any{"notes": map[string]any{"command": "users-own"}}, h.servers(t, file))
	}
	assert.Nil(t, h.claudeCalls(t))
	_, err := os.Stat(h.path(recordFile))
	assert.True(t, os.IsNotExist(err), "the user's entry is not adopted, so there is nothing to record")

	// Later, when .rig.yml drops the server, the user's entry is still left alone.
	res = h.run(t, strPtr(`{}`))
	assert.Equal(t, 0, res.code)
	assert.Equal(t, "users-own", h.servers(t, claudeFile)["notes"].(map[string]any)["command"])
}

func TestMCPSyncAgentsFilter(t *testing.T) {
	h := newMCPSyncHarness(t, true)
	spec := `{"c":{"command":"x","agents":["claude"]},"g":{"command":"y","agents":["gemini"]},"both":{"command":"z"}}`

	res := h.run(t, &spec)
	assert.Equal(t, 0, res.code, res.stderr)
	assert.ElementsMatch(t, []string{"c", "both"}, keys(h.servers(t, claudeFile)))
	assert.ElementsMatch(t, []string{"g", "both"}, keys(h.servers(t, geminiFile)))
	assert.Equal(t, map[string]any{"claude": []any{"both", "c"}, "gemini": []any{"both", "g"}}, h.readJSON(t, recordFile))
}

func TestMCPSyncNothingToDo(t *testing.T) {
	h := newMCPSyncHarness(t, true)
	res := h.run(t, strPtr(`{}`))
	assert.Equal(t, 0, res.code)
	assert.Empty(t, res.stdout+res.stderr)
	entries, err := os.ReadDir(h.home)
	require.NoError(t, err)
	assert.Empty(t, entries, "no agent config or record is created")
}

func TestMCPSyncFailures(t *testing.T) {
	t.Run("invalid RIG_MCP changes nothing and is not echoed", func(t *testing.T) {
		h := newMCPSyncHarness(t, true)
		h.writeJSON(t, recordFile, `{"claude":["old"]}`)
		h.writeJSON(t, claudeFile, `{"mcpServers":{"old":{"command":"x"}}}`)
		res := h.run(t, strPtr(`{"notes":{"env":{"T":"`+secretValue+`"}`))
		assert.Equal(t, 1, res.code)
		assert.Contains(t, res.stderr, "RIG_MCP is not valid JSON; no MCP servers changed")
		assert.Contains(t, keys(h.servers(t, claudeFile)), "old")
	})

	t.Run("a failing CLI is reported, redacted, and retried next time", func(t *testing.T) {
		h := newMCPSyncHarness(t, true)
		res := h.run(t, &notesSpec, "FAKE_CLAUDE_FAIL=1")
		assert.Equal(t, 1, res.code)
		assert.Contains(t, res.stderr, "claude: `claude mcp add-json` for \"notes\" failed (exit 1): boom:")
		assert.Contains(t, res.stderr, "***")
		assert.Equal(t, map[string]any{"gemini": []any{"notes"}}, h.readJSON(t, recordFile))

		res = h.run(t, &notesSpec)
		assert.Equal(t, 0, res.code, res.stderr)
		assert.Contains(t, res.stdout, `claude: added MCP server "notes"`)
	})

	t.Run("a failing CLI's output hides JSON-escaped env values", func(t *testing.T) {
		// add-json gets the entry as JSON, so a value with a quote, a backslash
		// or a control character appears escaped in what the CLI echoes back
		// (SPEC 3.2: a CLI's output has every declared env value replaced by ***).
		secret := secretValue + "\"q\\b\x01"
		escaped, err := json.Marshal(secret)
		require.NoError(t, err)
		spec := `{"notes":{"command":"sometool","env":{"TOKEN":` + string(escaped) + `},"agents":["claude"]}}`
		h := newMCPSyncHarness(t, true)
		res := h.run(t, &spec, "FAKE_CLAUDE_FAIL=1")
		assert.Equal(t, 1, res.code)
		assert.Contains(t, res.stderr, "boom:")
		assert.Contains(t, res.stderr, `"TOKEN":"***"`)
		inner := string(escaped[1 : len(escaped)-1])
		assert.NotContains(t, res.stderr, inner)
		assert.NotContains(t, res.stderr, secret)
	})

	t.Run("a failed removal stays recorded and is retried next time", func(t *testing.T) {
		// SPEC 3.2 Record: one whose removal fails stays recorded, so the next run retries.
		h := newMCPSyncHarness(t, true)
		h.writeJSON(t, claudeFile, `{"mcpServers":{"old":{"command":"x"}}}`)
		h.writeJSON(t, recordFile, `{"claude":["old"]}`)

		res := h.run(t, strPtr(`{}`), "FAKE_CLAUDE_FAIL=1")
		assert.Equal(t, 1, res.code)
		assert.Contains(t, res.stderr, "claude: `claude mcp remove` for \"old\" failed (exit 1)")
		assert.Equal(t, map[string]any{"claude": []any{"old"}}, h.readJSON(t, recordFile))
		assert.Contains(t, keys(h.servers(t, claudeFile)), "old")

		res = h.run(t, strPtr(`{}`))
		assert.Equal(t, 0, res.code, res.stderr)
		assert.Contains(t, res.stdout, `claude: removed MCP server "old"`)
		assert.Empty(t, h.servers(t, claudeFile))
		assert.Equal(t, map[string]any{}, h.readJSON(t, recordFile))
	})

	t.Run("a failed update keeps the server recorded and is retried next time", func(t *testing.T) {
		h := newMCPSyncHarness(t, true)
		h.writeJSON(t, claudeFile, `{"mcpServers":{"notes":{"type":"stdio","command":"old","args":[]}}}`)
		h.writeJSON(t, recordFile, `{"claude":["notes"]}`)

		res := h.run(t, &notesSpec, "FAKE_CLAUDE_FAIL=1")
		assert.Equal(t, 1, res.code)
		assert.Contains(t, res.stderr, "claude: `claude mcp remove` for \"notes\" failed (exit 1)")
		assert.Equal(t, map[string]any{"claude": []any{"notes"}, "gemini": []any{"notes"}}, h.readJSON(t, recordFile))
		assert.Equal(t, "old", h.servers(t, claudeFile)["notes"].(map[string]any)["command"])

		res = h.run(t, &notesSpec)
		assert.Equal(t, 0, res.code, res.stderr)
		assert.Contains(t, res.stdout, `claude: updated MCP server "notes"`)
		assert.Equal(t, "sometool", h.servers(t, claudeFile)["notes"].(map[string]any)["command"])
		assert.Equal(t, map[string]any{"claude": []any{"notes"}, "gemini": []any{"notes"}}, h.readJSON(t, recordFile))
	})

	t.Run("an unparsable agent config is left untouched", func(t *testing.T) {
		h := newMCPSyncHarness(t, true)
		h.writeJSON(t, geminiFile, "{ // a comment\n}")
		res := h.run(t, &notesSpec)
		assert.Equal(t, 1, res.code)
		assert.Contains(t, res.stderr, "gemini: ")
		assert.Contains(t, res.stderr, "its MCP servers are left unchanged")
		data, err := os.ReadFile(h.path(geminiFile))
		require.NoError(t, err)
		assert.Equal(t, "{ // a comment\n}", string(data))
		assert.Contains(t, keys(h.servers(t, claudeFile)), "notes", "the other agent is still set up")
	})

	t.Run("an unreadable record treats every entry as the user's", func(t *testing.T) {
		h := newMCPSyncHarness(t, true)
		h.writeJSON(t, recordFile, `not json`)
		h.writeJSON(t, claudeFile, `{"mcpServers":{"notes":{"command":"x"}}}`)
		res := h.run(t, &notesSpec)
		assert.Equal(t, 0, res.code)
		assert.Contains(t, res.stderr, "treating every existing server as your own")
		assert.Contains(t, res.stderr, `claude: keeping your own MCP server "notes"`)
		assert.Equal(t, "x", h.servers(t, claudeFile)["notes"].(map[string]any)["command"])
	})
}

func TestMCPSyncKeepsPersistedSymlinks(t *testing.T) {
	h := newMCPSyncHarness(t, false)
	store := t.TempDir()
	for _, rel := range []string{recordFile, geminiFile} {
		target := filepath.Join(store, filepath.Base(rel))
		require.NoError(t, os.WriteFile(target, []byte(`{}`), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Dir(h.path(rel)), 0o755))
		require.NoError(t, os.Symlink(target, h.path(rel)))
	}

	res := h.run(t, &notesSpec)
	assert.Equal(t, 0, res.code, res.stderr)
	for _, rel := range []string{recordFile, geminiFile} {
		info, err := os.Lstat(h.path(rel))
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&os.ModeSymlink, "%s is still a link", rel)
	}
	assert.Contains(t, keys(h.servers(t, geminiFile)), "notes")
	assert.Equal(t, map[string]any{"claude": []any{"notes"}, "gemini": []any{"notes"}}, h.readJSON(t, recordFile))
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
