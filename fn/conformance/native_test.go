package conformance_test

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/compile"
	"github.com/elaous/polymorph/fn/conformance"
)

const nativeOutput = `a 2
hi
no object b
a key is required
k x y
`

const goNativeDriver = `package main

import (
	"context"
	"fmt"
	"strings"

	"driver/blobv1"
)

func main() {
	ctx := context.Background()
	store := blobv1.NewBlobStoreNative(map[string][]byte{})
	item, err := blobv1.Upload(ctx, store, "a", []byte("hi"))
	if err != nil {
		panic(err)
	}
	fmt.Println(item.Key, item.Size)
	body, err := blobv1.Read(ctx, store, "a")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(body))
	_, err = blobv1.Read(ctx, store, "b")
	fmt.Println(err)
	_, err = blobv1.Upload(ctx, store, "", nil)
	fmt.Println(err)
	labels, err := blobv1.Label(ctx, blobv1.NewLabelNative(), "k", []string{"x", "y"})
	if err != nil {
		panic(err)
	}
	fmt.Println(strings.Join(labels, " "))
}
`

const typescriptNativeDriver = `import { label, read, upload } from "./blob.js";
import { BlobStoreNative, LabelNative } from "./blob_native.js";

declare const console: { log(...values: unknown[]): void };

const store = new BlobStoreNative(new Map<string, Uint8Array>());
const item = await upload(store, "a", new TextEncoder().encode("hi"));
console.log(item.key, String(item.size));
console.log(new TextDecoder().decode(await read(store, "a")));
for (const call of [() => read(store, "b"), () => upload(store, "", new Uint8Array())]) {
  try {
    await call();
  } catch (error) {
    console.log((error as Error).message);
  }
}
console.log((await label(new LabelNative(), "k", ["x", "y"])).join(" "));
`

const pythonNativeDriver = `from blob_v1.blob import label, read, upload
from blob_v1.blob_native import BlobStoreNative, LabelNative

store = BlobStoreNative({})
item = upload(store, "a", b"hi")
print(item.key, item.size)
print(read(store, "a").decode())
for call in (lambda: read(store, "b"), lambda: upload(store, "", b"")):
    try:
        call()
    except (LookupError, ValueError) as error:
        print(error.args[0])
print(*label(LabelNative(), "k", ["x", "y"]))
`

func TestNativeHosts(t *testing.T) {
	sources, err := compile.File("testdata/native/blob.poly", "go", "typescript", "python")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, sources)
	for _, c := range []struct {
		language string
		files    map[string]string
		commands [][]string
	}{
		{"go", map[string]string{"go.mod": "module driver\n\ngo 1.21\n", "main.go": goNativeDriver},
			[][]string{{"go", "vet", "./..."}, {"go", "run", "."}}},
		{"typescript", map[string]string{"package.json": `{"type": "module"}`, "driver.ts": typescriptNativeDriver},
			[][]string{{"tsc", "--strict", "--noUncheckedIndexedAccess", "--noUnusedLocals", "--target", "es2022",
				"--module", "nodenext", "--lib", "es2022,dom", "--outDir", "out", "driver.ts"}, {"node", "out/driver.js"}}},
		{"python", map[string]string{"main.py": pythonNativeDriver}, [][]string{{"python3", "main.py"}}},
	} {
		t.Run(c.language, func(t *testing.T) {
			if _, err := exec.LookPath(c.commands[0][0]); err != nil {
				if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
					t.Fatal(err)
				}
				t.Skip(err)
			}
			files := c.files
			for name, source := range sources {
				if rest, ok := strings.CutPrefix(name, c.language+"/"); ok {
					files[rest] = source
				}
			}
			dir := t.TempDir()
			for name, content := range files {
				target := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var out []byte
			for _, command := range c.commands {
				cmd := exec.Command(command[0], command[1:]...)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
				if out, err = cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", strings.Join(command, " "), err, out)
				}
			}
			if string(out) != nativeOutput {
				t.Errorf("got:\n%s\nwant:\n%s", out, nativeOutput)
			}
		})
	}
}

// golden compares the host implementations with the files beside the source.
func golden(t *testing.T, sources map[string]string) {
	t.Helper()
	found := 0
	for name, source := range sources {
		if !strings.Contains(path.Base(name), "_native.") {
			continue
		}
		found++
		file := filepath.Join("testdata/native", path.Base(name))
		if os.Getenv("UPDATE_GOLDEN") == "1" {
			if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != source {
			t.Errorf("%s differs:\n%s", file, source)
		}
	}
	if found != 3 {
		t.Errorf("%d host implementations", found)
	}
}

// Blocks in functions must answer as their CEL bodies do in cel-go.
func TestNativeFunctionBlocksMatchCEL(t *testing.T) {
	for _, runner := range conformance.Runners() {
		if !slices.Contains([]string{"go", "python", "typescript"}, runner.Language()) {
			continue
		}
		t.Run(runner.Language(), func(t *testing.T) {
			for _, tool := range runner.Tools() {
				if _, err := exec.LookPath(tool); err != nil {
					if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
						t.Fatalf("%s is required: %v", tool, err)
					}
					t.Skipf("%s is not on the path", tool)
				}
			}
			result, err := conformance.Check("testdata/native/text.poly", runner, 1, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for i, m := range result.Mismatches {
				if i == 10 {
					break
				}
				t.Error(m)
			}
			for name, succeeded := range result.Succeeded {
				if succeeded == 0 {
					t.Errorf("no input of %s succeeded", name)
				}
			}
		})
	}
}
