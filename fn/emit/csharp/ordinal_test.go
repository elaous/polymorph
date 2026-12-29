package csharp

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// The struct and function names collide with helper names.
const lookupSource = `package ordinal.v1

struct CodePointOrder {
  weights: map<string, int64>
  names: set<string>
}

function is_ordinal(m: map<string, int64>, k: string) -> bool { k in m }

function require_ordinal(m: map<string, int64>, k: string) -> int64 { m[k] }

function holds(s: set<string>, x: string) -> bool { x in s }

function field(g: CodePointOrder, k: string) -> bool { k in g.weights && k in g.names }

function failing(m: map<string, int64>, a: list<string>, i: int64) -> bool { a[i] in m }

function built(k: string) -> map<string, int64> { {k: 1} }

function members(k: string) -> set<string> { set([k]) }

function copied(m: map<string, int64>) -> map<string, int64> { m }

function copied_set(s: set<string>) -> set<string> { s }
`

const otherSource = `package ordinal.v1

function get(m: map<string, int64>, k: string) -> int64 { m[k] }

function holds(s: set<string>, x: string) -> bool { x in s }
`

const lookupProgram = `#nullable enable
using System;
using System.Collections;
using System.Collections.Concurrent;
using System.Collections.Frozen;
using System.Collections.Generic;
using System.Collections.Immutable;
using System.Collections.ObjectModel;
using Ordinal.V1;

var failures = 0;

void Expect(string label, bool rejected, Func<bool> call)
{
    var got = "accepted";
    try
    {
        got = call() ? "accepted" : "wrong answer";
    }
    catch (ArgumentException error) when (
        error.Message.Contains("must compare ordinally: pass a ")
        && error.Message.EndsWith(" with StringComparer.Ordinal"))
    {
        got = "rejected";
    }
    var want = rejected ? "rejected" : "accepted";
    if (got != want)
    {
        Console.WriteLine($"{label}: {got}, want {want}");
        failures++;
    }
}

void Map(string label, bool rejected, IReadOnlyDictionary<string, long> m)
{
    Expect(label + " in", rejected, () => Lookup.IsOrdinal(m, "a"));
    Expect(label + " index", rejected, () => Lookup.RequireOrdinal(m, "a") == 1);
    Expect(label + " field", rejected, () => Lookup.Field(new CodePointOrder(m, new HashSet<string> { "a" }), "a"));
    Expect(label + " key first", rejected, () => Lookup.Failing(m, new[] { "a" }, 0));
}

void Set(string label, bool rejected, IReadOnlySet<string> s)
{
    Expect(label + " in", rejected, () => Lookup.Holds(s, "a"));
    Expect(label + " field", rejected,
        () => Lookup.Field(new CodePointOrder(new Dictionary<string, long> { ["a"] = 1 }, s), "a"));
}

var one = new Dictionary<string, long> { ["a"] = 1 };
var item = new[] { "a" };
var equalities = new (string, IEqualityComparer<string>?, bool)[]
{
    ("default", null, false),
    ("Default", EqualityComparer<string>.Default, false),
    ("Ordinal", StringComparer.Ordinal, false),
    ("FromComparison", StringComparer.FromComparison(StringComparison.Ordinal), false),
    ("OrdinalIgnoreCase", StringComparer.OrdinalIgnoreCase, true),
    ("InvariantCulture", StringComparer.InvariantCulture, true),
};
foreach (var (name, comparer, rejected) in equalities)
{
    var dictionary = new Dictionary<string, long>(one, comparer);
    Map("Dictionary " + name, rejected, dictionary);
    Map("ConcurrentDictionary " + name, rejected,
        new ConcurrentDictionary<string, long>(one, comparer ?? EqualityComparer<string>.Default));
    Map("ImmutableDictionary " + name, rejected, dictionary.ToImmutableDictionary(comparer));
    var builder = ImmutableDictionary.CreateBuilder<string, long>(comparer);
    builder.AddRange(one);
    Map("ImmutableDictionary.Builder " + name, rejected, builder);
    Map("FrozenDictionary " + name, rejected, dictionary.ToFrozenDictionary(comparer));

    Set("HashSet " + name, rejected, new HashSet<string>(item, comparer));
    Set("ImmutableHashSet " + name, rejected, item.ToImmutableHashSet(comparer));
    Set("FrozenSet " + name, rejected, item.ToFrozenSet(comparer));
}
Map("ConcurrentDictionary", false, new ConcurrentDictionary<string, long>(one));

var orders = new (string, IComparer<string>?, bool)[]
{
    ("default", null, true),
    ("Ordinal", StringComparer.Ordinal, false),
    ("OrdinalIgnoreCase", StringComparer.OrdinalIgnoreCase, true),
    ("InvariantCulture", StringComparer.InvariantCulture, true),
    ("own", Comparer<string>.Create(string.CompareOrdinal), true),
};
foreach (var (name, order, rejected) in orders)
{
    var sorted = new SortedDictionary<string, long>(one, order);
    Map("SortedDictionary " + name, rejected, sorted);
    Map("ImmutableSortedDictionary " + name, rejected, one.ToImmutableSortedDictionary(order));
    var builder = ImmutableSortedDictionary.CreateBuilder<string, long>(order);
    builder.AddRange(one);
    Map("ImmutableSortedDictionary.Builder " + name, rejected, builder);

    Set("SortedSet " + name, rejected, new SortedSet<string>(item, order));
    Set("ImmutableSortedSet " + name, rejected, item.ToImmutableSortedSet(order));
}

Map("ReadOnlyDictionary", true, new ReadOnlyDictionary<string, long>(one));
Map("own dictionary", true, new OwnMap());

Map("built", false, Lookup.Built("a"));
Map("copied", false, Lookup.Copied(one));
Set("members", false, Lookup.Members("a"));
Set("copied set", false, Lookup.CopiedSet(new HashSet<string> { "a" }));
Expect("other file map", false, () => Other.Get(Lookup.Built("a"), "a") == 1);
Expect("other file set", false, () => Other.Holds(Lookup.Members("a"), "a"));

return failures;

sealed class OwnMap : IReadOnlyDictionary<string, long>
{
    public long this[string key] => 1;
    public IEnumerable<string> Keys => new[] { "a" };
    public IEnumerable<long> Values => new[] { 1L };
    public int Count => 1;
    public bool ContainsKey(string key) => true;
    public bool TryGetValue(string key, out long value)
    {
        value = 1;
        return true;
    }
    public IEnumerator<KeyValuePair<string, long>> GetEnumerator()
    {
        yield return new("a", 1);
    }
    IEnumerator IEnumerable.GetEnumerator() => GetEnumerator();
}
`

