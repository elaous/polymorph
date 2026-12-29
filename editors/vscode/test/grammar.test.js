'use strict';

const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const { test, before } = require('node:test');
const { load, tokenize } = require('./grammar');

const root = path.join(__dirname, '..', '..', '..');
let grammar;
before(async () => {
  grammar = await load();
});

function sample(name) {
  return tokenize(grammar, fs.readFileSync(path.join(__dirname, 'samples', name), 'utf8')).tokens;
}

function expect(tokens, lineText, rows) {
  for (const [text, scope] of rows) {
    const found = tokens.filter((t) => lineText.includes(t.line) && t.text.trim() === text);
    assert.ok(found.length, `no token ${JSON.stringify(text)} on line ${lineText}`);
    assert.ok(
      found.some((t) => t.scopes.some((s) => s === `${scope}.poly`)),
      `${JSON.stringify(text)} on line ${lineText}: want ${scope}, got ${found.map((t) => t.scopes.join(' '))}`,
    );
  }
}

function lineOf(name, part) {
  const lines = fs.readFileSync(path.join(__dirname, 'samples', name), 'utf8').split('\n');
  const found = lines.flatMap((line, i) => (line.includes(part) ? [i + 1] : []));
  assert.ok(found.length, `${name} has no line with ${part}`);
  return found;
}

const cases = {
  'current.poly': [
    ['package sample.v1', [['package', 'keyword.other.package'], ['sample.v1', 'entity.name.namespace']]],
    ['import "money.poly"', [['import', 'keyword.control.import'], ['money.poly', 'string.quoted.double']]],
    ['// One product', [['//', 'punctuation.definition.comment']]],
    ['struct Line {', [['struct', 'storage.type.struct'], ['Line', 'entity.name.type.struct']]],
    ['unit_cents: int64,', [['unit_cents', 'variable.other.property'], ['int64', 'support.type.primitive'], ['quantity', 'variable.other.property']]],
    ['note?: string', [['note', 'variable.other.property'], ['?', 'keyword.operator.optional']]],
    ['tags: list<string>', [['list', 'support.type.builtin'], ['string', 'support.type.primitive']]],
    ['struct Point', [['x', 'variable.other.property'], ['float64', 'support.type.primitive']]],
    ['host Store', [['host', 'storage.type.host'], ['Store', 'entity.name.type.interface']]],
    ['function save', [['save', 'entity.name.function'], ['line', 'variable.parameter'], ['Line', 'entity.name.type'], ['->', 'keyword.operator.arrow']]],
    ['const MAX_ITEMS = 100', [['const', 'storage.type.const'], ['MAX_ITEMS', 'variable.other.constant'], ['100', 'constant.numeric.integer']]],
    ['private const', [['private', 'storage.modifier'], ['int32', 'support.type.primitive'], ['3', 'constant.numeric.integer']]],
    ['private function', [['private', 'storage.modifier'], ['function', 'storage.type.function'], ['twice', 'entity.name.function']]],
    ['function div_mod', [['quotient', 'variable.parameter'], ['remainder', 'variable.parameter']]],
    ['require b != 0', [['require', 'keyword.control.require'], ['!=', 'keyword.operator.comparison']]],
    ['(quotient: a / b', [['quotient', 'variable.other.property'], ['remainder', 'variable.other.property'], ['/', 'keyword.operator.arithmetic']]],
    ['lines: list<Line>', [['lines', 'variable.parameter'], ['Line', 'entity.name.type']]],
    ['size(lines) <=', [['size', 'support.function.builtin'], ['MAX_ITEMS', 'variable.other.constant'], ['&&', 'keyword.operator.logical'], ['\\n', 'constant.character.escape']]],
    ['let (quotient', [['let', 'keyword.other.let'], ['rest', 'variable.other'], ['div_mod', 'entity.name.function.call']]],
    ['let big', [['0x1Fu', 'constant.numeric.hex'], ['10u', 'constant.numeric.integer']]],
    ['let huge', [['2.5e3', 'constant.numeric.float']]],
    ['let data', [['b', 'storage.type.string']]],
    ['let raw', [['r', 'storage.type.string'], ['a\\d', 'string.quoted.double'], ['triple "quoted" // text', 'string.quoted.triple']]],
    ['reduce(lines', [['reduce', 'support.function.macro'], ['int64', 'support.function.builtin'], ['unit_cents', 'variable.other.property']]],
    ['let found', [['has', 'support.function.macro'], ['Line', 'entity.name.type'], ['true', 'constant.language.boolean'], ['false', 'constant.language.boolean']]],
    ['name: n ==', [['name', 'variable.other.property'], ['math', 'support.class']]],
  ],
  'collections.poly': [
    ['-> stream<int64>', [['stream', 'support.type.builtin'], ['int64', 'support.type.primitive']]],
    ['name in prices', [['in', 'keyword.operator.in']]],
    ['parts.filter', [['filter', 'support.function.macro'], ['map', 'support.function.macro']]],
    ['prices: map<string, int64>', [['map', 'support.type.builtin'], ['string', 'support.type.primitive'], ['int64', 'support.type.primitive']]],
    ['{"x": x}', [['map', 'support.type.builtin'], ['x', 'string.quoted.double']]],
    ['s: set<string>', [['set', 'support.type.builtin'], ['list', 'support.function.builtin']]],
    ['set([x, y])', [['set', 'support.function.builtin']]],
    ['ids: set<uint64>', [['set', 'support.type.builtin'], ['uint64', 'support.type.primitive']]],
    ['stock: map<', [['stock', 'variable.other.property'], ['map', 'support.type.builtin']]],
  ],
  'invalid.poly': [
    ['a: int', [['int', 'invalid.illegal.type']]],
    ['b: optional', [['optional', 'invalid.illegal.type']]],
    ['c: float16', [['float16', 'invalid.illegal.unsupported']]],
    ['match: string', [['match', 'variable.other.property']]],
    ['let y = yield', [['yield', 'invalid.illegal.reserved'], ['\\q', 'invalid.illegal.escape']]],
    ['x.match', [['match', 'variable.other.property'], ['null', 'constant.language.null']]],
  ],
};

