package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/internal/testfiles"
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
	show(events.Tally(ctx, host{}, 5, 1, []int64{1, 2}))
	show(events.Tally(ctx, host{}, 0, 9223372036854775807, []int64{1}))
}
`

const pythonHostDriver = `from events_v1.events import publish, relay, route, tally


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
show(lambda: tally(Host(), 5, 1, [1, 2]))
show(lambda: tally(Host(), 0, 9223372036854775807, [1]))
`

const typescriptHostDriver = `import { publish, relay, route, tally, type EventBusHost } from "./events.js";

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
await show(() => tally(host, 5n, 1n, [1n, 2n]));
await show(() => tally(host, 0n, 9223372036854775807n, [1n]));
`

const rustHostDriver = `#[allow(dead_code)]
mod events;

use std::future::Future;
use std::sync::Arc;
use std::task::{Context, Poll, Wake, Waker};

struct Host;

enum Failure {
    Refused,
    Own(events::Error),
}

impl From<events::Error> for Failure {
    fn from(error: events::Error) -> Self {
        Failure::Own(error)
    }
}

impl events::EventBusHost for Host {
    type Error = Failure;

    async fn put_event(&self, bus: &str, detail: &str) -> Result<String, Failure> {
        if bus == "bad" {
            return Err(Failure::Refused);
        }
        Ok(format!("id:{bus}:{detail}"))
    }

    async fn count(&self, first: i64, rest: &[i64]) -> Result<i64, Failure> {
        Ok(first + rest.iter().sum::<i64>())
    }
}

struct Idle;

impl Wake for Idle {
    fn wake(self: Arc<Self>) {}
}

// Proves the futures can move between threads.
fn show<T: std::fmt::Display>(future: impl Future<Output = Result<T, Failure>> + Send) {
    let mut future = std::pin::pin!(future);
    let waker = Waker::from(Arc::new(Idle));
    let mut context = Context::from_waker(&waker);
    let result = loop {
        if let Poll::Ready(result) = future.as_mut().poll(&mut context) {
            break result;
        }
    };
    match result {
        Ok(value) => println!("ok {value}"),
        Err(Failure::Refused) => println!("fail refused"),
        Err(Failure::Own(error)) => println!("fail {error}"),
    }
}

fn main() {
    show(events::publish(&Host, "b", "d"));
    show(events::publish(&Host, "b", "much too long a detail"));
    show(events::publish(&Host, "bad", "d"));
    show(events::route(&Host, true, "d"));
    show(events::route(&Host, false, "d"));
    show(events::relay(&Host, false, "b/d"));
    show(events::relay(&Host, false, "bad/d"));
    show(events::relay(&Host, false, "b/much too long a detail"));
    show(events::relay(&Host, true, "d"));
    show(events::relay(&Host, false, ""));
    show(events::tally(&Host, 5, 1, &[1, 2]));
    show(events::tally(&Host, 0, 9223372036854775807, &[1]));
}
`

const cppHostDriver = `#include <cstdint>
#include <iostream>
#include <span>
#include <stdexcept>
#include <string>
#include <string_view>
#include <vector>

#include "events/v1/events.h"

class Host : public events::v1::EventBusHost {
 public:
  std::string PutEvent(std::string_view bus, std::string_view detail) override {
    if (bus == "bad") {
      throw std::runtime_error("refused");
    }
    return "id:" + std::string(bus) + ":" + std::string(detail);
  }
  std::int64_t Count(std::int64_t first,
                     std::span<const std::int64_t> rest) override {
    for (std::int64_t v : rest) {
      first += v;
    }
    return first;
  }
};

template <typename Call>
void Show(Call call) {
  try {
    const auto result = call();
    std::cout << "ok " << result << '\n';
  } catch (const std::exception& error) {
    std::cout << "fail " << error.what() << '\n';
  }
}

int main() {
  using namespace events::v1;
  Host host;
  const std::vector<std::int64_t> two{1, 2};
  const std::vector<std::int64_t> one{1};
  Show([&] { return Publish(host, "b", "d"); });
  Show([&] { return Publish(host, "b", "much too long a detail"); });
  Show([&] { return Publish(host, "bad", "d"); });
  Show([&] { return Route(host, true, "d"); });
  Show([&] { return Route(host, false, "d"); });
  Show([&] { return Relay(host, false, "b/d"); });
  Show([&] { return Relay(host, false, "bad/d"); });
  Show([&] { return Relay(host, false, "b/much too long a detail"); });
  Show([&] { return Relay(host, true, "d"); });
  Show([&] { return Relay(host, false, ""); });
  Show([&] { return Tally(host, 5, 1, two); });
  Show([&] { return Tally(host, 0, 9223372036854775807, one); });
}
`

const csharpHostDriver = `using System;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Events.V1;

