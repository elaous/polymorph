package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	fncompile "github.com/elaous/polymorph/fn/compile"
)

const fusedSource = `package fused.v1

function mad(a: float64, b: float64, c: float64) -> float64 { a * b + c }
function dot(a: list<float32>, b: list<float32>) -> float32 {
  require size(a) == size(b)
  reduce(lists.range(size(a)), i, acc, float32(0.0), acc + a[i] * b[i])
}
`

// A fused multiply-add keeps the low bits of both products.
const fusedMain = `#include <cstdio>
#include <vector>

#include "fused/v1/fused.h"

int main(int argc, char**) {
  const double x = 1.0 + 0x1p-30 * argc;
  const float y = 1.0f + 0x1p-12f * static_cast<float>(argc);
  const std::vector<float> a = {-1.0f, y}, b = {y * y, y};
  std::printf("%a %a\n", fused::v1::Mad(x, x, -(1.0 + 0x1p-29)),
              static_cast<double>(fused::v1::Dot(a, b)));
}
`

func TestCppGuardsFloatingPoint(t *testing.T) {
	requireTools(t, "g++", "clang++")
	dir := t.TempDir()
	source := filepath.Join(dir, "fused.poly")
	if err := os.WriteFile(source, []byte(fusedSource), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := fncompile.File(source, "cpp")
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(name, "cpp/")))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cc"), []byte(fusedMain), 0o644); err != nil {
		t.Fatal(err)
	}
	flags := []string{"-std=c++20", "-O2", "-Wall", "-Wextra", "-Wconversion", "-Werror", "-I."}
	// Baseline x86-64 has no fused multiply-add.
	if runtime.GOARCH == "amd64" {
		if cpu, _ := os.ReadFile("/proc/cpuinfo"); !strings.Contains(string(cpu), " fma ") {
			t.Skip("no FMA on this CPU")
		}
		flags = append(flags, "-march=x86-64-v3")
	}
	build := func(compiler string, more ...string) []string {
		args := append([]string{compiler}, flags...)
		return append(append(args, more...), "main.cc", "fused/v1/fused.cc", "-o", "run")
	}
	const want = "0x0p+0 0x0p+0\n"
	for _, c := range [][]string{
		{"g++"}, {"g++", "-ffp-contract=fast"}, {"g++", "-ffp-contract=fast", "-flto"},
		{"g++", "-std=gnu++20"}, {"clang++"}, {"clang++", "-std=gnu++20"},
	} {
		output(t, dir, build(c[0], c[1:]...)...)
		if got := output(t, dir, filepath.Join(dir, "run")); got != want {
			t.Errorf("%v: got %q, want %q", c, got, want)
		}
	}
	for _, c := range [][]string{
		{"g++", "-ffast-math"}, {"clang++", "-ffast-math"}, {"g++", "-ffinite-math-only"},
		{"clang++", "-ffinite-math-only"}, {"g++", "-freciprocal-math"}, {"g++", "-funsafe-math-optimizations"},
	} {
		args := build(c[0], c[1:]...)
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "polymorph: build without") {
			t.Errorf("%v: got %v\n%.500s", c, err, out)
		}
	}
}
