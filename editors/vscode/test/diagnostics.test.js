'use strict';

const assert = require('node:assert');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { test, before, after } = require('node:test');
const { parseOutput, findBinary, check, locate, utf16Offset } = require('../src/diagnostics');

const root = path.join(__dirname, '..', '..', '..');
let dir;
let binary;

before(() => {
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'polymorph-test-'));
  binary = path.join(dir, process.platform === 'win32' ? 'polymorph.exe' : 'polymorph');
  execFileSync('go', ['build', '-o', binary, './cmd/polymorph'], { cwd: root });
});
after(() => fs.rmSync(dir, { recursive: true, force: true }));

function write(name, source) {
  const file = path.join(dir, 'work', name);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, source);
  return file;
}

async function run(name, source) {
  const file = write(name, source);
  const listing = () => fs.readdirSync(path.dirname(file), { recursive: true }).sort();
  const earlier = listing();
  const problems = await check(binary, file, path.dirname(file));
  assert.deepStrictEqual(listing(), earlier, 'the workspace changed');
  return problems;
}

test('reports every error with its position and writes nothing', async () => {
  const problems = await run('a.poly', 'package a.v1\nfunction f(x: int64) -> int64 {\n  x + y\n}\nfunction g(x: int) -> int64 { x }\n');
  assert.deepStrictEqual(problems.map((p) => [p.file, p.line, p.column]), [['a.poly', 5, 15]]);
  const names = await run('b.poly', 'package a.v1\nfunction f(x: int64) -> int64 {\n  "😀" + y\n}\n');
  assert.deepStrictEqual(names.map((p) => [p.line, p.column]), [[3, 9]]);
});

test('a valid file and a file of structs have no errors', async () => {
  assert.deepStrictEqual(await run('ok.poly', 'package a.v1\nfunction f(x: int64) -> int64 { x }\n'), []);
  assert.deepStrictEqual(await run('s.poly', 'package a.v1\nstruct S { a: int64 }\n'), []);
});

test('a path with shell characters is passed as one argument', async () => {
  const problems = await run('$(touch pwned); & x.poly', 'package a.v1\nfunction f() -> int64 { y }\n');
  assert.strictEqual(problems[0].file, '$(touch pwned); & x.poly');
});

test('a file name containing ".poly: " is not split', async () => {
  const name = 'x.poly: y.poly';
  const positioned = await run(name, 'package a.v1\nfunction f() -> int64 { y }\n');
  assert.deepStrictEqual(positioned.map((p) => [p.file, p.line]), [[name, 2]]);
  assert.deepStrictEqual(await run(name, 'package a.v1\nstruct S { a: int64 }\n'), []);
});

test('an upper-case extension is checked as .poly', async () => {
  const problems = await run('U.POLY', 'package a.v1\nfunction f() -> int64 { y }\n');
  assert.deepStrictEqual(problems.map((p) => [p.file, p.line]), [['U.POLY', 2]]);
});

test('a missing binary rejects', async () => {
  await assert.rejects(check(path.join(dir, 'none'), write('c.poly', ''), dir), { code: 'ENOENT' });
});

test('parses errors without a position or a file', () => {
  assert.deepStrictEqual(parseOutput('polymorph: a.poly: files differ\n'), [
    { file: 'a.poly', line: 1, column: 1, message: 'files differ' },
  ]);
  assert.deepStrictEqual(parseOutput('polymorph: no luck\n'), [{ file: undefined, line: 1, column: 1, message: 'no luck' }]);
  assert.deepStrictEqual(parseOutput(''), []);
});

test('finds the binary on absolute PATH entries only', () => {
  const env = { PATH: ['.', 'bin', dir].join(path.delimiter) };
  assert.strictEqual(findBinary('polymorph', env), binary);
  assert.strictEqual(findBinary('polymorph', { PATH: '.' }), undefined);
  assert.strictEqual(findBinary('./polymorph', env), undefined);
  assert.strictEqual(findBinary(binary, env), binary);
});

test('places errors of imports and counts UTF-16 units', () => {
  const file = write('d.poly', '');
  const other = write('lib/e.poly', '');
  assert.strictEqual(locate({ file: 'lib/e.poly' }, file, dir), other);
  assert.strictEqual(locate({ file: 'gone.poly' }, file, dir), file);
  assert.strictEqual(utf16Offset('"😀" + y', 7), 7);
});
