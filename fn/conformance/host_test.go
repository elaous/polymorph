package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

const goHostDriver = `package main

import (
	"context"
	"fmt"

	events "driver/eventsv1"
)

type host struct{}

func (host) PutEvent(_ context.Context, bus, detail string) (string, error) {
	if bus == "bad" {
		return "", fmt.Errorf("refused")
	}
	return "id:" + bus + ":" + detail, nil
}

func (host) Count(_ context.Context, first int64, rest []int64) (int64, error) {
	for _, v := range rest {
		first += v
	}
	return first, nil
}

func show(v any, err error) {
	if err != nil {
		fmt.Println("fail", err)
		return
	}
	fmt.Println("ok", v)
}

func main() {
	ctx := context.Background()
	show(events.Publish(ctx, host{}, "b", "d"))
	show(events.Publish(ctx, host{}, "b", "much too long a detail"))
	show(events.Publish(ctx, host{}, "bad", "d"))
	show(events.Route(ctx, host{}, true, "d"))
	show(events.Route(ctx, host{}, false, "d"))
	show(events.Relay(ctx, host{}, false, "b/d"))
	show(events.Relay(ctx, host{}, false, "bad/d"))
	show(events.Relay(ctx, host{}, false, "b/much too long a detail"))
	show(events.Relay(ctx, host{}, true, "d"))
	show(events.Relay(ctx, host{}, false, ""))
	show(events.Sum(ctx, host{}, 5, 1, []int64{1, 2}))
	show(events.Sum(ctx, host{}, 0, 9223372036854775807, []int64{1}))
}
`

const pythonHostDriver = `from events_v1.events import publish, relay, route, sum_


class Host:
    def put_event(self, bus, detail):
        if bus == "bad":
            raise ValueError("refused")
        return f"id:{bus}:{detail}"

    def count(self, first, rest):
        return first + sum(rest)


def show(call):
    try:
        print("ok", call())
    except (ValueError, ArithmeticError) as error:
        print("fail", error)


show(lambda: publish(Host(), "b", "d"))
show(lambda: publish(Host(), "b", "much too long a detail"))
show(lambda: publish(Host(), "bad", "d"))
show(lambda: route(Host(), True, "d"))
show(lambda: route(Host(), False, "d"))
show(lambda: relay(Host(), False, "b/d"))
show(lambda: relay(Host(), False, "bad/d"))
show(lambda: relay(Host(), False, "b/much too long a detail"))
show(lambda: relay(Host(), True, "d"))
show(lambda: relay(Host(), False, ""))
show(lambda: sum_(Host(), 5, 1, [1, 2]))
show(lambda: sum_(Host(), 0, 9223372036854775807, [1]))
`

const typescriptHostDriver = `import { publish, relay, route, sum, type EventBusHost } from "./events.js";

const host: EventBusHost = {
  async putEvent(bus, detail) {
    if (bus === "bad") throw new Error("refused");
    return ` + "`id:${bus}:${detail}`" + `;
  },
  async count(first, rest) {
    return Array.from(rest).reduce((total, v) => total + v, first);
  },
};

async function show(call: () => Promise<unknown>): Promise<void> {
  try {
    console.log("ok", String(await call()));
  } catch (error) {
    console.log("fail", (error as Error).message);
  }
}

await show(() => publish(host, "b", "d"));
await show(() => publish(host, "b", "much too long a detail"));
await show(() => publish(host, "bad", "d"));
await show(() => route(host, true, "d"));
await show(() => route(host, false, "d"));
await show(() => relay(host, false, "b/d"));
await show(() => relay(host, false, "bad/d"));
await show(() => relay(host, false, "b/much too long a detail"));
await show(() => relay(host, true, "d"));
await show(() => relay(host, false, ""));
await show(() => sum(host, 5n, 1n, [1n, 2n]));
await show(() => sum(host, 0n, 9223372036854775807n, [1n]));
`

const hostOutput = `ok id:b:d
fail the detail is too large
fail refused
ok dropped
ok id:default:d
ok id:b:b/d
fail refused
fail the detail is too large
ok dropped d
fail nothing to relay
ok 25
fail division by zero
`

func TestHostCalls(t *testing.T) {
	loaded, err := load.Load("../../testdata/host/events.proto")
	if err != nil {
		t.Fatal(err)
	}
	file, err := lower.File(loaded)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		language string
		files    map[string]string
		commands [][]string
	}{
		{"go", map[string]string{"go.mod": "module driver\n\ngo 1.21\n", "main.go": goHostDriver}, [][]string{{"go", "vet", "./..."}, {"go", "run", "."}}},
		{"python", map[string]string{"main.py": pythonHostDriver}, [][]string{{"python3", "main.py"}}},
		{"typescript", map[string]string{"package.json": `{"type": "module"}`, "driver.ts": typescriptHostDriver},
			[][]string{{"tsc", "--strict", "--noUncheckedIndexedAccess", "--target", "es2022", "--module", "nodenext", "--lib", "es2022,dom", "--outDir", "out", "driver.ts", "events.ts"}, {"node", "out/driver.js"}}},
	} {
		t.Run(c.language, func(t *testing.T) {
			for _, command := range c.commands {
				if command[0] == "go" || command[0] == "python3" || command[0] == "tsc" {
					if _, err := exec.LookPath(command[0]); err != nil {
						if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
							t.Fatalf("%s is required: %v", command[0], err)
						}
						t.Skipf("%s is not on the path", command[0])
					}
				}
			}
			emitter, ok := emit.Lookup(c.language)
			if !ok {
				t.Fatal("no emitter")
			}
			generated, err := emitter.Emit(file)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			for _, files := range []map[string]string{c.files, generated} {
				for name, content := range files {
					path := filepath.Join(dir, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			var out string
			for _, command := range c.commands {
				cmd := exec.Command(command[0], command[1:]...)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
				data, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v\n%s", strings.Join(command, " "), err, data)
				}
				out = string(data)
			}
			if out != hostOutput {
				t.Errorf("got:\n%s\nwant:\n%s", out, hostOutput)
			}
		})
	}
}

func TestRestrictedFilesAreRejectedElsewhere(t *testing.T) {
	for path, want := range map[string]string{
		"../../testdata/host/events.proto":     "host methods",
		"../../testdata/strings/strings.proto": "string concatenation, startsWith",
		"../../testdata/strings/calls.proto":   "message_cel, string concatenation",
	} {
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := lower.File(loaded)
		if err != nil {
			t.Fatal(err)
		}
		for _, language := range []string{"rust", "cpp", "csharp"} {
			emitter, ok := emit.Lookup(language)
			if !ok {
				t.Fatal("no emitter for " + language)
			}
			if _, err := emitter.Emit(file); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s %s: got %v", path, language, err)
			}
		}
	}
}
