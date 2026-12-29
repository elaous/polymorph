'use strict';

const { execFile } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const positioned = /^(.+?\.poly):(\d+):(\d+): (.*)$/i;
const unpositioned = /^(.+?\.poly): (.*)$/i;
const structsOnly = 'the files declare no function';

function parseLine(line, name) {
  const found = positioned.exec(line);
  if (found) return { file: found[1], line: Number(found[2]), column: Number(found[3]), message: found[4] };
  if (name && line.startsWith(`${name}: `)) return { file: name, line: 1, column: 1, message: line.slice(name.length + 2) };
  const other = unpositioned.exec(line);
  return other ? { file: other[1], line: 1, column: 1, message: other[2] } : undefined;
}

function parseOutput(stderr, name) {
  const problems = [];
  const text = stderr.replace(/^polymorph: /, '').trimEnd();
  for (const line of text ? text.split(/\r?\n/) : []) {
    const problem = parseLine(line, name);
    if (problem) {
      if (problem.message !== structsOnly) problems.push(problem);
    } else if (problems.length) {
      problems[problems.length - 1].message += `\n${line}`;
    } else {
      problems.push({ file: undefined, line: 1, column: 1, message: line });
    }
  }
  return problems;
}

// Skips relative PATH entries, which could point into the workspace.
function findBinary(command, env = process.env, platform = process.platform) {
  if (path.isAbsolute(command)) return command;
  if (/[\\/]/.test(command)) return undefined;
  const suffixes = platform === 'win32' && !path.extname(command) ? ['.exe'] : [''];
  for (const dir of (env.PATH || env.Path || '').split(path.delimiter)) {
    if (!path.isAbsolute(dir)) continue;
    for (const suffix of suffixes) {
      const candidate = path.join(dir, command + suffix);
      try {
        fs.accessSync(candidate, fs.constants.X_OK);
        if (fs.statSync(candidate).isFile()) return candidate;
      } catch {
        // not here
      }
    }
  }
  return undefined;
}

// The CLI only checks by compiling, so output goes to a temporary directory.
async function check(binary, file, cwd, signal) {
  const out = await fs.promises.mkdtemp(path.join(os.tmpdir(), 'polymorph-vscode-'));
  try {
    const stderr = await new Promise((resolve, reject) => {
      execFile(
        binary,
        ['compile', '--lang', 'go', '--out', out, file],
        { cwd, signal, timeout: 30000, maxBuffer: 4 << 20, windowsHide: true },
        (error, _stdout, errors) => {
          if (!error) resolve('');
          else if (typeof error.code === 'number' && errors) resolve(errors);
          else reject(error);
        },
      );
    });
    return parseOutput(stderr, path.basename(file));
  } finally {
    await fs.promises.rm(out, { recursive: true, force: true });
  }
}

// An import is looked up beside the file, then in cwd.
function locate(problem, file, cwd) {
  if (problem.file === undefined || problem.file === path.basename(file)) return file;
  const beside = path.resolve(path.dirname(file), problem.file);
  if (fs.existsSync(beside)) return beside;
  const fallback = path.resolve(cwd, problem.file);
  return fs.existsSync(fallback) ? fallback : file;
}

// CLI columns count code points; editors count UTF-16 units.
function utf16Offset(text, column) {
  return Array.from(text).slice(0, column - 1).join('').length;
}

module.exports = { parseOutput, findBinary, check, locate, utf16Offset };