const lookupProject = `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net8.0</TargetFramework>
    <Nullable>enable</Nullable>
    <UseAppHost>false</UseAppHost>
  </PropertyGroup>
</Project>
`

func TestLookupsRejectContainersThatAreNotOrdinal(t *testing.T) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("dotnet is missing")
	}
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, source := range map[string]string{"lookup.poly": lookupSource, "other.poly": otherSource} {
		loaded, err := load.Load(write(name, source))
		if err != nil {
			t.Fatal(err)
		}
		file, err := lower.File(loaded)
		if err != nil {
			t.Fatal(err)
		}
		files, err := Emitter{}.Emit(file)
		if err != nil {
			t.Fatal(err)
		}
		for output, content := range files {
			write(output, content)
		}
	}
	write("Program.cs", lookupProgram)
	write("lookups.csproj", lookupProject)
	// No package is needed, so restore stays offline.
	write("NuGet.config", "<configuration><packageSources><clear /></packageSources></configuration>\n")
	for _, args := range [][]string{
		{"build", "-warnaserror", "-c", "Release", "-o", "out", "-nodeReuse:false", "-p:UseSharedCompilation=false"},
		{"out/lookups.dll"},
	} {
		command := exec.Command("dotnet", args...)
		command.Dir = dir
		command.Env = append(os.Environ(), "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("dotnet %s: %v\n%s", args[0], err, output)
		}
	}
}
