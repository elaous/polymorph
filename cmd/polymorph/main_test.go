package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsUnknownExtension(t *testing.T) {
	err := run([]string{"eval", "setup.ts"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), ".polymorph") {
		t.Fatalf("got %v", err)
	}
}

func TestRunReportsFileAndPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.polymorph")
	if err := os.WriteFile(path, []byte("project \"p\"\nlet x = nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"eval", path}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "bad.polymorph:2:9: nope is not defined") {
		t.Fatalf("got %v", err)
	}
}

func TestRunEvaluatesTheExample(t *testing.T) {
	if err := run([]string{"eval", "../../examples/shop.polymorph"}, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAgainstTheCloudgearSchema(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.polymorph")
	bad := filepath.Join(dir, "bad.polymorph")
	if err := os.WriteFile(good, []byte("project \"p\"\ncache c {\n  provider = \"aws\"\n  size = \"small\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("project \"p\"\ncache c {\n  size = \"huge\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", good}, &out); err != nil {
		t.Fatalf("good file: %v\n%s", err, out.String())
	}
	out.Reset()
	err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", bad}, &out)
	if err == nil || !strings.Contains(err.Error(), "2 problem(s)") {
		t.Fatalf("got %v\n%s", err, out.String())
	}
	for _, want := range []string{"bad.polymorph:3:3: cache c: size must be one of micro, small, medium", "bad.polymorph:2:1: cache c: provider is required"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}

func TestTheExampleMatchesTheSchema(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

func TestCheckArguments(t *testing.T) {
	for _, args := range [][]string{
		{"check"},
		{"check", "x.polymorph"},
		{"check", "--schema"},
		{"check", "--schema", "s.binpb"},
		{"check", "--schema", "s.binpb", "a.polymorph", "b.polymorph"},
		{"check", "--schema", "s.binpb", "--package"},
	} {
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v: got %v", args, err)
		}
	}
	var out bytes.Buffer
	args := []string{"check", "--package", "nothing", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}
	if err := run(args, &out); err == nil || !strings.Contains(err.Error(), "no resource kinds") {
		t.Errorf("a package without kinds must fail, got %v", err)
	}
}

func TestParamsAndEnvOnTheCommandLine(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"eval", "-p", "stage=prod", "../../examples/shop.polymorph"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"size": "medium"`, `"$template"`, `"name": "ENV_DOMAIN"`, `"default": "example.com"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in\n%s", want, out.String())
		}
	}
	for _, args := range [][]string{
		{"eval", "-p", "stage", "../../examples/shop.polymorph"},
		{"eval", "-p"},
		{"eval", "--schema", "x", "../../examples/shop.polymorph"},
		{"eval", "-x", "y", "../../examples/shop.polymorph"},
	} {
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v: got %v", args, err)
		}
	}
	if err := run([]string{"eval", "-p", "nope=1", "../../examples/shop.polymorph"}, io.Discard); err == nil || !strings.Contains(err.Error(), "no param named nope") {
		t.Errorf("got %v", err)
	}
}

func TestTheTranquiloExampleEvaluates(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"eval", "../../examples/tranquilo.polymorph"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name": "web_cert"`, `"name": "cdn_bucket"`, `"name": "api_cdn"`, `"$env": "ENV_DOMAIN"`, `"cron": "27 7 1 * *"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestTheTranquiloExamplePassesCheck(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", "../../examples/tranquilo.polymorph"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "13 resource(s) match the schema") {
		t.Errorf("got %q", out.String())
	}
}

func TestCheckReportsCdnAndFunctionRouterProblems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cdn.polymorph")
	src := `project "p"
dns d {
  provider = "gandi"
  domain = "x.test"
}
blob_store b {
  provider = "aws"
  bucket = "b"
}
function_router r {
  provider = "aws"
  routes = [{ method: "GET", handler: "./h.ts", secrets: [{ store: d, path: "/app", names: ["A"] }], response: "writer" }]
}
cdn c1 {
  provider = "aws"
  bucket = b
}
cdn c2 {
  provider = "aws"
  cert = d
  router = r
}
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", path}, &out)
	if err == nil || !strings.Contains(err.Error(), "problem(s)") {
		t.Fatalf("got %v\n%s", err, out.String())
	}
	if !strings.Contains(err.Error(), "5 problem(s)") {
		t.Errorf("got %v", err)
	}
	for _, want := range []string{
		"cdn c1: cert is required",
		`cdn c2: cert refers to "d", a dns, but it must be a cert`,
		"function_router r: routes[0].path is required",
		`function_router r: routes[0].secrets[0].store refers to "d", a dns, but it must be a secret_store`,
		`function_router r: routes[0].response must be one of helper, vercel, not "writer"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}

