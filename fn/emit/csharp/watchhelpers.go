package csharp

var occurrences = helper{name: "Occurrences", source: `private sealed class $Occurrences
{
    private readonly string part;
    private readonly int[] back;
    private int matched;

    public int Count;

    public $Occurrences(string part)
    {
        this.part = part;
        back = new int[part.Length];
        for (int i = 1, k = 0; i < part.Length; i++)
        {
            while (k > 0 && part[i] != part[k])
            {
                k = back[k - 1];
            }
            if (part[i] == part[k])
            {
                k++;
            }
            back[i] = k;
        }
    }

    public $Occurrences With(params string[] texts)
    {
        var copy = ($Occurrences)MemberwiseClone();
        foreach (var text in texts)
        {
            copy.Append(text);
        }
        return copy;
    }

    public void Append(string text)
    {
        foreach (var c in text)
        {
            while (matched > 0 && part[matched] != c)
            {
                matched = back[matched - 1];
            }
            if (part[matched] == c)
            {
                matched++;
            }
            if (matched == part.Length)
            {
                Count++;
                matched = 0;
            }
        }
    }
}`}

// A suffix automaton finds any substring of the appended text.
var textSearch = helper{name: "TextSearch", source: `private sealed class $TextSearch
{
    private readonly global::System.Collections.Generic.List<State> states = new() { new State(0, -1) };
    private int last;

    public void Append(string text)
    {
        foreach (var c in text)
        {
            Add(c);
        }
    }

    public bool Contains(string part)
    {
        var at = 0;
        foreach (var c in part)
        {
            if (!states[at].Next.TryGetValue(c, out at))
            {
                return false;
            }
        }
        return true;
    }

    private void Add(char c)
    {
        var added = states.Count;
        states.Add(new State(states[last].Length + 1, 0));
        var p = last;
        last = added;
        while (p != -1 && !states[p].Next.ContainsKey(c))
        {
            states[p].Next[c] = added;
            p = states[p].Link;
        }
        if (p == -1)
        {
            return;
        }
        var q = states[p].Next[c];
        if (states[p].Length + 1 == states[q].Length)
        {
            states[added].Link = q;
            return;
        }
        var clone = states.Count;
        states.Add(new State(states[p].Length + 1, states[q].Link));
        foreach (var next in states[q].Next)
        {
            states[clone].Next.Add(next.Key, next.Value);
        }
        while (p != -1 && states[p].Next.TryGetValue(c, out var to) && to == q)
        {
            states[p].Next[c] = clone;
            p = states[p].Link;
        }
        states[q].Link = clone;
        states[added].Link = clone;
    }

    private sealed class State
    {
        public readonly global::System.Collections.Generic.Dictionary<char, int> Next = new();
        public readonly int Length;
        public int Link;

        public State(int length, int link)
        {
            Length = length;
            Link = link;
        }
    }
}`}

var margins = helper{name: "Margins", source: `private sealed class $Margins
{
    private readonly string cutset;
    private int total;
    private int leading;
    private int trailing;

    public $Margins(string cutset)
    {
        this.cutset = cutset;
    }

    public int Stripped => leading == total ? 0 : total - leading - trailing;

    public int StrippedEnd => total - trailing;

    public $Margins With(params string[] texts)
    {
        var copy = ($Margins)MemberwiseClone();
        foreach (var text in texts)
        {
            copy.Append(text);
        }
        return copy;
    }

    public void Append(string text)
    {
        foreach (var rune in text.EnumerateRunes())
        {
            var cut = false;
            foreach (var other in cutset.EnumerateRunes())
            {
                cut |= other == rune;
            }
            if (cut && leading == total)
            {
                leading++;
            }
            trailing = cut ? trailing + 1 : 0;
            total++;
        }
    }
}`}

