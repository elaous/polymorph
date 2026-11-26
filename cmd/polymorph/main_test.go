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

// The tranquilo example is checked kind by kind as the schema gains them.
func TestTranquiloExampleHasNoProblemsInKindsTheSchemaCovers(t *testing.T) {
	var out bytes.Buffer
	err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", "../../examples/tranquilo.polymorph"}, &out)
	if err == nil {
		return
	}
	for _, line := range strings.Split(out.String(), "\n") {
		for _, covered := range []string{`: dns `, `: cert `, `kind "dns"`, `kind "cert"`} {
			if strings.Contains(line, covered) {
				t.Errorf("a covered kind has a problem: %s", line)
			}
		}
	}
}