func TestCheckReportsMissingRequiredFieldsOfTheCloudgearSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.polymorph")
	src := "project \"p\"\nsecret_store s { provider = \"aws\" }\ndns d { provider = \"gandi\" }\ncert c { provider = \"aws\" }\ndns t {\n  provider = \"gandi\"\n  domain = \"x.test\"\n  token = { store: s }\n}\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", path}, &out)
	if err == nil || !strings.Contains(err.Error(), "4 problem(s)") {
		t.Fatalf("got %v\n%s", err, out.String())
	}
	for _, want := range []string{"dns d: domain is required", "cert c: dns is required", "dns t: token.path is required", "dns t: token.secret is required"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}

func TestGenTsWritesTheSetupToStandardOutputOrAFile(t *testing.T) {
	args := []string{"gen", "ts", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}
	var out bytes.Buffer
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"// Generated by polymorph from shop.polymorph", `new Cache("aws", "sessions"`, "process.env.ENV_DOMAIN"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	file := filepath.Join(t.TempDir(), "setup.ts")
	var quiet bytes.Buffer
	if err := run(append([]string{"gen", "ts", "--out", file}, args[2:]...), &quiet); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(file)
	if err != nil || string(written) != out.String() || quiet.Len() != 0 {
		t.Errorf("the file differs from standard output: %v", err)
	}
}

func TestGenTsWritesNothingWhenTheSchemaFindsProblems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.polymorph")
	if err := os.WriteFile(path, []byte("project \"p\"\ncert c {\n  provider = \"aws\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "setup.ts")
	var out bytes.Buffer
	err := run([]string{"gen", "ts", "--schema", "../../testdata/cloudgear.binpb", "--out", file, path}, &out)
	if err == nil || !strings.Contains(err.Error(), "1 problem(s)") || !strings.Contains(err.Error(), "nothing generated") {
		t.Fatalf("got %v", err)
	}
	if _, statErr := os.Stat(file); statErr == nil {
		t.Error("a file was written")
	}
}

func TestGenNeedsTheLanguageAndASchema(t *testing.T) {
	for _, args := range [][]string{
		{"gen"},
		{"gen", "rb", "--schema", "x", "../../examples/shop.polymorph"},
		{"gen", "ts", "../../examples/shop.polymorph"},
		{"gen", "ts", "--schema"},
	} {
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}

func TestGenTsNeverOverwritesItsSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "z.polymorph")
	original := "project \"p\"\ncache c {\n  provider = \"aws\"\n}\n"
	if err := os.WriteFile(source, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.polymorph")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{source, link, filepath.Join(dir, ".", "z.polymorph")} {
		err := run([]string{"gen", "ts", "--schema", "../../testdata/cloudgear.binpb", "--out", out, source}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "is the source file") {
			t.Errorf("--out %s: got %v", out, err)
		}
	}
	if got, _ := os.ReadFile(source); string(got) != original {
		t.Errorf("the source changed: %q", got)
	}
}

