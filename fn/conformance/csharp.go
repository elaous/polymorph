package conformance

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/emit/csharp"
	"github.com/elaous/polymorph/fn/ir"
)

func init() { Register(csharpRunner{}) }

//go:embed driver.cs.txt
var csharpDriver string

const csharpProject = `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net8.0</TargetFramework>
    <Nullable>enable</Nullable>
    <ImplicitUsings>disable</ImplicitUsings>
    <UseAppHost>false</UseAppHost>
    <InvariantGlobalization>true</InvariantGlobalization>
    <GenerateDocumentationFile>true</GenerateDocumentationFile>
    <NoWarn>CS1591</NoWarn>
  </PropertyGroup>
</Project>
`

type csharpRunner struct{}

func (csharpRunner) Language() string { return "csharp" }

func (csharpRunner) Tools() []string { return []string{"dotnet"} }

func (csharpRunner) Program(f *ir.File, generated map[string]string) (Program, error) {
	files := map[string]string{
		"driver.csproj": csharpProject,
		// No package is needed, so restore stays offline.
		"NuGet.config":         "<configuration><packageSources><clear /></packageSources></configuration>\n",
		"PolymorphDriver.cs":   csharpDriver,
		"PolymorphDispatch.cs": csharpCalls(f),
	}
	for name, content := range generated {
		files[name] = content
	}
	return Program{
		Files: files,
		Build: [][]string{{"dotnet", "build", "-warnaserror", "-c", "Release", "-o", "out",
			"-nodeReuse:false", "-p:UseSharedCompilation=false"}},
		Run: []string{"dotnet", "out/driver.dll"},
		Env: []string{"DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1"},
	}, nil
}

var csharpReaders = map[ir.Kind]string{
	ir.Bool: "ReadBool", ir.Int8: "ReadSByte", ir.Int16: "ReadInt16", ir.Int32: "ReadInt32",
	ir.Int64: "ReadInt64", ir.Uint8: "ReadByte", ir.Uint16: "ReadUInt16", ir.Uint32: "ReadUInt32",
	ir.Uint64: "ReadUInt64", ir.Float32: "ReadSingle", ir.Float64: "ReadDouble", ir.String: "ReadString",
}

var csharpKeys = map[ir.Kind]string{
	ir.Int8: "sbyte", ir.Int16: "short", ir.Int32: "int", ir.Int64: "long",
	ir.Uint8: "byte", ir.Uint16: "ushort", ir.Uint32: "uint", ir.Uint64: "ulong", ir.String: "string",
}

func csharpOrder(k ir.Kind) string {
	if k == ir.String {
		return "CompareUtf8"
	}
	return "Comparer<" + csharpKeys[k] + ">.Default.Compare"
}

// computes reports whether fn may fail with a computed message.
func computes(fn *ir.Function) bool {
	return emit.ComputesMessage(fn.All()) || slices.ContainsFunc(emit.Calls(fn.All()), computes)
}

