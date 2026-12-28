'use strict';

const fs = require('node:fs');
const path = require('node:path');
const vscode = require('vscode');
const { findBinary, check, locate, utf16Offset } = require('./diagnostics');

function activate(context) {
  const collection = vscode.languages.createDiagnosticCollection('polymorph');
  const log = vscode.window.createOutputChannel('Polymorph');
  const results = new Map();
  const running = new Map();
  let warned = false;

  function publish() {
    const merged = new Map();
    for (const { byFile } of results.values()) {
      for (const [file, diagnostics] of byFile) {
        const all = merged.get(file) || [];
        const seen = new Set(all.map(key));
        merged.set(file, all.concat(diagnostics.filter((d) => !seen.has(key(d)))));
      }
    }
    collection.clear();
    for (const [file, diagnostics] of merged) collection.set(vscode.Uri.file(file), diagnostics);
  }

  function forget(source) {
    running.get(source)?.abort();
    running.delete(source);
    if (results.delete(source)) publish();
  }

  async function validate(document) {
    if (document.languageId !== 'poly' || document.uri.scheme !== 'file') return;
    const source = document.uri.fsPath;
    const config = vscode.workspace.getConfiguration('polymorph', document.uri);
    if (!vscode.workspace.isTrusted || !config.get('validateOnSave')) return forget(source);

    const command = config.get('path') || 'polymorph';
    if (!source.endsWith('.poly')) return unavailable(source, 'the CLI reads only a lower-case .poly extension');
    const binary = findBinary(command);
    if (!binary) return unavailable(source, `"${command}" was not found`);

    running.get(source)?.abort();
    const controller = new AbortController();
    running.set(source, controller);
    const folder = vscode.workspace.getWorkspaceFolder(document.uri);
    const cwd = folder ? folder.uri.fsPath : path.dirname(source);
    try {
      const problems = await check(binary, source, cwd, controller.signal);
      if (running.get(source) !== controller) return;
      results.set(source, { document, byFile: diagnosticsByFile(problems, source, cwd) });
      publish();
    } catch (error) {
      if (running.get(source) === controller) unavailable(source, error.message);
    }
  }

  function unavailable(source, reason) {
    forget(source);
    log.appendLine(`${source}: ${reason}`);
    if (warned) return;
    warned = true;
    vscode.window.showWarningMessage(`Polymorph errors are not shown: ${reason}. See the "polymorph.path" setting.`);
  }

  function diagnosticsByFile(problems, source, cwd) {
    const byFile = new Map();
    for (const problem of problems) {
      const file = locate(problem, source, cwd);
      const elsewhere = file === source && problem.file && problem.file !== path.basename(source);
      const lines = readLines(file);
      const row = elsewhere ? 0 : Math.max(0, Math.min(problem.line, lines.length) - 1);
      const text = lines[row] || '';
      const start = elsewhere ? 0 : utf16Offset(text, problem.column);
      const word = /^[A-Za-z0-9_]+/.exec(text.slice(start));
      const range = new vscode.Range(row, start, row, start + (word ? word[0].length : 1));
      const message = elsewhere ? `${problem.file}:${problem.line}:${problem.column}: ${problem.message}` : problem.message;
      const diagnostic = new vscode.Diagnostic(range, message, vscode.DiagnosticSeverity.Error);
      diagnostic.source = 'polymorph';
      byFile.set(file, (byFile.get(file) || []).concat(diagnostic));
    }
    return byFile;
  }

  function saved(document) {
    const file = document.uri.fsPath;
    const importers = [...results].filter(([source, { byFile }]) => source !== file && byFile.has(file));
    return Promise.all([document, ...importers.map(([, result]) => result.document)].map(validate));
  }

  const validateAll = () => vscode.workspace.textDocuments.forEach(validate);

  context.subscriptions.push(
    collection,
    log,
    vscode.workspace.onDidOpenTextDocument(validate),
    vscode.workspace.onDidSaveTextDocument(saved),
    vscode.workspace.onDidCloseTextDocument((document) => forget(document.uri.fsPath)),
    vscode.workspace.onDidGrantWorkspaceTrust(validateAll),
    vscode.workspace.onDidChangeConfiguration((event) => {
      if (!event.affectsConfiguration('polymorph')) return;
      warned = false;
      validateAll();
    }),
    { dispose: () => running.forEach((controller) => controller.abort()) },
  );
  validateAll();
}

function key(diagnostic) {
  const { line, character } = diagnostic.range.start;
  return `${line}:${character}:${diagnostic.message}`;
}

function readLines(file) {
  try {
    return fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '').split(/\r?\n/);
  } catch {
    return [];
  }
}

module.exports = { activate };