func TestGenTsReplacesAnExistingOutputWholly(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "setup.ts")
	if err := os.WriteFile(out, []byte(strings.Repeat("old\n", 5000)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"gen", "ts", "--schema", "../../testdata/cloudgear.binpb", "--out", out, "../../examples/shop.polymorph"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	if strings.Contains(string(got), "old\n") || !strings.HasPrefix(string(got), "// Generated by polymorph") {
		t.Errorf("the file was not replaced: %.80q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("a temporary file was left: %v", entries)
	}
}

func TestGenGoWritesAPackageToStandardOutputOrAFile(t *testing.T) {
	args := []string{"gen", "go", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}
	var out bytes.Buffer
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"// Code generated by polymorph from shop.polymorph; DO NOT EDIT.", "package setup\n", "func Load() (*Setup, error)", `l.envOr("ENV_DOMAIN", "example.com")`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	file := filepath.Join(t.TempDir(), "setup.go")
	if err := run(append([]string{"gen", "go", "--go-package", "shopsetup", "--out", file}, args[2:]...), io.Discard); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(written), "package shopsetup\n") {
		t.Errorf("the file was not written with the package name: %v", err)
	}
}

func TestGenGoRefusesABadPackageNameAndAUsageMistake(t *testing.T) {
	args := []string{"gen", "go", "--schema", "../../testdata/cloudgear.binpb", "--go-package", "not-valid", "../../examples/shop.polymorph"}
	if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "not a usable Go package name") {
		t.Errorf("got %v", err)
	}
	if err := run([]string{"gen", "ts", "--go-package", "x", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Errorf("--go-package must be a usage error for ts: got %v", err)
	}
}

func TestGenPyWritesAModuleToStandardOutputOrAFile(t *testing.T) {
	args := []string{"gen", "py", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}
	var out bytes.Buffer
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Code generated by polymorph from shop.polymorph; DO NOT EDIT.", "def load() -> Setup:", `env.get_or("ENV_DOMAIN", "example.com")`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	file := filepath.Join(t.TempDir(), "setup.py")
	if err := run(append([]string{"gen", "py", "--out", file}, args[2:]...), io.Discard); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(file)
	if err != nil || string(written) != out.String() {
		t.Errorf("the file differs from the standard output: %v", err)
	}
}

func TestGenPyRejectsOtherLanguageFlagsAndItsSource(t *testing.T) {
	args := []string{"gen", "py", "--go-package", "x", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}
	if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Errorf("--go-package must be a usage error for py: got %v", err)
	}
	source := filepath.Join(t.TempDir(), "z.polymorph")
	if err := os.WriteFile(source, []byte("project \"p\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"gen", "py", "--schema", "../../testdata/cloudgear.binpb", "--out", source, source}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "is the source file") {
		t.Errorf("got %v", err)
	}
}

func TestGenGoNeverOverwritesItsSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "z.polymorph")
	if err := os.WriteFile(source, []byte("project \"p\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"gen", "go", "--schema", "../../testdata/cloudgear.binpb", "--out", source, source}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "is the source file") {
		t.Errorf("got %v", err)
	}
}

func TestGenCreatesTheDirectoryOfTheOutputFile(t *testing.T) {
	for _, lang := range []string{"ts", "go", "py"} {
		out := filepath.Join(t.TempDir(), "deep", "er", "setup."+lang)
		if err := run([]string{"gen", lang, "--schema", "../../testdata/cloudgear.binpb", "--out", out, "../../examples/shop.polymorph"}, io.Discard); err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if _, err := os.Stat(out); err != nil {
			t.Errorf("%s: %v", lang, err)
		}
	}
}

func TestGenGoRefusesPackageNamesThatDoNotBuild(t *testing.T) {
	for _, name := range []string{"_", "main"} {
		err := run([]string{"gen", "go", "--go-package", name, "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "not a usable Go package name") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestEvalAndGenUseCel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cel.polymorph")
	src := "project \"p\"\nparam stage = \"prod\"\nlet regions = [\"eu-west-1\", \"us-east-1\", \"eu-central-1\"]\nif cel(\"stage == 'prod' && regions.filter(r, r.startsWith('eu')).size() >= 2\") {\n  cache sessions {\n    provider = \"aws\"\n    size = \"medium\"\n  }\n}\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{"prod": `"size": "medium"`, "dev": `"resources": []`} {
		var out bytes.Buffer
		argv := []string{"eval", "-p", "stage=" + args, path}
		if err := run(argv, &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("stage %s: missing %s in %s", args, want, out.String())
		}
	}
	var code bytes.Buffer
	if err := run([]string{"gen", "ts", "--schema", "../../testdata/cloudgear.binpb", path}, &code); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code.String(), `new Cache("aws", "sessions", { size: "medium" })`) {
		t.Errorf("got %s", code.String())
	}
}