// csharpCalls decodes, calls and encodes each function with static types.
func csharpCalls(f *ir.File) string {
	names := csharp.NamesOf(f)
	var read func(t ir.Type) string
	read = func(t ir.Type) string {
		switch t.Kind {
		case ir.Bytes:
			return "ReadList(ReadByte)"
		case ir.List:
			return "ReadList(() => " + read(*t.Elem) + ")"
		case ir.Set:
			return "ReadSet(() => " + read(*t.Elem) + ")"
		case ir.Map:
			return "ReadMap(() => " + read(*t.Key) + ", () => " + read(*t.Elem) + ")"
		case ir.Record:
			var fields []string
			for _, field := range t.Message.Fields {
				value := read(field.Type)
				if field.Optional {
					value = "ReadBool() ? " + value + " : null"
				}
				fields = append(fields, value)
			}
			return "new " + names.Types[t.Message] + "(" + strings.Join(fields, ", ") + ")"
		}
		return csharpReaders[t.Kind] + "()"
	}
	sets := 0
	var write func(t ir.Type, value string, depth int) string
	write = func(t ir.Type, value string, depth int) string {
		switch t.Kind {
		case ir.Bytes:
			return "WriteList(" + value + ", x => Write(x));"
		case ir.List:
			item := "x" + strconv.Itoa(depth)
			return "WriteList(" + value + ", " + item + " => { " + write(*t.Elem, item, depth+1) + " });"
		case ir.Set:
			item := "x" + strconv.Itoa(depth)
			return "WriteSet(" + value + ", " + csharpOrder(t.Elem.Kind) + ", " + item + " => { " +
				write(*t.Elem, item, depth+1) + " });"
		case ir.Map:
			key, item := "k"+strconv.Itoa(depth), "v"+strconv.Itoa(depth)
			return "WriteMap(" + value + ", " + csharpOrder(t.Key.Kind) + ", " + key + " => { " + write(*t.Key, key, depth+1) +
				" }, " + item + " => { " + write(*t.Elem, item, depth+1) + " });"
		case ir.Record:
			var fields []string
			for _, field := range t.Message.Fields {
				name := strings.TrimPrefix(names.Fields[field], "@")
				member := value + "." + name
				if !field.Optional {
					fields = append(fields, write(field.Type, member, depth))
					continue
				}
				set := "o" + strconv.Itoa(sets)
				sets++
				fields = append(fields, "if ("+member+" is { } "+set+") { Write(true); "+
					write(field.Type, set, depth)+" } else { Write(false); }")
			}
			return strings.Join(fields, " ")
		}
		return "Write(" + value + ");"
	}

	messages := map[string]bool{}
	var list []string
	message := func(s string) {
		if !messages[s] {
			messages[s] = true
			list = append(list, csharp.Quote(s))
		}
	}
	for k := ir.Overflow; k <= ir.InvalidUTF8; k++ {
		message(k.Message())
	}
	message(ir.KeyNotFound.Message())
	message(ir.DuplicateKey.Message())

	var out strings.Builder
	out.WriteString("internal static partial class PolymorphDriver\n{\n")
	out.WriteString("    private static void Call(int function)\n    {\n        switch (function)\n        {\n")
	public := 0
	var computed []string
	for i, fn := range f.Functions {
		ir.Walk(fn.All(), func(s ir.Stmt) {
			if fail, ok := s.(*ir.Fail); ok {
				message(fail.Message)
			}
		}, func(ir.Expr) {})
		if !Tested(fn) {
			continue
		}
		if computes(fn) {
			computed = append(computed, strconv.Itoa(public))
		}
		fmt.Fprintf(&out, "            case %d:\n            {\n", public)
		public++
		var args []string
		for j, p := range fn.Params {
			fmt.Fprintf(&out, "                var a%d = %s;\n", j, read(p.Type))
			args = append(args, "a"+strconv.Itoa(j))
		}
		if fn.Stream {
			fmt.Fprintf(&out, "                var most = ReadInt32();\n")
		}
		fmt.Fprintf(&out, "                var result = %s(%s);\n", names.Functions[i], strings.Join(args, ", "))
		if copies(fn) {
			for _, arg := range args {
				fmt.Fprintf(&out, "                Empty(%s);\n", arg)
			}
		}
		answer := write(fn.Result, "result", 0)
		if fn.Stream {
			answer = "WriteStream(result, most, x0 => { " + write(*fn.Result.Elem, "x0", 1) + " });"
		}
		fmt.Fprintf(&out, "                %s\n                break;\n            }\n", answer)
	}
	out.WriteString("        }\n    }\n\n")
	fmt.Fprintf(&out, "    private static readonly HashSet<string> Messages = [%s];\n", strings.Join(list, ", "))
	fmt.Fprintf(&out, "    private static readonly HashSet<int> Computed = [%s];\n}\n", strings.Join(computed, ", "))
	return "using System.Collections.Generic;\n\n" + out.String()
}
