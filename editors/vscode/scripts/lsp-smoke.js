'use strict';

// End-to-end check of `rip lsp` over stdio, using the same JSON-RPC library
// VS Code's client uses. Not part of `npm test`, because it needs a rip
// binary: run it as `node scripts/lsp-smoke.js path/to/rip`.

const cp = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');
const rpc = require('vscode-jsonrpc/node');
const { pathToFileURL } = require('node:url');

async function main() {
  const rip = process.argv[2] || 'rip';
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rip-lsp-'));
  fs.writeFileSync(path.join(dir, 'billing.bas'), 'EXPORT FUNCTION Tax(amount)\n  RETURN amount * 0.1\nEND FUNCTION\n');
  const mainPath = path.join(dir, 'main.bas');
  const text = 'IMPORT { Tax } FROM "./billing.bas"\nPRINT Tax(10)\nPRINT ghost\n';
  fs.writeFileSync(mainPath, text);
  const uri = pathToFileURL(mainPath).href;

  const proc = cp.spawn(rip, ['lsp'], { cwd: dir, stdio: ['pipe', 'pipe', 'inherit'] });
  const conn = rpc.createMessageConnection(new rpc.StreamMessageReader(proc.stdout), new rpc.StreamMessageWriter(proc.stdin));
  const diags = new Promise((resolve) => {
    conn.onNotification('textDocument/publishDiagnostics', (p) => { if (p.uri === uri) resolve(p); });
  });
  conn.listen();

  const init = await conn.sendRequest('initialize', { processId: process.pid, rootUri: pathToFileURL(dir).href, capabilities: {} });
  assert.equal(init.serverInfo.name, 'rip lsp');
  await conn.sendNotification('initialized', {});
  await conn.sendNotification('textDocument/didOpen', { textDocument: { uri, languageId: 'ripbasic', version: 1, text } });

  const d = await diags;
  assert.deepEqual(d.diagnostics.map((x) => x.message), ['?UNDEFINED ERROR IN main.bas:3 — GHOST is not defined']);

  const hover = await conn.sendRequest('textDocument/hover', { textDocument: { uri }, position: { line: 1, character: 7 } });
  assert.match(hover.contents.value, /EXPORT FUNCTION TAX\(AMOUNT\)/);
  const def = await conn.sendRequest('textDocument/definition', { textDocument: { uri }, position: { line: 1, character: 7 } });
  assert.match(decodeURIComponent(def.uri), /billing\.bas$/);
  const comp = await conn.sendRequest('textDocument/completion', { textDocument: { uri }, position: { line: 2, character: 0 } });
  assert.ok(comp.items.some((i) => i.label === 'Tax'), 'completion offers the imported Tax');

  await conn.sendRequest('shutdown');
  await conn.sendNotification('exit');
  const code = await new Promise((resolve) => proc.on('exit', resolve));
  assert.equal(code, 0);
  conn.dispose();
  fs.rmSync(dir, { recursive: true, force: true });
  console.log('rip lsp smoke test passed');
}

main().catch((e) => { console.error(e); process.exit(1); });
