package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// MCPServer is one MCP server declared under `mcp:` in .rig.yml, keyed by its
// name. It is set up in the user-level config of each agent it names.
type MCPServer struct {
	Command string            `yaml:"command" json:"command"`         // executable to run (required)
	Args    []string          `yaml:"args" json:"args,omitempty"`     // arguments to the command
	Env     map[string]string `yaml:"env" json:"env,omitempty"`       // env for the server; ${VAR} resolved from the host at rig up
	Agents  []string          `yaml:"agents" json:"agents,omitempty"` // agents to set it up in (default: every installed agent)
}

// mcpServerKeys are the only keys an MCP server entry may have. Any other
// key is refused, since a misspelt env or agents would otherwise be dropped
// silently.
var mcpServerKeys = map[string]bool{"command": true, "args": true, "env": true, "agents": true}

// UnmarshalYAML decodes an MCP server entry, refusing any key other than
// command, args, env and agents.
func (s *MCPServer) UnmarshalYAML(node *yaml.Node) error {
	if err := checkEntryKeys(node, mcpServerKeys, "mcp server", "command, args, env, agents"); err != nil {
		return err
	}
	type plain MCPServer
	return node.Decode((*plain)(s))
}

// MCPAgents lists the agents `mcp:` can set up: the ones the image installs,
// in the order they are defaulted to.
var MCPAgents = []string{"claude", "gemini"}

// mcpServerNamePattern is what an MCP server name must match.
var mcpServerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// GetAgents returns the agents the server is set up in, defaulting to every
// installed agent when none are listed.
func (s MCPServer) GetAgents() []string {
	if len(s.Agents) == 0 {
		return append([]string(nil), MCPAgents...)
	}
	return append([]string(nil), s.Agents...)
}

// mcpServerName names a server in error messages.
func mcpServerName(name string) string {
	return fmt.Sprintf("mcp server %q", name)
}

// validateMCP checks every server's name, command and agents, in name order
// so the first error reported is stable. It never looks at env values.
func validateMCP(servers map[string]MCPServer) error {
	for _, name := range sortedMCPNames(servers) {
		if err := validateMCPServer(name, servers[name]); err != nil {
			return fmt.Errorf("%s: %w", mcpServerName(name), err)
		}
	}
	return nil
}

// validateMCPServer checks one server.
func validateMCPServer(name string, s MCPServer) error {
	if !mcpServerNamePattern.MatchString(name) {
		return errors.New("name must contain only letters, digits, _ and -")
	}
	if strings.TrimSpace(s.Command) == "" {
		return errors.New("command is required")
	}
	if s.Agents != nil && len(s.Agents) == 0 {
		return errors.New("agents cannot be empty (leave it out to use every installed agent)")
	}
	seen := make(map[string]bool, len(s.Agents))
	for _, agent := range s.Agents {
		if !contains(MCPAgents, agent) {
			return fmt.Errorf("unsupported agent %q (supported: %s)", agent, strings.Join(MCPAgents, ", "))
		}
		if seen[agent] {
			return fmt.Errorf("agent %q is listed twice", agent)
		}
		seen[agent] = true
	}
	return nil
}

// sortedMCPNames returns the server names in order.
func sortedMCPNames(servers map[string]MCPServer) []string {
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ResolveMCP returns the declared MCP servers ready for the container, with
// ${VAR} references in env values replaced from the host environment and
// agents defaulted. A server whose env names a variable that is not set is
// left out of the result, and an error naming the server and the variable is
// returned for it in skipped (sorted by server name); the other servers are
// kept, so rig up can warn and continue. err is set, and nothing returned,
// only when the servers fail validation. Errors never contain env values.
// The config itself is not changed.
func (c *Config) ResolveMCP() (resolved map[string]MCPServer, skipped []error, err error) {
	return resolveMCP(c.MCP, os.LookupEnv)
}

// resolveMCP is ResolveMCP with the host environment passed in.
func resolveMCP(
	servers map[string]MCPServer,
	lookupEnv func(string) (string, bool),
) (resolved map[string]MCPServer, skipped []error, err error) {
	if err := validateMCP(servers); err != nil {
		return nil, nil, err
	}
	resolved = make(map[string]MCPServer, len(servers))
	for _, name := range sortedMCPNames(servers) {
		s := servers[name]
		env, err := resolveMCPEnv(s.Env, lookupEnv)
		if err != nil {
			skipped = append(skipped, fmt.Errorf("%s: %w; the server is skipped", mcpServerName(name), err))
			continue
		}
		resolved[name] = MCPServer{
			Command: s.Command,
			Args:    append([]string(nil), s.Args...),
			Env:     env,
			Agents:  s.GetAgents(),
		}
	}
	return resolved, skipped, nil
}

// resolveMCPEnv resolves every env value of one server. Errors name the env
// key and variables, never a value.
func resolveMCPEnv(env map[string]string, lookupEnv func(string) (string, bool)) (map[string]string, error) {
	if len(env) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(env))
	var missing []string
	for _, k := range keys {
		value, unset, err := expandBracedVars(env[k], lookupEnv)
		if err != nil {
			return nil, fmt.Errorf("env %s: %w", k, err)
		}
		missing = append(missing, unset...)
		out[k] = value
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("environment variable %s is not set", strings.Join(uniqueSorted(missing), ", "))
	}
	return out, nil
}

// envVarNamePattern is what the name inside ${...} must match.
var envVarNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// expandBracedVars replaces each ${NAME} in s with the variable's value. Any
// other text, a bare $NAME included, is kept as written. It returns the
// references (as ${NAME}) to variables that are not set; a variable set to
// the empty string expands to "". A ${ with no closing } or with a name that
// is not a variable name is an error (which does not quote s).
func expandBracedVars(s string, lookupEnv func(string) (string, bool)) (string, []string, error) {
	var b strings.Builder
	var unset []string
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			b.WriteString(s)
			return b.String(), unset, nil
		}
		b.WriteString(s[:i])
		end := strings.IndexByte(s[i+2:], '}')
		if end < 0 {
			return "", nil, errors.New("malformed variable reference (a ${ with no closing })")
		}
		name := s[i+2 : i+2+end]
		if !envVarNamePattern.MatchString(name) {
			return "", nil, errors.New("malformed variable reference (${...} must hold a variable name)")
		}
		if v, ok := lookupEnv(name); ok {
			b.WriteString(v)
		} else {
			unset = append(unset, "${"+name+"}")
		}
		s = s[i+2+end+1:]
	}
}

// uniqueSorted returns the distinct strings of in, sorted.
func uniqueSorted(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
