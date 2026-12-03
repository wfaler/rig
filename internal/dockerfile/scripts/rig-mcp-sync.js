#!/usr/bin/env node
// rig-mcp-sync: set up the MCP servers declared under `mcp:` in .rig.yml in
// each AI agent of this container. Run by the entrypoint at each container
// start and by the `mcp` step of rig-update.
//
// RIG_MCP holds the resolved servers as JSON: name -> {command, args, env,
// agents}. For each agent (claude, gemini) the script:
//   - adds each server declared for it, or replaces it when it differs;
//   - removes the servers it set up earlier that are no longer declared;
//   - leaves a same-named server the user set up alone, with a warning.
// What it set up is recorded in ~/.rig/mcp-managed.json (agent -> names),
// never by a marker in the agent's own config.
//
// Claude Code is changed through its CLI (`claude mcp add-json/remove
// --scope user`), or ~/.claude.json directly when the CLI is missing. Gemini
// CLI's ~/.gemini/settings.json is edited directly: `gemini mcp add -e`
// truncates env values that contain "=".
//
// Env values are never printed. Exit status: 0 when every change applied
// (a kept user entry is only a warning), 1 otherwise.
'use strict';

const fs = require('fs');
const path = require('path');
const { spawnSync } = require('child_process');

const AGENTS = ['claude', 'gemini'];
const NAME_PATTERN = /^[a-zA-Z0-9_-]+$/;
const CLI_TIMEOUT_MS = 60000;

const home = process.env.HOME || require('os').homedir();
const recordPath = path.join(home, '.rig', 'mcp-managed.json');

let failed = false;

function warn(msg) {
  process.stderr.write('rig-mcp-sync: ' + msg + '\n');
}

function fail(msg) {
  failed = true;
  warn(msg);
}

function info(msg) {
  process.stdout.write('rig-mcp-sync: ' + msg + '\n');
}

function isObject(v) {
  return v !== null && typeof v === 'object' && !Array.isArray(v);
}

function hasOwn(obj, key) {
  return Object.prototype.hasOwnProperty.call(obj, key);
}

// readJSON returns the parsed file, `missing` when it does not exist, or
// throws when it cannot be read or parsed.
function readJSON(file, missing) {
  let text;
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch (err) {
    if (err.code === 'ENOENT') return missing;
    throw err;
  }
  if (text.trim() === '') return missing;
  return JSON.parse(text);
}

// writeJSON replaces file atomically. A symlinked file (a persisted path) is
// written through its link, so the link survives.
function writeJSON(file, value) {
  let target = file;
  try {
    target = fs.realpathSync(file);
  } catch (err) {
    if (err.code !== 'ENOENT') throw err;
  }
  fs.mkdirSync(path.dirname(target), { recursive: true });
  let mode = 0o600;
  try {
    mode = fs.statSync(target).mode & 0o777;
  } catch (err) {
    if (err.code !== 'ENOENT') throw err;
  }
  const tmp = target + '.rig-mcp-sync.' + process.pid;
  fs.writeFileSync(tmp, JSON.stringify(value, null, 2) + '\n', { mode });
  fs.renameSync(tmp, target);
}

function isStringArray(v) {
  return Array.isArray(v) && v.every((s) => typeof s === 'string');
}

function isStringMap(v) {
  return isObject(v) && Object.values(v).every((s) => typeof s === 'string');
}

// parseServers reads RIG_MCP into a Map of name -> {command, args, env,
// agents}, warning about and leaving out any entry it cannot use.
function parseServers(raw) {
  const servers = new Map();
  if (raw === undefined || raw.trim() === '') return servers;
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch (err) {
    throw new Error('RIG_MCP is not valid JSON');
  }
  if (!isObject(parsed)) throw new Error('RIG_MCP is not a JSON object');
  for (const name of Object.keys(parsed).sort()) {
    const s = parsed[name];
    if (!NAME_PATTERN.test(name)) {
      fail('skipping server ' + JSON.stringify(name) + ': invalid name');
      continue;
    }
    if (!isObject(s) || typeof s.command !== 'string' || s.command.trim() === '') {
      fail('skipping server "' + name + '": command is missing');
      continue;
    }
    const args = s.args === undefined || s.args === null ? [] : s.args;
    const env = s.env === undefined || s.env === null ? {} : s.env;
    const agents = s.agents === undefined || s.agents === null ? AGENTS : s.agents;
    if (!isStringArray(args) || !isStringMap(env) || !isStringArray(agents)) {
      fail('skipping server "' + name + '": args, env or agents has the wrong type');
      continue;
    }
    for (const agent of agents) {
      if (!AGENTS.includes(agent)) {
        warn('server "' + name + '": ignoring unsupported agent ' + JSON.stringify(agent));
      }
    }
    servers.set(name, { command: s.command, args, env, agents });
  }
  return servers;
}