internal sealed class Host : IEventBusHost
{
    public async Task<string> PutEventAsync(string bus, string detail, CancellationToken cancellationToken)
    {
        await Task.Yield();
        return bus == "bad" ? throw new InvalidOperationException("refused") : $"id:{bus}:{detail}";
    }

    public Task<long> CountAsync(long first, long[] rest, CancellationToken cancellationToken) =>
        Task.FromResult(first + rest.Sum());
}

internal static class Driver
{
    private static async Task Show<T>(Func<Task<T>> call)
    {
        try
        {
            Console.WriteLine($"ok {await call()}");
        }
        catch (Exception error) when (error is ArgumentException or InvalidOperationException or ArithmeticException)
        {
            Console.WriteLine($"fail {error.Message}");
        }
    }

    private static async Task Main()
    {
        var host = new Host();
        await Show(() => EventBus.PublishAsync(host, "b", "d"));
        await Show(() => EventBus.PublishAsync(host, "b", "much too long a detail"));
        await Show(() => EventBus.PublishAsync(host, "bad", "d"));
        await Show(() => EventBus.RouteAsync(host, true, "d"));
        await Show(() => EventBus.RouteAsync(host, false, "d"));
        await Show(() => EventBus.RelayAsync(host, false, "b/d"));
        await Show(() => EventBus.RelayAsync(host, false, "bad/d"));
        await Show(() => EventBus.RelayAsync(host, false, "b/much too long a detail"));
        await Show(() => EventBus.RelayAsync(host, true, "d"));
        await Show(() => EventBus.RelayAsync(host, false, ""));
        await Show(() => EventBus.TallyAsync(host, 5, 1, [1, 2]));
        await Show(() => EventBus.TallyAsync(host, 0, 9223372036854775807, [1]));
    }
}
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
		{"rust", map[string]string{"main.rs": rustHostDriver},
			[][]string{{"rustc", "--edition", "2021", "-D", "warnings", "-o", "run", "main.rs"}, {"./run"}}},
		{"cpp", map[string]string{"main.cc": cppHostDriver},
			[][]string{{"g++", "-std=c++20", "-Wall", "-Wextra", "-Werror", "-I.", "-o", "run", "main.cc", "events/v1/events.cc"}, {"./run"}}},
		{"csharp", map[string]string{"driver.csproj": csharpProject, "NuGet.config": "<configuration><packageSources><clear /></packageSources></configuration>\n", "Driver.cs": csharpHostDriver},
			[][]string{{"dotnet", "build", "-warnaserror", "-c", "Release", "-o", "out", "-nodeReuse:false", "-p:UseSharedCompilation=false"}, {"dotnet", "out/driver.dll"}}},
	} {
		t.Run(c.language, func(t *testing.T) {
			for _, command := range c.commands {
				if !strings.HasPrefix(command[0], "./") {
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

func TestHostFilesCompileAsCSharp(t *testing.T) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("dotnet is not on the path")
	}
	sources, err := testfiles.Glob("../../testdata/host/*")
	if err != nil || len(sources) == 0 {
		t.Fatal("no test files", err)
	}
	emitter, ok := emit.Lookup("csharp")
	if !ok {
		t.Fatal("no emitter")
	}
	for _, source := range sources {
		t.Run(filepath.Base(source), func(t *testing.T) {
			t.Parallel()
			loaded, err := load.Load(source)
			if err != nil {
				t.Fatal(err)
			}
			file, err := lower.File(loaded)
			if err != nil {
				t.Fatal(err)
			}
			files, err := emitter.Emit(file)
			if err != nil {
				t.Fatal(err)
			}
			files["driver.csproj"] = csharpProject
			files["NuGet.config"] = "<configuration><packageSources><clear /></packageSources></configuration>\n"
			files["Driver.cs"] = "internal static class Driver\n{\n    private static void Main()\n    {\n    }\n}\n"
			dir := t.TempDir()
			for name, content := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("dotnet", "build", "-warnaserror", "-nodeReuse:false", "-p:UseSharedCompilation=false")
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}
