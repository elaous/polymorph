package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// halve is a minimal file of one package.
func halve(pkg string) *ir.File {
	a := &ir.Var{Name: "a", Type: ir.Scalar(ir.Float64)}
	return &ir.File{Source: "a.poly", Name: "a", Package: pkg, Functions: []*ir.Function{{
		Name: "half", Params: []*ir.Var{a}, Result: a.Type,
		Body: []ir.Stmt{&ir.Return{Value: &ir.Ref{Var: a}}},
	}}}
}

func requireTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
				t.Fatalf("%s is required: %v", tool, err)
			}
			t.Skipf("%s is not on the path", tool)
		}
	}
}

func output(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%.3000s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

const headers = `#include <algorithm>
#include <cmath>
#include <complex>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <memory>
#include <string>
#include <thread>
#include <assert.h>
#include <fenv.h>
#include <inttypes.h>
#include <locale.h>
#include <math.h>
#include <setjmp.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <uchar.h>
#include <wchar.h>
#include <wctype.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/wait.h>
`

// Every word of the system headers is rejected or usable as a namespace.
func TestAcceptedPackagesCompileAsNamespaces(t *testing.T) {
	requireTools(t, "g++", "clang++")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "std.h"), []byte(headers), 0o644); err != nil {
		t.Fatal(err)
	}
	words := []string{"linux", "unix", "log", "system"}
	for _, compiler := range []string{"g++", "clang++"} {
		text := output(t, dir, compiler, "-std=gnu++20", "-E", "-P", "-x", "c++", "std.h")
		words = append(words, regexp.MustCompile(`\b[a-z][a-z0-9_]*\b`).FindAllString(text, -1)...)
		// Macros are expanded away above.
		text = output(t, dir, compiler, "-std=gnu++20", "-E", "-dM", "-x", "c++", "std.h")
		for _, m := range regexp.MustCompile(`(?m)^#define ([a-z][a-z0-9_]*) `).FindAllStringSubmatch(text, -1) {
			words = append(words, m[1])
		}
	}
	slices.Sort(words)
	cpp, ok := emit.Lookup("cpp")
	if !ok {
		t.Fatal("no cpp emitter")
	}
	probe := `#include "std.h"` + "\n"
	namespace := regexp.MustCompile(`(?m)^namespace (\w+) \{$`)
	for _, word := range slices.Compact(words) {
		files, err := cpp.Emit(halve(word))
		if err != nil {
			continue
		}
		probe += "namespace " + namespace.FindStringSubmatch(files[word+"/a.h"])[1] + " {}\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "probe.cc"), []byte(probe), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, compiler := range []string{"g++", "clang++"} {
		output(t, dir, compiler, "-std=gnu++20", "-Wall", "-Werror", "-fsyntax-only", "probe.cc")
	}
}

func TestPythonRejectsEveryStandardModule(t *testing.T) {
	requireTools(t, "python3")
	names := output(t, t.TempDir(), "python3", "-c",
		"import sys; print(*(n for n in getattr(sys, 'stdlib_module_names', ()) if n[0] != '_'))")
	python, ok := emit.Lookup("python")
	if !ok {
		t.Fatal("no python emitter")
	}
	for _, name := range strings.Fields(names) {
		if _, err := python.Emit(halve(name)); err == nil {
			t.Errorf("package %s is accepted", name)
		}
	}
}

