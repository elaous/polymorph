'use strict';

const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const { test, before } = require('node:test');
const { load, tokenize } = require('./grammar');

const root = path.join(__dirname, '..', '..', '..');
const read = (file) => fs.readFileSync(path.join(root, file), 'utf8');
const parser = read('fn/syntax/parse.go');
const loader = read('fn/load/poly.go');

const quoted = (text) => [...text.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
const words = (list) => list.filter((w) => /^[a-z][a-z0-9]*$/.test(w));

function goMap(name) {
  const found = new RegExp(`var ${name} = map\\[string\\](?:bool|string)\\{([^}]*)\\}`).exec(parser);
  assert.ok(found, `fn/syntax has no map ${name}`);
  return words([...found[1].matchAll(/"([^"]*)":/g)].map((m) => m[1]));
}

function wordLists(name) {
  const found = new RegExp(`var ${name} = words\\(([^)]*)\\)`).exec(loader);
  assert.ok(found, `fn/load has no list ${name}`);
  return quoted(found[1]).join(' ').split(/\s+/);
}

function parsedWords() {
  const lists = [...parser.matchAll(/\b(?:case|p\.accept\(|p\.expect\()([^\n:{]*)/g)].flatMap((m) => quoted(m[1]));
  const compared = [...parser.matchAll(/(?:p\.lit\([^)]*\)|\bname|\bhead,) (?:[!=]= )?"([^"]*)"/g)].map((m) => m[1]);
  return words([...lists, ...compared]);
}

let grammar;
before(async () => {
  grammar = await load();
});

const special = /^(storage|keyword|support\.type|constant\.language|invalid)\./;
const marked = (source, word) =>
  tokenize(grammar, source).tokens.some((t) => t.text.trim() === word && t.scopes.some((s) => special.test(s)));

const contexts = (word) => [
  `${word} x`,
  `private function f() -> int64`,
  `function f(a: ${word}) -> int64`,
  `function f(a: ${word}<int64>) -> int64`,
  `  let y = ${word}`,
  `  ${word} x > 0`,
];

test('every word of fn/syntax and fn/load is highlighted', () => {
  const all = new Set([
    ...parsedWords(),
    ...goMap('scalars'),
    ...goMap('renamed'),
    ...goMap('reserved'),
    ...wordLists('reserved'),
    ...wordLists('reservedHere'),
    ...wordLists('unreadable'),
  ]);
  for (const word of ['package', 'import', 'struct', 'host', 'private', 'const', 'function', 'require', 'let', 'list']) {
    assert.ok(all.has(word), `the extraction lost ${word}`);
  }
  const missing = [...all].filter((word) => !contexts(word).some((source) => marked(source, word)));
  assert.deepStrictEqual(missing, []);
});

test('every word of the grammar is known to the compiler', () => {
  const pending = ['map', 'set', 'stream', 'optional', 'tune'];
  const repository = JSON.parse(read('editors/vscode/syntaxes/poly.tmLanguage.json')).repository;
  const known = new Set([
    ...quoted(parser).join(' ').split(/\W+/),
    ...quoted(loader).join(' ').split(/\W+/),
    ...pending,
  ]);
  const listed = [];
  for (const rule of ['type', 'word', 'statement', 'package', 'import', 'modifier']) {
    for (const { match = '', begin = '' } of repository[rule].patterns) {
      const bare = (match + begin).replace(/\(\?<?[=!][^)]*\)|\\[a-zA-Z]|\[[^\]]*\]/g, ' ');
      listed.push(...words(bare.split(/\W+/)));
    }
  }
  assert.ok(listed.length > 30);
  assert.deepStrictEqual(listed.filter((word) => !known.has(word)), []);
});
