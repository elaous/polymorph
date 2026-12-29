package csharp

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// Static types that a method of the class can hide.
var qualifiedCall = regexp.MustCompile(`\b(Array|Math|MathF|Encoding|Utf8|Rune|StringComparison)\.`)

// helper is a private method; $Name in source stands for a helper's name.
type helper struct {
	name string
	// nested marks a class, which hides top-level types.
	nested bool
	// id separates overloads that share a name.
	id     string
	usings []string
	needs  []helper
	source string
}

const overflow = `throw new OverflowException("integer overflow")`

func generic(name, returns, params, constraints string) string {
	return "private static " + returns + " $" + name + "<T>(" + params + ")\n    where T : " + constraints
}

const (
	integerConstraint = "IBinaryInteger<T>"
	boundedConstraint = "IBinaryInteger<T>, IMinMaxValue<T>"
)

var numerics = []string{"System", "System.Numerics"}

var add = helper{name: "Add", usings: numerics, source: generic("Add", "T", "T x, T y", integerConstraint) + `
{
    var sum = unchecked(x + y);
    return (sum < x) == T.IsNegative(y)
        ? sum
        : ` + overflow + `;
}`}

var subtract = helper{name: "Subtract", usings: numerics, source: generic("Subtract", "T", "T x, T y", integerConstraint) + `
{
    var difference = unchecked(x - y);
    return (difference > x) == T.IsNegative(y)
        ? difference
        : ` + overflow + `;
}`}

var multiply = helper{name: "Multiply", usings: numerics, source: generic("Multiply", "T", "T x, T y", integerConstraint) + `
{
    try
    {
        return checked(x * y);
    }
    catch (OverflowException)
    {
        ` + overflow + `;
    }
}`}

func division(name, operator, zero string) helper {
	return helper{name: name, usings: numerics, source: generic(name, "T", "T x, T y", boundedConstraint) + `
{
    if (T.IsZero(y))
    {
        throw new DivideByZeroException("` + zero + `");
    }
    if (T.IsNegative(y) && y == -T.One && x == T.MinValue)
    {
        ` + overflow + `;
    }
    return x ` + operator + ` y;
}`}
}

var (
	divide    = division("Divide", "/", ir.DivisionByZero.Message())
	remainder = division("Remainder", "%", ir.ModulusByZero.Message())
)

var negate = helper{name: "Negate", usings: numerics, source: generic("Negate", "T", "T x", boundedConstraint) + ` =>
    x == T.MinValue ? ` + overflow + ` : -x;`}

var abs = helper{name: "Abs", usings: numerics, needs: []helper{negate},
	source: generic("Abs", "T", "T x", boundedConstraint) + ` =>
    T.IsNegative(x) ? $Negate(x) : x;`}

func extreme(name, operator string) helper {
	return helper{name: name, usings: numerics, source: generic(name, "T", "T x, T y", "INumber<T>") + `
{
    if (T.IsNaN(x) || T.IsNaN(y))
    {
        throw new ArithmeticException("` + ir.NaNComparison.Message() + `");
    }
    return y ` + operator + ` x ? y : x;
}`}
}

var (
	least    = extreme("Least", "<")
	greatest = extreme("Greatest", ">")
)

func element(id, list, count string, usings ...string) helper {
	return helper{name: "ElementAt", id: id, usings: append(usings, "System"),
		source: "private static T $ElementAt<T>(" + list + "<T> items, long index) =>\n" +
			"    (ulong)index < (ulong)items." + count + "\n" +
			"        ? items[(int)index]\n" +
			"        : throw new IndexOutOfRangeException(\"" + ir.IndexOutOfRange.Message() + "\");"}
}

var (
	spanElement = element("span", "ReadOnlySpan", "Length")
	listElement = element("list", "IReadOnlyList", "Count", "System.Collections.Generic")
)

var valueAt = helper{name: "ValueAt", usings: []string{"System.Collections.Generic"},
	source: `private static TValue $ValueAt<TKey, TValue>(IReadOnlyDictionary<TKey, TValue> map, TKey key) =>
    map.TryGetValue(key, out var value)
        ? value
        : throw new KeyNotFoundException("` + ir.KeyNotFound.Message() + `");`}

// containsKey takes the key first, to evaluate it first.
var containsKey = helper{name: "HasKey", usings: []string{"System.Collections.Generic"},
	source: `private static bool $HasKey<TKey, TValue>(TKey key, IReadOnlyDictionary<TKey, TValue> map) =>
    map.ContainsKey(key);`}

