'use strict';

// When rip can't be found, or the server is turned off, startClient returns
// null so the extension falls back to its built-in providers.

const test = require('node:test');
const assert = require('node:assert/strict');
const Module = require('node:module');

let settings = {};
const vscodeStub = {
  workspace: {
    getConfiguration: () => ({ get: (key, def) => (key in settings ? settings[key] : def) }),
    workspaceFolders: undefined,
  },
};
const resolve = Module._resolveFilename;
Module._resolveFilename = function (req, ...rest) {
  return req === 'vscode' ? 'vscode' : resolve.call(this, req, ...rest);
};
require.cache.vscode = { id: 'vscode', filename: 'vscode', loaded: true, exports: vscodeStub };

const { startClient, ripRuns } = require('../src/client');

function output() {
  const lines = [];
  return { lines, appendLine: (l) => lines.push(l) };
}

test('a missing rip falls back', async () => {
  settings = { path: 'rip-that-does-not-exist-7f3a' };
  const out = output();
  assert.equal(await startClient(out), null);
  assert.match(out.lines.join('\n'), /Could not run "rip-that-does-not-exist-7f3a version"/);
});

test('turning the server off falls back', async () => {
  settings = { enabled: false };
  const out = output();
  assert.equal(await startClient(out), null);
  assert.match(out.lines.join('\n'), /turned off/);
});

test('ripRuns is false for a command that does not exist', () => {
  assert.equal(ripRuns('rip-that-does-not-exist-7f3a'), false);
});