// readRecord returns the managed names per agent. An unreadable record is
// treated as empty, so every existing entry counts as the user's and is kept.
function readRecord() {
  const record = new Map(AGENTS.map((a) => [a, new Set()]));
  let parsed;
  try {
    parsed = readJSON(recordPath, {});
  } catch (err) {
    warn('cannot read ' + recordPath + ' (' + err.message + '); treating every existing server as your own');
    return record;
  }
  if (!isObject(parsed)) {
    warn(recordPath + ' is not a JSON object; treating every existing server as your own');
    return record;
  }
  for (const agent of AGENTS) {
    if (isStringArray(parsed[agent])) {
      parsed[agent].forEach((n) => record.get(agent).add(n));
    }
  }
  return record;
}

function writeRecord(record, existed) {
  const out = {};
  for (const agent of AGENTS) {
    const names = [...record.get(agent)].sort();
    if (names.length > 0) out[agent] = names;
  }
  if (!existed && Object.keys(out).length === 0) return;
  try {
    writeJSON(recordPath, out);
  } catch (err) {
    fail('cannot write ' + recordPath + ': ' + err.message);
  }
}

function sameStrings(a, b) {
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

function sameEnv(a, b) {
  const ka = Object.keys(a).sort();
  return sameStrings(ka, Object.keys(b).sort()) && ka.every((k) => a[k] === b[k]);
}

// matches reports whether an agent's entry already runs the declared server.
function matches(entry, server) {
  if (!isObject(entry)) return false;
  if (entry.type !== undefined && entry.type !== 'stdio') return false;
  const args = entry.args === undefined ? [] : entry.args;
  const env = entry.env === undefined ? {} : entry.env;
  return entry.command === server.command && isStringArray(args) && isStringMap(env)
    && sameStrings(args, server.args) && sameEnv(env, server.env);
}

function findOnPath(cmd) {
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    if (dir === '') continue;
    const candidate = path.join(dir, cmd);
    try {
      fs.accessSync(candidate, fs.constants.X_OK);
      if (fs.statSync(candidate).isFile()) return candidate;
    } catch (err) {
      // not here; keep looking
    }
  }
  const local = path.join(home, '.local', 'bin', cmd);
  try {
    fs.accessSync(local, fs.constants.X_OK);
    return local;
  } catch (err) {
    return null;
  }
}

// redact hides every env value of the declared servers in text, both as it
// is and in the JSON-escaped form it takes inside the JSON given to a CLI.
function redact(text, servers) {
  let out = text;
  for (const s of servers.values()) {
    for (const v of Object.values(s.env)) {
      if (v === '') continue;
      const escaped = JSON.stringify(v).slice(1, -1);
      if (escaped !== v) out = out.split(escaped).join('***');
      out = out.split(v).join('***');
    }
  }
  return out;
}

// fileAgent edits an agent's JSON config, whose mcpServers maps names to
// entries, directly.
function fileAgent(name, file, toEntry) {
  let config = null;
  let dirty = false;
  return {
    name,
    load() {
      const parsed = readJSON(file, {});
      if (!isObject(parsed)) throw new Error(file + ' is not a JSON object');
      config = parsed;
      if (config.mcpServers !== undefined && !isObject(config.mcpServers)) {
        throw new Error(file + ': mcpServers is not a JSON object');
      }
      return config.mcpServers || {};
    },
    set(serverName, server) {
      config.mcpServers = config.mcpServers || {};
      Object.defineProperty(config.mcpServers, serverName, {
        value: toEntry(server), enumerable: true, writable: true, configurable: true,
      });
      dirty = true;
      return true;
    },
    remove(serverName) {
      delete config.mcpServers[serverName];
      dirty = true;
      return true;
    },
    finish() {
      if (dirty) writeJSON(file, config);
    },
  };
}