// sortedKeys ignores the comparer of the caller's dictionary.
func sortedKeys(key ir.Kind) helper {
	const name = "SortedKeys"
	const fill = `
    var keys = new TKey[map.Count];
    var i = 0;
    foreach (var pair in map)
    {
        keys[i++] = pair.Key;
    }
`
	usings := []string{"System", "System.Collections.Generic"}
	if key == ir.String {
		return helper{name: name, id: "string", usings: usings, needs: []helper{compareCodePoints},
			source: `private static string[] $SortedKeys<TValue>(IReadOnlyDictionary<string, TValue> map)
{` + strings.ReplaceAll(fill, "TKey", "string") + `    Array.Sort(keys, $CompareCodePoints);
    return keys;
}`}
	}
	return helper{name: name, id: "integer", usings: usings,
		source: `private static TKey[] $SortedKeys<TKey, TValue>(IReadOnlyDictionary<TKey, TValue> map)
    where TKey : notnull
{` + fill + `    Array.Sort(keys);
    return keys;
}`}
}

var containsItem = helper{name: "HasItem", usings: []string{"System.Collections.Generic"},
	source: `private static bool $HasItem<T>(T item, IReadOnlySet<T> set) =>
    set.Contains(item);`}

// sortedItems ignores the order of the caller's set.
func sortedItems(item ir.Kind) helper {
	const name = "SortedItems"
	const fill = `
    var items = new T[set.Count];
    var i = 0;
    foreach (var item in set)
    {
        items[i++] = item;
    }
`
	usings := []string{"System", "System.Collections.Generic"}
	if item == ir.String {
		return helper{name: name, id: "string", usings: usings, needs: []helper{compareCodePoints},
			source: `private static string[] $SortedItems(IReadOnlySet<string> set)
{` + strings.ReplaceAll(fill, "new T[", "new string[") + `    Array.Sort(items, $CompareCodePoints);
    return items;
}`}
	}
	return helper{name: name, id: "integer", usings: usings,
		source: `private static T[] $SortedItems<T>(IReadOnlySet<T> set)
{` + fill + `    Array.Sort(items);
    return items;
}`}
}

// sortedCopy orders string keys by code point, one overload per order.
func sortedCopy(key ir.Kind) helper {
	const name = "ToSortedDictionary"
	const fill = `
    foreach (var (key, value) in map)
    {
        copy.Add(key, value);
    }
    return copy;
}`
	usings := []string{"System.Collections.Generic"}
	if key == ir.String {
		return helper{name: name, id: "string", usings: usings, needs: []helper{codePointOrder},
			source: `private static SortedDictionary<string, TValue> $ToSortedDictionary<TValue>(
    IReadOnlyDictionary<string, TValue> map)
{
    var copy = new SortedDictionary<string, TValue>($CodePointOrder.Instance);` + fill}
	}
	return helper{name: name, id: "integer", usings: usings,
		source: `private static SortedDictionary<TKey, TValue> $ToSortedDictionary<TKey, TValue>(
    IReadOnlyDictionary<TKey, TValue> map)
    where TKey : notnull
{
    var copy = new SortedDictionary<TKey, TValue>();` + fill}
}

// A string marker recognizes the order of other generated files.
const orderMarker = `"polymorph code point order"`

var codePointOrder = helper{name: "CodePointOrder", nested: true, needs: []helper{compareCodePoints},
	usings: []string{"System.Collections.Generic"},
	source: `private sealed class $CodePointOrder : Comparer<string>
{
    public static readonly $CodePointOrder Instance = new();

    public override int Compare(string? x, string? y) => $CompareCodePoints(x!, y!);

    public override bool Equals(object? obj) => obj is ` + orderMarker + ` || base.Equals(obj);

    public override int GetHashCode() => base.GetHashCode();
}`}

var isOrdinal = helper{name: "IsOrdinal", usings: []string{"System.Collections.Generic"},
	source: `private static bool $IsOrdinal(object? comparer) =>
    comparer == (object)global::System.StringComparer.Ordinal
    || comparer == (object)global::System.Collections.Generic.EqualityComparer<string>.Default
    || comparer is IComparer<string> order && order.Equals(` + orderMarker + `);`}

