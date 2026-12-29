package typescript

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

type helper struct {
	needs  []string
	source string
}

var helpers = map[string]helper{
	"utf8Encoder": {source: `const utf8Encoder = new TextEncoder();`},
	"utf8Decoder": {source: `const utf8Decoder = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });`},
	"decodeUtf8": {needs: []string{"utf8Decoder"}, source: `function decodeUtf8(data: Uint8Array): string {
  try {
    return utf8Decoder.decode(data);
  } catch {
    throw new Error("invalid UTF-8");
  }
}`},
	"countCodePoints": {source: `function countCodePoints(text: string): number {
  let count = 0;
  for (const _ of text) {
    count++;
  }
  return count;
}`},
	"stripCodePoints": {source: `/** Removes the code points of cutset from both ends of text. */
function stripCodePoints(text: string, cutset: string): string {
  const points = [...text];
  let start = 0;
  let end = points.length;
  while (start < end && cutset.includes(points[start]!)) {
    start++;
  }
  while (end > start && cutset.includes(points[end - 1]!)) {
    end--;
  }
  return points.slice(start, end).join("");
}`},
	"stripEndCodePoints": {source: `/** Removes the code points of cutset from the end of text. */
function stripEndCodePoints(text: string, cutset: string): string {
  const points = [...text];
  let end = points.length;
  while (end > 0 && cutset.includes(points[end - 1]!)) {
    end--;
  }
  return points.slice(0, end).join("");
}`},
	"lowerAscii": {source: `/** Lowers A to Z alone. */
function lowerAscii(text: string): string {
  return text.replace(/[A-Z]/g, (c) => c.toLowerCase());
}`},
	"sortedKeys": {source: `function sortedKeys<K extends number | bigint>(entries: ReadonlyMap<K, unknown>): K[] {
  return [...entries.keys()].sort((a, b) => (a < b ? -1 : 1));
}`},
	"sortedStringKeys": {needs: []string{"compareStrings"}, source: `function sortedStringKeys(entries: ReadonlyMap<string, unknown>): string[] {
  return [...entries.keys()].sort(compareStrings);
}`},
	"sortedItems": {source: `function sortedItems<T extends number | bigint>(items: ReadonlySet<T>): T[] {
  return [...items].sort((a, b) => (a < b ? -1 : 1));
}`},
	"sortedStringItems": {needs: []string{"compareStrings"}, source: `function sortedStringItems(items: ReadonlySet<string>): string[] {
  return [...items].sort(compareStrings);
}`},
	"compareStrings": {source: `/** Orders by code point, unlike the < operator. */
function compareStrings(a: string, b: string): number {
  const length = Math.min(a.length, b.length);
  for (let i = 0; i < length; i++) {
    const x = a.codePointAt(i)!;
    const y = b.codePointAt(i)!;
    if (x !== y) {
      return x - y;
    }
  }
  return a.length - b.length;
}`},
	"compareBytes": {source: `function compareBytes(a: Uint8Array, b: Uint8Array): number {
  const length = Math.min(a.length, b.length);
  for (let i = 0; i < length; i++) {
    if (a[i] !== b[i]) {
      return a[i]! - b[i]!;
    }
  }
  return a.length - b.length;
}`},
	"equalBytes": {source: `function equalBytes(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) {
    return false;
  }
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) {
      return false;
    }
  }
  return true;
}`},
	"concatBytes": {source: `function concatBytes(a: Uint8Array, b: Uint8Array): Uint8Array {
  const out = new Uint8Array(a.length + b.length);
  out.set(a);
  out.set(b, a.length);
  return out;
}`},
	"itemAt": {source: `function itemAt<T>(items: ArrayLike<T>, index: bigint): T {
  if (index < 0n || index >= BigInt(items.length)) {
    throw new RangeError("index out of range");
  }
  return items[Number(index)]!;
}`},
	"valueAt": {source: `function valueAt<K, V>(entries: ReadonlyMap<K, V>, key: K): V {
  const value = entries.get(key);
  if (value === undefined) {
    throw new Error("key not found");
  }
  return value;
}`},
	"insertUnique": {source: `function insertUnique<K, V>(entries: Map<K, V>, key: K, value: V): void {
  if (entries.has(key)) {
    throw new Error("duplicate key");
  }
  entries.set(key, value);
}`},
	"hasKey": {source: `function hasKey<K>(key: K, entries: ReadonlyMap<K, unknown>): boolean {
  return entries.has(key);
}`},
	"hasItem": {source: `function hasItem<T>(item: T, items: ReadonlySet<T>): boolean {
  return items.has(item);
}`},
	"checkRange": {source: `function checkRange(size: bigint): number {
  if (size < 0n || size > 2147483647n) {
    throw new RangeError("range size out of bounds");
  }
  return Number(size);
}`},
	"dropNegativeZero": {source: `/** Integer results must never be -0. */
function dropNegativeZero(value: number): number {
  return value + 0;
}`},
	"truncate": {needs: []string{"dropNegativeZero"}, source: `function truncate(value: number): number {
  return dropNegativeZero(Math.trunc(value));
}`},
	"roundToFloat32": {source: `function roundToFloat32(value: bigint): number {
  if (value < 0n) {
    return -roundToFloat32(-value);
  }
  if (value < 1n << 53n) {
    return Math.fround(Number(value));
  }
  // A sticky low bit prevents double rounding.
  const sticky = (value & 0x7ffn) === 0n ? 0n : 1n;
  return Math.fround(Number((value >> 11n) | sticky)) * 2048;
}`},
	"absBigInt": {source: `function absBigInt(value: bigint): bigint {
  return value < 0n ? -value : value;
}`},
	"leastBigInt": {source: `function leastBigInt(a: bigint, b: bigint): bigint {
  return b < a ? b : a;
}`},
	"greatestBigInt": {source: `function greatestBigInt(a: bigint, b: bigint): bigint {
  return b > a ? b : a;
}`},
	"least":    {source: extreme("least", "<")},
	"greatest": {source: extreme("greatest", ">")},
}