function claudeEntry(server) {
  const entry = { type: 'stdio', command: server.command, args: server.args };
  if (Object.keys(server.env).length > 0) entry.env = server.env;
  return entry;
}

function geminiEntry(server) {
  const entry = { command: server.command, args: server.args };
  if (Object.keys(server.env).length > 0) entry.env = server.env;
  return entry;
}

// claudeAgent changes Claude Code's user-scope servers through its CLI and
// reads them from its config file to see what is there. The JSON goes on the
// command line: Claude Code refuses it on stdin inside a Claude session.
function claudeAgent(bin, file, servers) {
  const run = (serverName, args) => {
    const res = spawnSync(bin, ['mcp', ...args], {
      encoding: 'utf8', timeout: CLI_TIMEOUT_MS, stdio: ['ignore', 'pipe', 'pipe'],
    });
    if (res.status === 0) return true;
    const why = res.error ? res.error.message : 'exit ' + res.status;
    const out = redact(((res.stdout || '') + (res.stderr || '')).trim(), servers);
    fail('claude: `claude mcp ' + args[0] + '` for "' + serverName + '" failed (' + why + ')' + (out ? ': ' + out : ''));
    return false;
  };
  const reader = fileAgent('claude', file, claudeEntry);
  return {
    name: 'claude',
    load: () => reader.load(),
    set(serverName, server, exists) {
      if (exists && !run(serverName, ['remove', '--scope', 'user', '--', serverName])) return false;
      return run(serverName, ['add-json', '--scope', 'user', '--', serverName, JSON.stringify(claudeEntry(server))]);
    },
    remove: (serverName) => run(serverName, ['remove', '--scope', 'user', '--', serverName]),
    finish() {},
  };
}

function makeAgent(name, servers) {
  if (name === 'gemini') {
    return fileAgent('gemini', path.join(home, '.gemini', 'settings.json'), geminiEntry);
  }
  const dir = process.env.CLAUDE_CONFIG_DIR || home;
  const file = path.join(dir, '.claude.json');
  const bin = findOnPath('claude');
  if (bin === null) return fileAgent('claude', file, claudeEntry);
  return claudeAgent(bin, file, servers);
}

// syncAgent brings one agent in line with the declared servers and returns
// the names rig now manages in it.
function syncAgent(agent, servers, managed) {
  let existing;
  try {
    existing = agent.load();
  } catch (err) {
    fail(agent.name + ': ' + err.message + '; its MCP servers are left unchanged');
    return managed;
  }
  const next = new Set();
  const declared = [...servers.keys()].filter((n) => servers.get(n).agents.includes(agent.name));
  for (const name of declared) {
    const present = hasOwn(existing, name);
    if (present && !managed.has(name)) {
      warn(agent.name + ': keeping your own MCP server "' + name + '"; the one in .rig.yml is not set up');
      continue;
    }
    if (present && matches(existing[name], servers.get(name))) {
      next.add(name);
      continue;
    }
    if (agent.set(name, servers.get(name), present)) {
      info(agent.name + ': ' + (present ? 'updated' : 'added') + ' MCP server "' + name + '"');
      next.add(name);
    } else if (managed.has(name)) {
      next.add(name);
    }
  }
  for (const name of [...managed].sort()) {
    if (declared.includes(name) || !hasOwn(existing, name)) continue;
    if (agent.remove(name)) {
      info(agent.name + ': removed MCP server "' + name + '"');
    } else {
      next.add(name);
    }
  }
  try {
    agent.finish();
  } catch (err) {
    fail(agent.name + ': ' + err.message);
    return managed;
  }
  return next;
}

function main() {
  let servers;
  try {
    servers = parseServers(process.env.RIG_MCP);
  } catch (err) {
    warn(err.message + '; no MCP servers changed');
    return 1;
  }
  const recordExisted = fs.existsSync(recordPath);
  const record = readRecord();
  for (const name of AGENTS) {
    const declared = [...servers.values()].some((s) => s.agents.includes(name));
    if (!declared && record.get(name).size === 0) continue;
    record.set(name, syncAgent(makeAgent(name, servers), servers, record.get(name)));
  }
  writeRecord(record, recordExisted);
  return failed ? 1 : 0;
}

process.exitCode = main();