// requireOrdinal rejects a container whose string lookups could differ.
func requireOrdinal(kind ir.Kind) helper {
	id, param, typ, noun := "map", "map", "IReadOnlyDictionary<string, TValue>", "keys"
	generics := "<TValue>"
	types := []string{
		"Generic.Dictionary", "Generic.SortedDictionary", "Concurrent.ConcurrentDictionary",
		"Immutable.ImmutableDictionary", "Immutable.ImmutableSortedDictionary", "Frozen.FrozenDictionary",
	}
	arguments, property := "<string, TValue>", "Comparer"
	if kind == ir.Set {
		id, param, typ, noun = "set", "set", "IReadOnlySet<string>", "items"
		generics, arguments = "", "<string>"
		types = []string{
			"Generic.HashSet", "Generic.SortedSet", "Immutable.ImmutableHashSet",
			"Immutable.ImmutableSortedSet", "Frozen.FrozenSet",
		}
	}
	var arms, names strings.Builder
	for i, t := range types {
		namespace, name, _ := strings.Cut(t, ".")
		full := "global::System.Collections." + namespace + "." + name + arguments
		read := property
		if namespace == "Immutable" {
			read = "KeyComparer"
			// Set builders are not an IReadOnlySet.
			if kind == ir.Map {
				fmt.Fprintf(&arms, "        %s.Builder c => c.KeyComparer,\n", full)
			}
		}
		fmt.Fprintf(&arms, "        %s c => c.%s,\n", full, read)
		switch i {
		case 0:
		case len(types) - 1:
			names.WriteString(" or ")
		default:
			names.WriteString(", ")
		}
		names.WriteString(name)
	}
	return helper{name: "RequireOrdinal", id: id, needs: []helper{isOrdinal},
		usings: []string{"System.Collections.Generic"},
		source: "private static " + typ + " $RequireOrdinal" + generics + "(\n    " + typ + " " + param + ")\n" +
			"{\n    object? comparer = " + param + " switch\n    {\n" + arms.String() +
			"        _ => null,\n    };\n" +
			"    return $IsOrdinal(comparer)\n        ? " + param + "\n" +
			"        : throw new global::System.ArgumentException(\n" +
			"            \"string " + noun + " must compare ordinally: pass a " + names.String() + "\"\n" +
			"            + \" with StringComparer.Ordinal\");\n}"}
}

var rangeSize = helper{name: "RangeSize", usings: []string{"System"}, source: `private static int $RangeSize(long n) =>
    n is >= 0 and <= int.MaxValue
        ? (int)n
        : throw new ArgumentOutOfRangeException(null, "` + ir.RangeOutOfBounds.Message() + `");`}

var codePointCount = helper{name: "CodePointCount", source: `private static int $CodePointCount(string s)
{
    var count = 0;
    foreach (var _ in s.EnumerateRunes())
    {
        count++;
    }
    return count;
}`}

var compareCodePoints = helper{name: "CompareCodePoints", usings: []string{"System"},
	source: `private static int $CompareCodePoints(string x, string y)
{
    var i = x.AsSpan().CommonPrefixLength(y);
    if (i == x.Length || i == y.Length)
    {
        return x.Length.CompareTo(y.Length);
    }
    // Surrogates sort above the rest of the BMP.
    static int Rank(char c) => char.IsSurrogate(c) ? c + 0x10000 : c;
    return Rank(x[i]).CompareTo(Rank(y[i]));
}`}

var concat = helper{name: "Concat", usings: []string{"System"},
	source: `private static byte[] $Concat(ReadOnlySpan<byte> x, ReadOnlySpan<byte> y)
{
    var result = new byte[x.Length + y.Length];
    x.CopyTo(result);
    y.CopyTo(result.AsSpan(x.Length));
    return result;
}`}

var decodeUTF8 = helper{name: "DecodeUtf8", usings: []string{"System", "System.Text", "System.Text.Unicode"},
	source: `private static string $DecodeUtf8(ReadOnlySpan<byte> bytes) =>
    Utf8.IsValid(bytes)
        ? Encoding.UTF8.GetString(bytes)
        : throw new DecoderFallbackException("` + ir.InvalidUTF8.Message() + `");`}

var conversionNames = map[ir.Kind]string{
	ir.Int8: "ToSByte", ir.Int16: "ToInt16", ir.Int32: "ToInt32", ir.Int64: "ToInt64",
	ir.Uint8: "ToByte", ir.Uint16: "ToUInt16", ir.Uint32: "ToUInt32", ir.Uint64: "ToUInt64",
	ir.Float32: "ToSingle", ir.Float64: "ToDouble",
}