func extreme(name, op string) string {
	return fmt.Sprintf(`function %s(a: number, b: number): number {
  if (Number.isNaN(a) || Number.isNaN(b)) {
    throw new Error("NaN values cannot be ordered");
  }
  return b %s a ? b : a;
}`, name, op)
}

func title(k ir.Kind) string {
	s := k.String()
	return strings.ToUpper(s[:1]) + s[1:]
}

// throwUnless guards a helper with a failure.
func throwUnless(condition string, kind ir.FailKind) string {
	return fmt.Sprintf("  if (%s) {\n    throw new %s(%q);\n  }\n", condition, errorClass(kind), kind.Message())
}

func indented(block string) string {
	return "  " + strings.ReplaceAll(strings.TrimSuffix(block, "\n"), "\n", "\n  ") + "\n"
}

// limits are the smallest and largest values of an integer kind.
func limits(k ir.Kind) (string, string) {
	bits := k.Bits()
	switch {
	case k == ir.Int64:
		return "-(1n << 63n)", "(1n << 63n) - 1n"
	case k == ir.Uint64:
		return "0n", "(1n << 64n) - 1n"
	case k.Signed():
		return fmt.Sprint(-1 << (bits - 1)), fmt.Sprint(1<<(bits-1) - 1)
	}
	return "0", fmt.Sprint(uint64(1)<<bits - 1)
}

func init() {
	for k := ir.Int8; k <= ir.Uint64; k++ {
		name, kind := title(k), "number"
		if big(k) {
			kind = "bigint"
		}
		low, high := limits(k)
		outside := func(v string) string { return fmt.Sprintf("%s < %s || %s > %s", v, low, v, high) }

		result := "value"
		if k.Signed() && !big(k) {
			result = "dropNegativeZero(value)"
		}
		check := helper{source: fmt.Sprintf("function check%s(value: %s): %s {\n%s  return %s;\n}",
			name, kind, kind, throwUnless(outside("value"), ir.Overflow), result)}
		if result != "value" {
			check.needs = []string{"dropNegativeZero"}
		}
		helpers["check"+name] = check

		if big(k) {
			finite := throwUnless("!Number.isFinite(value)", ir.ConversionOutOfRange)
			helpers["to"+name] = helper{source: fmt.Sprintf(`function to%s(value: number | bigint): bigint {
  if (typeof value === "number") {
%s    value = BigInt(Math.trunc(value));
  }
%s  return value;
}`, name, indented(finite), throwUnless(outside("value"), ir.ConversionOutOfRange))}
		} else {
			to := helper{needs: []string{"dropNegativeZero"}}
			to.source = fmt.Sprintf("function to%s(value: number): number {\n  const truncated = Math.trunc(value);\n%s  return dropNegativeZero(truncated);\n}",
				name, throwUnless(fmt.Sprintf("!(truncated >= %s && truncated <= %s)", low, high), ir.ConversionOutOfRange))
			helpers["to"+name] = to
		}

		zero := "b === 0"
		if big(k) {
			zero = "b === 0n"
		}
		switch {
		case k.Signed():
			minusOne, quotient := "-1", "Math.trunc(a / b)"
			remainder, needs := "dropNegativeZero(a % b)", []string{"dropNegativeZero"}
			if big(k) {
				minusOne, quotient, remainder, needs = "-1n", "a / b", "a % b", nil
			}
			helpers["divide"+name] = helper{needs: []string{"check" + name}, source: fmt.Sprintf(
				"function divide%s(a: %s, b: %s): %s {\n%s  return check%s(%s);\n}",
				name, kind, kind, kind, throwUnless(zero, ir.DivisionByZero), name, quotient)}
			helpers["remainder"+name] = helper{needs: needs, source: fmt.Sprintf(
				"function remainder%s(a: %s, b: %s): %s {\n%s%s  return %s;\n}",
				name, kind, kind, kind, throwUnless(zero, ir.ModulusByZero),
				throwUnless(fmt.Sprintf("b === %s && a === %s", minusOne, low), ir.Overflow), remainder)}
		default:
			suffix, quotient := "Uint", "Math.trunc(a / b)"
			if big(k) {
				suffix, quotient = name, "a / b"
			}
			helpers["divide"+suffix] = helper{source: fmt.Sprintf("function divide%s(a: %s, b: %s): %s {\n%s  return %s;\n}",
				suffix, kind, kind, kind, throwUnless(zero, ir.DivisionByZero), quotient)}
			helpers["remainder"+suffix] = helper{source: fmt.Sprintf("function remainder%s(a: %s, b: %s): %s {\n%s  return a %% b;\n}",
				suffix, kind, kind, kind, throwUnless(zero, ir.ModulusByZero))}
		}
	}
}

// used is the helpers in use and what they need.
func (g *generator) used() map[string]bool {
	used := map[string]bool{}
	var add func(string)
	add = func(name string) {
		used[name] = true
		for _, n := range helpers[name].needs {
			add(n)
		}
	}
	for name := range g.helpers {
		add(name)
	}
	return used
}

func (g *generator) writeHelpers(out *strings.Builder) {
	var names []string
	for name := range g.used() {
		names = append(names, name)
	}
	// Constants go ahead of the functions.
	slices.SortFunc(names, func(a, b string) int {
		if c := strings.HasPrefix(helpers[a].source, "const "); c != strings.HasPrefix(helpers[b].source, "const ") {
			if c {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, name := range names {
		out.WriteString("\n" + helpers[name].source + "\n")
	}
}