for (const [name, rows] of Object.entries(cases)) {
  test(`scopes of ${name}`, () => {
    const tokens = sample(name);
    for (const [part, wanted] of rows) expect(tokens, lineOf(name, part), wanted);
  });
}

test('a function name on the next line', () => {
  const { tokens, depth } = tokenize(grammar, 'function // c\n  total(a: int64) -> int64 {\n  a\n}');
  expect(tokens, [1], [['function', 'storage.type.function']]);
  expect(tokens, [2], [['total', 'entity.name.function'], ['a', 'variable.parameter']]);
  assert.strictEqual(depth, 1);
});

function polyFiles(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) return entry.name === 'node_modules' ? [] : polyFiles(full);
    return entry.name.endsWith('.poly') ? [full] : [];
  });
}

test('every .poly file of the repository highlights cleanly', () => {
  const files = ['testdata', 'examples', 'about'].flatMap((dir) => polyFiles(path.join(root, dir)));
  files.push(...['current.poly', 'collections.poly'].map((n) => path.join(__dirname, 'samples', n)));
  for (const name of ['blob.poly', 'text.poly']) {
    files.push(path.join(root, 'fn', 'conformance', 'testdata', 'native', name));
  }
  assert.ok(files.length > 10);
  for (const file of files) {
    const { tokens, depth } = tokenize(grammar, fs.readFileSync(file, 'utf8'));
    const bad = tokens.filter((t) => t.scopes.some((s) => s.startsWith('invalid.')));
    assert.deepStrictEqual(bad.map((t) => `${t.line}: ${t.text}`), [], file);
    assert.strictEqual(depth, 1, `${file} ends inside a rule`);
  }
});