// unsignedToFloat halves large values, keeping the sticky bit.
func unsignedToFloat(to ir.Kind) helper {
	name, t := conversionNames[to], typeNames[to]
	return helper{name: name, id: "ulong", source: fmt.Sprintf(`// .NET 8 can round ulong twice without AVX-512.
private static %s $%s(ulong value) =>
    value <= long.MaxValue ? (long)value : (%s)(long)((value >> 1) | (value & 1)) * 2;`, t, name, t)}
}

// narrowing is the checked conversion to an integer, one overload per source class.
func narrowing(from, to ir.Kind) helper {
	name, t := conversionNames[to], typeNames[to]
	failure := `throw new OverflowException("` + ir.ConversionOutOfRange.Message() + `")`
	h := helper{name: name, usings: []string{"System"}}
	if from.Float() {
		low, high := "t >= "+t+".MinValue", "t <= "+t+".MaxValue"
		switch to {
		case ir.Int64:
			low, high = "t >= -9223372036854775808.0", "t < 9223372036854775808.0"
		case ir.Uint64:
			low, high = "t >= 0", "t < 18446744073709551616.0"
		}
		h.id = "double"
		h.source = fmt.Sprintf(`private static %s $%s(double value)
{
    var t = Math.Truncate(value);
    return %s && %s
        ? (%s)t
        : %s;
}`, t, name, low, high, t, failure)
		return h
	}
	source := "long"
	var test string
	switch {
	case from.Signed() && to.Signed():
		test = fmt.Sprintf("value is >= %s.MinValue and <= %s.MaxValue", t, t)
	case from.Signed() && to == ir.Uint64:
		test = "value >= 0"
	case from.Signed():
		test = fmt.Sprintf("value is >= 0 and <= %s.MaxValue", t)
	default:
		source = "ulong"
		test = "value <= " + t + ".MaxValue"
		switch to {
		case ir.Int8, ir.Int16:
			test = "value <= (ulong)" + t + ".MaxValue"
		case ir.Int64:
			test = "value <= long.MaxValue"
		}
	}
	h.id = source
	h.source = fmt.Sprintf("private static %s $%s(%s value) =>\n    %s\n        ? (%s)value\n        : %s;",
		t, name, source, test, t, failure)
	return h
}

// helperName avoids the public methods of the class and the types.
func (c *class) helperName(name string) string {
	for c.members[name] || c.typeNamed(name) {
		name = "Checked" + name
	}
	return name
}

func (g *generator) typeNamed(name string) bool {
	for _, t := range g.types {
		if t == name {
			return true
		}
	}
	return false
}

func (c *class) use(h helper) string {
	c.helpers[h.name+" "+h.id] = h
	for _, n := range h.usings {
		c.usings[n] = true
	}
	for _, n := range h.needs {
		c.use(n)
	}
	return c.nameOf(h)
}

// nameOf also keeps a nested class from hiding types.
func (c *class) nameOf(h helper) string {
	name := c.helperName(h.name)
	for h.nested && (c.declared(name) || c.members[name]) {
		name = "Checked" + name
	}
	return name
}

// declared reports a top-level type of the file.
func (c *class) declared(name string) bool {
	return c.typeNamed(name) || slices.Contains(slices.Collect(maps.Values(c.classes)), name)
}

func (c *class) helperSource(out *strings.Builder) {
	var keys []string
	for k := range c.helpers {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		h := c.helpers[k]
		source := h.source
		for _, n := range append([]helper{h}, h.needs...) {
			source = strings.ReplaceAll(source, "$"+n.name, c.nameOf(n))
		}
		source = qualifiedCall.ReplaceAllStringFunc(source, func(call string) string {
			if name := strings.TrimSuffix(call, "."); c.members[name] || c.segment(name) || c.declared(name) {
				return c.framework(name) + "."
			}
			return call
		})
		if missing := "KeyNotFoundException"; c.segment(missing) {
			source = strings.ReplaceAll(source, "new "+missing, "new "+qualified(missing))
		}
		out.WriteString("\n")
		for _, line := range strings.Split(source, "\n") {
			out.WriteString(strings.TrimRight("    "+line, " ") + "\n")
		}
	}
}