func TestCSharpPackagesThatHideFrameworkTypesCompile(t *testing.T) {
	requireTools(t, "dotnet")
	csharp, ok := emit.Lookup("csharp")
	if !ok {
		t.Fatal("no csharp emitter")
	}
	for name, source := range map[string]string{
		"regex": `package regex.v1
function x(a: string) -> bool { a.matches("^x*$") }`,
		"cancellation_token": `package cancellation_token.v1
host Echo { function echo(a: string) -> string }
function x(a: string) -> string { echo(a) }`,
		"host_reads": `package host_reads.v1
host Echo { function echo(a: string, b: bytes) -> string }
function x(a: list<string>, b: list<bytes>) -> string {
  echo(reduce(a, s, acc, '', acc + (size(acc) > 3 && !acc.endsWith(s) ? ',' : '') + s),
    reduce(b, s, acc, b'', size(acc) > 3 && acc != s ? acc + s + acc + s : acc + s))
}`,
		"host_search": `package host_search.v1
host Echo { function echo(a: string) -> string }
function occurrences(a: list<string>) -> string {
  echo(reduce(a, s, acc, '', acc.contains(s) || acc.contains('a') || acc.matches('^a*$') ||
    size(acc.split(',')) > 2 || size(acc.strip('a')) > 2 || acc.lowerAscii() == s ? acc + ',' : acc + s))
}
function text_search(a: list<string>) -> string { occurrences(a) }
function margins(a: list<string>) -> string { occurrences(a) }
function pattern_run(a: list<string>) -> string { occurrences(a) }`,
		"joined_types": `package joined_types.v1
struct Array { name: string }
struct Math { name: string }
struct StringComparison { name: string }
function x(a: list<string>, b: list<bytes>, m: Array, n: Math, o: StringComparison) -> string {
  reduce(a, s, acc, '', cel.bind(t, acc + s, t == s || t.endsWith(s) || t.contains('a') || t < s ? acc + m.name : t + n.name + o.name))
}
function y(a: list<bytes>, m: Array, n: Math) -> bytes {
  reduce(a, s, acc, b'', cel.bind(t, acc + s, t == s || t < s ? acc : t))
}`,
		"helper_types": `package helper_types.v1
struct Occurrences { name: string }
struct Margins { name: string }
struct TextSearch { name: string }
struct PatternRun { name: string }
function x(a: list<string>, m: Occurrences, n: Margins, t: TextSearch, p: PatternRun) -> string {
  reduce(a, s, acc, '', acc.contains(s) || acc.contains('a') || acc.matches('^a*$') ||
    size(acc.strip('a')) > 2 ? acc + m.name + n.name : acc + t.name + p.name)
}`,
		"host_loops": `package host_loops.v1
host Echo { function echo(a: string, b: bytes) -> string }
function x(a: list<string>, b: list<bytes>) -> string {
  echo(reduce(a, s, acc, '', reduce(a, t, inner, acc, inner + s + t)),
    reduce(b, s, acc, b'', (s == b'' ? acc : acc + s) + b';'))
}`,
		"string_builder": `package string_builder.v1
function x(a: list<string>) -> string { reduce(a, s, acc, '', acc + s) }`,
		"declared_types": `syntax = "proto3";
package declared_types.v1;
import "polymorph/v1/function.proto";
service Array {
  rpc One(Req) returns (Res) { option (polymorph.v1.function) = {body: "n"}; }
}
service Other {
  rpc Keys(Req) returns (Res) { option (polymorph.v1.function) = {body: "size(m.map(k, k)) + size(list(set(s))) + n"}; }
  rpc Copy(Req) returns (Copied) { option (polymorph.v1.function) = {body: "m"}; }
}
message Req { int64 n = 1; map<int64, int64> m = 2; repeated string s = 3; SortedDictionary d = 4; Comparer c = 5; IComparer i = 6; }
message Res { int64 n = 1; }
message Copied { map<int64, int64> n = 1; }
message SortedDictionary { int64 n = 1; }
message Comparer { int64 n = 1; }
message IComparer { int64 n = 1; }`,
		"stream_names": `package stream_names.v1
const ITEMS = 5
function capped(a: list<int64>) -> stream<int64> {
  require size(a) > 0
  a.map(x, x + ITEMS)
}`,
		"array_buffer_writer": `package array_buffer_writer.v1
function x(a: list<bytes>) -> bytes { reduce(a, s, acc, b'', acc + s) }`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.poly")
			if strings.HasPrefix(source, "syntax") {
				path = filepath.Join(dir, "a.proto")
			}
			if err := os.WriteFile(path, []byte(source+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			loaded, err := load.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			file, err := lower.File(loaded)
			if err != nil {
				t.Fatal(err)
			}
			files, err := csharp.Emit(file)
			if err != nil {
				t.Fatal(err)
			}
			files["a.csproj"] = strings.Replace(csharpProject, "Exe", "Library", 1)
			files["NuGet.config"] = "<configuration><packageSources><clear /></packageSources></configuration>\n"
			for file, content := range files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			output(t, dir, "dotnet", "build", "-warnaserror", "-nodeReuse:false", "-p:UseSharedCompilation=false")
		})
	}
}

// A hex digit after an escaped NUL must stay separate.
func TestCSharpDriverKeepsMessagesExact(t *testing.T) {
	requireTools(t, "dotnet")
	path := filepath.Join(t.TempDir(), "a.poly")
	source := `package a.v1
function x(a: string) -> string {
  require a != "", "x\u00001"
  a
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Check(path, csharpRunner{}, 1, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, mismatch := range result.Mismatches {
		t.Error(mismatch)
	}
}
