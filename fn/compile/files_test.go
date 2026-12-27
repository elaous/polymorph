package compile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const header = "syntax = \"proto3\";\npackage demo.aws.v1;\nimport \"polymorph/v1/function.proto\";\n"

func write(t *testing.T, dir, name, source string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func service(name, method string) string {
	return "service " + name + " { rpc " + method + "(" + name + "Text) returns (" + name + "Text) " +
		"{ option (polymorph.v1.function) = { body: \"text\" }; } }\nmessage " + name + "Text { string text = 1; }\n"
}

func TestFilesOfOnePackageShareAnOutput(t *testing.T) {
	dir := t.TempDir()
	one := write(t, dir, "one.proto", header+service("One", "First"))
	two := write(t, dir, "two.proto", header+service("Two", "Second"))
	got, err := Files([]string{two, one}, "go", "python", "typescript")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name, source := range got {
		names = append(names, name)
		if !strings.Contains(source, "from one.proto, two.proto") {
			t.Errorf("%s: marker does not list both files", name)
		}
	}
	slices.Sort(names)
	want := []string{"go/demoawsv1/aws.go", "python/demo_aws_v1/aws.py", "typescript/aws.ts"}
	if !slices.Equal(names, want) {
		t.Fatalf("got %v, want %v", names, want)
	}
}

func TestFilesThatCannotBeJoined(t *testing.T) {
	dir := t.TempDir()
	one := write(t, dir, "one.proto", header+service("One", "First"))
	other := write(t, dir, "other.proto", strings.Replace(header, "aws", "gcp", 1)+service("Two", "Second"))
	clash := write(t, dir, "clash.proto", header+service("One", "Second"))
	elsewhere := write(t, t.TempDir(), "two.proto", header+service("Two", "Second"))
	for _, c := range []struct{ second, want string }{
		{other, "must share one package"},
		{clash, "already defined"},
		{write(t, dir, "again.proto", header+service("Three", "First")), "already declared in one.proto"},
		{elsewhere, "must share one directory"},
		{one, "named twice"},
	} {
		if _, err := Files([]string{one, c.second}, "go"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", filepath.Base(c.second), err, c.want)
		}
	}
}
