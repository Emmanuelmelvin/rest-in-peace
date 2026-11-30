'use strict';

// Starts the RIP BASIC language server (`rip lsp`) when the rip CLI is
// installed. The server uses the compiler itself, so it shows errors as you
// type, goes to definitions across files and completes Go package members.

const cp = require('node:child_process');
const vscode = require('vscode');

const SELECTOR = [
  { scheme: 'file', language: 'ripbasic' },
  { scheme: 'file', language: 'ripbasic-test' },
];

function settings() {
  const cfg = vscode.workspace.getConfiguration('ripBasic.languageServer');
  return {
    enabled: cfg.get('enabled', true),
    path: cfg.get('path', 'rip') || 'rip',
  };
}

// ripRuns reports whether `<path> version` runs, so a missing CLI falls back
// quietly instead of showing a start-up error.
function ripRuns(path) {
  try {
    const r = cp.spawnSync(path, ['version'], { timeout: 10000, windowsHide: true });
    return !r.error && r.status === 0;
  } catch {
    return false;
  }
}

/**
 * Starts the client, or returns null when the server is turned off or the
 * rip CLI can't be found.
 * @param {import('vscode').OutputChannel} output
 */
async function startClient(output) {
  const { enabled, path } = settings();
  if (!enabled) {
    output.appendLine('Language server turned off (ripBasic.languageServer.enabled).');
    return null;
  }
  if (!ripRuns(path)) {
    output.appendLine(`Could not run "${path} version"; install rip or set ripBasic.languageServer.path.`);
    return null;
  }
  // Loaded only here, so the fallback and the tests don't need it installed.
  const { LanguageClient } = require('vscode-languageclient/node');
  const folder = vscode.workspace.workspaceFolders && vscode.workspace.workspaceFolders[0];
  const client = new LanguageClient(
    'ripBasic',
    'RIP BASIC',
    // Go packages are loaded relative to the working directory, so run the
    // server in the workspace, next to its go.mod.
    { command: path, args: ['lsp'], options: { cwd: folder ? folder.uri.fsPath : undefined } },
    { documentSelector: SELECTOR, outputChannel: output },
  );
  await client.start();
  output.appendLine(`Started ${path} lsp.`);
  return client;
}

module.exports = { startClient, ripRuns };