// The pattern has no groups or alternation: its states are a line.
var patternRun = helper{name: "PatternRun", source: `private sealed class $PatternRun
{
    private readonly global::System.Collections.Generic.List<int[]> atoms = new();
    private readonly global::System.Collections.Generic.List<bool> skips = new();
    private readonly global::System.Collections.Generic.List<bool> loops = new();
    private bool[] at;
    private bool[] next;

    public $PatternRun(int[][] pattern)
    {
        foreach (var atom in pattern)
        {
            var (min, max) = (atom[0], atom[1]);
            var states = max < 0 ? min + 1 : max;
            for (var i = 0; i < states; i++)
            {
                atoms.Add(atom);
                skips.Add(i >= min);
                loops.Add(max < 0 && i == min);
            }
        }
        at = new bool[atoms.Count + 1];
        next = new bool[atoms.Count + 1];
        at[0] = true;
        Skip(at);
    }

    public bool IsMatch()
    {
        return at[atoms.Count];
    }

    public $PatternRun With(params string[] texts)
    {
        var copy = ($PatternRun)MemberwiseClone();
        copy.at = (bool[])at.Clone();
        copy.next = new bool[next.Length];
        foreach (var text in texts)
        {
            copy.Append(text);
        }
        return copy;
    }

    public void Append(string text)
    {
        foreach (var rune in text.EnumerateRunes())
        {
            global::System.Array.Clear(next, 0, next.Length);
            for (var i = 0; i < atoms.Count; i++)
            {
                if (at[i] && Holds(atoms[i], rune.Value))
                {
                    next[loops[i] ? i : i + 1] = true;
                }
            }
            Skip(next);
            (at, next) = (next, at);
        }
    }

    private static bool Holds(int[] atom, int c)
    {
        for (var i = 2; i < atom.Length; i += 2)
        {
            if (c >= atom[i] && c <= atom[i + 1])
            {
                return true;
            }
        }
        return false;
    }

    private void Skip(bool[] set)
    {
        for (var i = 0; i < atoms.Count; i++)
        {
            if (set[i] && skips[i])
            {
                set[i + 1] = true;
            }
        }
    }
}`}

// Only as much is joined as the other side can tell apart.
var partsPrefix = helper{name: "JoinedStart", source: `private static string $JoinedStart(
    global::System.Text.StringBuilder text, string[] parts, int length)
{
    return text.Length >= length ? text.ToString(0, length) : text.ToString() + string.Concat(parts);
}`}

var partsSuffix = helper{name: "JoinedEnd", source: `private static string $JoinedEnd(
    global::System.Text.StringBuilder text, string[] parts, int length)
{
    var kept = length < 0 ? 0 : length < text.Length ? length : text.Length;
    return text.ToString(text.Length - kept, kept) + string.Concat(parts);
}`}

func joinedText(name, result, expression string, needs ...helper) helper {
	return helper{name: name, usings: []string{"System"}, needs: needs, source: `private static ` + result + ` $` + name + `(
    global::System.Text.StringBuilder text, string[] parts, string other)
{
    return ` + expression + `;
}`}
}

var (
	partsEqual = joinedText("JoinedEquals", "bool",
		"$JoinedStart(text, parts, other.Length + 1) == other", partsPrefix)
	partsStart = joinedText("JoinedStartsWith", "bool",
		"$JoinedStart(text, parts, other.Length).StartsWith(other, StringComparison.Ordinal)", partsPrefix)
	partsEnd = joinedText("JoinedEndsWith", "bool",
		"$JoinedEnd(text, parts, other.Length).EndsWith(other, StringComparison.Ordinal)", partsSuffix)
	partsCompare = joinedText("JoinedCompare", "int",
		"$CompareCodePoints($JoinedStart(text, parts, other.Length + 1), other)", partsPrefix, compareCodePoints)
)

var partsContain = helper{name: "JoinedContains", usings: []string{"System"}, needs: []helper{partsSuffix, textSearch},
	source: `private static bool $JoinedContains(
    $TextSearch search, global::System.Text.StringBuilder text, string[] parts, string other)
{
    return search.Contains(other)
        || $JoinedEnd(text, parts, other.Length - 1).Contains(other, StringComparison.Ordinal);
}`}

var partsFound = helper{name: "JoinedFound", usings: []string{"System"}, needs: []helper{partsSuffix},
	source: `private static bool $JoinedFound(
    bool found, global::System.Text.StringBuilder text, string[] parts, string other)
{
    return found
        || $JoinedEnd(text, parts, other.Length - 1).Contains(other, StringComparison.Ordinal);
}`}

var bytesPrefix = helper{name: "JoinedBytes", usings: []string{"System"}, source: `private static byte[] $JoinedBytes(
    ReadOnlySpan<byte> text, byte[][] parts, int length)
{
    var joined = new byte[length];
    var size = global::System.Math.Min(text.Length, length);
    text.Slice(0, size).CopyTo(joined);
    foreach (var part in parts)
    {
        var kept = global::System.Math.Min(part.Length, length - size);
        global::System.Array.Copy(part, 0, joined, size, kept);
        size += kept;
    }
    global::System.Array.Resize(ref joined, size);
    return joined;
}`}

func joinedData(name, result, method string) helper {
	return helper{name: name, usings: []string{"System"}, needs: []helper{bytesPrefix},
		source: `private static ` + result + ` $` + name + `(
    ReadOnlySpan<byte> text, byte[][] parts, ReadOnlySpan<byte> other)
{
    return ((ReadOnlySpan<byte>)$JoinedBytes(text, parts, other.Length + 1)).` + method + `(other);
}`}
}

var (
	bytesEqual   = joinedData("JoinedBytesEquals", "bool", "SequenceEqual")
	bytesCompare = joinedData("JoinedBytesCompare", "int", "SequenceCompareTo")
)
