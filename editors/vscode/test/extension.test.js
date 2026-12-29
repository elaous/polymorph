'use strict';

const assert = require('node:assert');
const fs = require('node:fs');
const Module = require('node:module');
const os = require('node:os');
const path = require('node:path');
const { test } = require('node:test');

function stub(trusted, settings) {
  const shown = new Map();
  const warnings = [];
  const handlers = {};
  const on = (name) => (handler) => ((handlers[name] = handler), { dispose() {} });
  const vscode = {
    DiagnosticSeverity: { Error: 0 },
    Uri: { file: (fsPath) => fsPath },
    Range: class {
      constructor(line, character, endLine, end) {
        Object.assign(this, { start: { line, character }, end: { line: endLine, character: end } });
      }
    },
    Diagnostic: class {
      constructor(range, message) {
        Object.assign(this, { range, message });
      }
    },
    languages: {
      createDiagnosticCollection: () => ({ clear: () => shown.clear(), set: (k, v) => shown.set(k, v) }),
    },
    window: {
      createOutputChannel: () => ({ appendLine() {} }),
      showWarningMessage: (message) => warnings.push(message),
    },
    workspace: {
      isTrusted: trusted,
      textDocuments: [],
      getConfiguration: () => ({ get: (name) => settings[name] }),
      getWorkspaceFolder: () => undefined,
      onDidOpenTextDocument: on('open'),
      onDidSaveTextDocument: on('save'),
      onDidCloseTextDocument: on('close'),
      onDidGrantWorkspaceTrust: on('trust'),
      onDidChangeConfiguration: on('configuration'),
    },
  };
  return { vscode, shown, warnings, handlers };
}

function activate(vscode) {
  const original = Module._load;
  Module._load = (request, ...rest) => (request === 'vscode' ? vscode : original(request, ...rest));
  try {
    delete require.cache[require.resolve('../src/extension')];
    require('../src/extension').activate({ subscriptions: [] });
  } finally {
    Module._load = original;
  }
}

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'polymorph-ext-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const marker = path.join(dir, 'ran');
  const cli = path.join(dir, 'cli');
  fs.writeFileSync(cli, `#!/bin/sh\ntouch '${marker}'\necho 'polymorph: a.poly:2:3: boom' >&2\nexit 1\n`, { mode: 0o755 });
  const file = path.join(dir, 'a.poly');
  fs.writeFileSync(file, 'package a.v1\n  word\n');
  const document = { languageId: 'poly', uri: { scheme: 'file', fsPath: file } };
  return { cli, marker, file, document };
}

const skip = process.platform === 'win32';

test('runs nothing in an untrusted workspace', { skip }, async (t) => {
  const { cli, marker, document } = fixture(t);
  const { vscode, shown, handlers } = stub(false, { path: cli, validateOnSave: true });
  activate(vscode);
  await handlers.save(document);
  assert.strictEqual(fs.existsSync(marker), false);
  assert.strictEqual(shown.size, 0);
});

test('shows errors on save and clears them on close', { skip }, async (t) => {
  const { cli, file, document } = fixture(t);
  const { vscode, shown, handlers } = stub(true, { path: cli, validateOnSave: true });
  activate(vscode);
  await handlers.save(document);
  const [diagnostic] = shown.get(file);
  assert.deepStrictEqual(diagnostic.range.start, { line: 1, character: 2 });
  assert.strictEqual(diagnostic.range.end.character, 6);
  assert.strictEqual(diagnostic.message, 'boom');
  handlers.close(document);
  assert.strictEqual(shown.size, 0);
});

test('checks an importer again when the imported file is saved', { skip }, async (t) => {
  const { cli, file, document } = fixture(t);
  const lib = path.join(path.dirname(file), 'lib.poly');
  fs.writeFileSync(lib, 'package a.v1\n');
  const broken = `#!/bin/sh\ncase "$6" in *lib.poly) exit 0;; esac\necho 'polymorph: lib.poly:1:1: boom' >&2\nexit 1\n`;
  fs.writeFileSync(cli, broken);
  const imported = { languageId: 'poly', uri: { scheme: 'file', fsPath: lib } };
  const { vscode, shown, handlers } = stub(true, { path: cli, validateOnSave: true });
  activate(vscode);
  await handlers.save(document);
  assert.strictEqual(shown.get(lib).length, 1);
  fs.writeFileSync(cli, '#!/bin/sh\nexit 0\n');
  await handlers.save(imported);
  assert.strictEqual(shown.size, 0);
});

test('does not give the CLI a file without the .poly extension', { skip }, async (t) => {
  const { cli, marker, document } = fixture(t);
  document.uri.fsPath = document.uri.fsPath.replace(/poly$/, 'txt');
  const { vscode, warnings, handlers } = stub(true, { path: cli, validateOnSave: true });
  activate(vscode);
  await handlers.save(document);
  assert.strictEqual(fs.existsSync(marker), false);
  assert.strictEqual(warnings.length, 1);
});

test('gives the CLI an upper-case extension', { skip }, async (t) => {
  const { cli, marker, document } = fixture(t);
  document.uri.fsPath = document.uri.fsPath.replace(/poly$/, 'POLY');
  const { vscode, handlers } = stub(true, { path: cli, validateOnSave: true });
  activate(vscode);
  await handlers.save(document);
  assert.strictEqual(fs.existsSync(marker), true);
});

test('workspace settings cannot choose the binary', () => {
  const manifest = require('../package.json');
  assert.strictEqual(manifest.contributes.configuration.properties['polymorph.path'].scope, 'machine');
});

test('warns once when the binary is missing', async (t) => {
  const { document } = fixture(t);
  const { vscode, warnings, handlers } = stub(true, { path: 'no-such-polymorph', validateOnSave: true });
  activate(vscode);
  await handlers.save(document);
  await handlers.save(document);
  assert.strictEqual(warnings.length, 1);
});
